package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"pitv/inputproof/internal/providers"
)

const (
	browserStopped uint32 = iota
	browserRecovering
	browserReady
	browserFailed
)

const (
	browserHealthInterval = 1500 * time.Millisecond
	browserAttachTimeout  = 8 * time.Second
	browserRetryLimit     = 3
	browserRetryCooldown  = 30 * time.Second
)

var errInputRuntimeUnavailable = errors.New("input runtime unavailable")

// Supervisor owns Chromium lifecycle and restores the launcher when possible.
type Supervisor struct {
	ctx       context.Context
	cdpHost   string
	navScript string
	launcher  string
	urlHint   string
	managed   bool
	chromeBin string
	headless  bool
	profile   string
	extraArgs []string // extra Chromium flags (e.g. --ozone-platform=wayland on the Pi)

	mu         sync.Mutex
	cmd        *exec.Cmd
	chromeDone chan struct{}
	alive      atomic.Bool
	cur        atomic.Pointer[cdp]
	state      atomic.Uint32
	recoveries atomic.Int32

	recoveryMu sync.Mutex
	retryAt    time.Time // recoveryMu guards retry state
	failures   int

	// Virtual trackpad cursor. Persists across page loads within a browser
	// session; reset on (re)connect so a fresh page starts centered.
	curMu      sync.Mutex
	curX, curY float64
	vpW, vpH   float64
	defaultUA  string // the browser's real UA, captured at connect (curMu-guarded)

	h264Script   string // the codec-filter source (loaded once at startup)
	h264ScriptID string // CDP id of the injected filter, "" when off (curMu-guarded)

	cfg *ConfigStore // appliance config (Jellyfin URL); nil in bare dev runs

	// Phone hub: connected controllers, for pushing the per-app input profile
	// (D-pad vs trackpad) so the phone auto-switches when an app launches.
	phonesMu sync.Mutex
	phones   map[*wsConn]struct{}
	curInput string // last-pushed profile ("dpad"|"trackpad"); syncs late joiners
}

// registerPhone adds a controller and immediately syncs it to the active app's
// input profile (so a phone that connects mid-app lands in the right mode).
func (s *Supervisor) registerPhone(c *wsConn) {
	s.phonesMu.Lock()
	if s.phones == nil {
		s.phones = map[*wsConn]struct{}{}
	}
	s.phones[c] = struct{}{}
	mode := s.curInput
	s.phonesMu.Unlock()
	if mode == "" {
		mode = "dpad"
	}
	c.send(wsOut{Type: "input", Value: mode})
}

func (s *Supervisor) unregisterPhone(c *wsConn) {
	s.phonesMu.Lock()
	delete(s.phones, c)
	s.phonesMu.Unlock()
}

// pushInput records the active input profile and broadcasts it to all phones.
func (s *Supervisor) pushInput(mode string) {
	if mode == "" {
		mode = "dpad"
	}
	s.phonesMu.Lock()
	s.curInput = mode
	conns := make([]*wsConn, 0, len(s.phones))
	for c := range s.phones {
		conns = append(conns, c)
	}
	s.phonesMu.Unlock()
	log.Printf("input-profile: push %q to %d phone(s)", mode, len(conns))
	for _, c := range conns {
		c.send(wsOut{Type: "input", Value: mode})
	}
}

// applyUA sets a User-Agent override, falling back to the captured default when
// ua is empty (i.e. "clear any TV/DRM override"). No-op if the default is
// unknown, so we never set an empty UA.
func (s *Supervisor) applyUA(c *cdp, ua string) {
	if ua == "" {
		s.curMu.Lock()
		ua = s.defaultUA
		s.curMu.Unlock()
	}
	if ua == "" {
		return
	}
	c.setUA(ua)
}

// launchApp resolves an app id and applies its catalog policy for every caller.
func (s *Supervisor) launchApp(id string) actionResult {
	app, ok := providers.Lookup(id)
	if !ok {
		return rejected("app_rejected")
	}
	c := s.cur.Load()
	if c == nil {
		return actionResult{status: "unavailable", code: "runtime_unavailable"}
	}
	// Jellyfin's URL is not static — it's the user's own server from config.
	// Unconfigured → refuse the launch (the grid routes to Settings instead).
	if id == "jellyfin" {
		u := ""
		if s.cfg != nil {
			u = s.cfg.Get().JellyfinURL
		}
		if u == "" {
			s.resetAppPolicy(c)
			s.pushInput("dpad")
			return rejected("app_unavailable")
		}
		app.URL = u + "/web/"
	}
	s.setH264Filter(c, app.H264)
	s.applyUA(c, app.UA)
	c.resetMedia() // fresh page → drop the previous player's stale props
	if c.navigate(app.URL) != nil {
		s.resetAppPolicy(c)
		s.pushInput("dpad")
		return actionResult{status: "unknown", code: "dispatch_unconfirmed"}
	}
	s.pushInput(app.Input) // auto-switch the phone to this app's input profile
	return actionResult{status: "applied"}
}

func (s *Supervisor) resetAppPolicy(c *cdp) {
	s.setH264Filter(c, false)
	s.applyUA(c, "")
}

// setH264Filter adds or removes the document-start codec filter so it only
// affects launches that ask for it. The filter itself is YouTube-origin-scoped.
func (s *Supervisor) setH264Filter(c *cdp, on bool) {
	s.curMu.Lock()
	defer s.curMu.Unlock()
	if on && s.h264ScriptID == "" && s.h264Script != "" {
		if id, err := c.addScript(s.h264Script); err == nil {
			s.h264ScriptID = id
		}
	} else if !on && s.h264ScriptID != "" {
		c.removeScript(s.h264ScriptID)
		s.h264ScriptID = ""
	}
}

func clampf(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// ensureViewport lazily learns the page's size and centers the cursor the first
// time the trackpad is used after a (re)connect.
func (s *Supervisor) ensureViewport(c *cdp) {
	s.curMu.Lock()
	defer s.curMu.Unlock()
	if s.vpW == 0 || s.vpH == 0 {
		w, h := c.viewport()
		if w <= 0 || h <= 0 {
			w, h = 1920, 1080 // sane fallback if the eval failed
		}
		s.vpW, s.vpH = w, h
		s.curX, s.curY = w/2, h/2
	}
}

// resetCursor forces re-learning the viewport + re-centering on the next move.
func (s *Supervisor) resetCursor() {
	s.curMu.Lock()
	s.vpW, s.vpH, s.curX, s.curY = 0, 0, 0, 0
	s.curMu.Unlock()
}

func (s *Supervisor) pointerMove(dx, dy float64) error {
	c := s.cur.Load()
	if c == nil {
		return errInputRuntimeUnavailable
	}
	s.ensureViewport(c)
	s.curMu.Lock()
	oldX, oldY := s.curX, s.curY
	s.curX = clampf(s.curX+dx, 0, s.vpW)
	s.curY = clampf(s.curY+dy, 0, s.vpH)
	x, y := s.curX, s.curY
	err := c.mouseMove(x, y)
	if err != nil {
		s.curX, s.curY = oldX, oldY
	}
	s.curMu.Unlock()
	return err
}

func (s *Supervisor) pointerClick() error {
	c := s.cur.Load()
	if c == nil {
		return errInputRuntimeUnavailable
	}
	s.ensureViewport(c)
	s.curMu.Lock()
	x, y := s.curX, s.curY
	s.curMu.Unlock()
	return c.mouseClick(x, y)
}

func (s *Supervisor) pointerScroll(dx, dy float64) error {
	c := s.cur.Load()
	if c == nil {
		return errInputRuntimeUnavailable
	}
	s.ensureViewport(c)
	s.curMu.Lock()
	x, y := s.curX, s.curY
	s.curMu.Unlock()
	return c.mouseWheel(x, y, dx, dy)
}

func (s *Supervisor) chromeArgs() []string {
	args := []string{
		"--user-data-dir=" + s.profile,
		"--no-first-run", "--no-default-browser-check",
		"--remote-debugging-port=9222", "--remote-allow-origins=*",
		"--disable-features=Translate,MediaRouter",
		// Appliance-grade chrome-hiding + crash-bubble suppression.
		"--noerrdialogs", "--disable-session-crashed-bubble", "--disable-infobars",
		// The pitv user autologins via getty with no password, so the GNOME
		// keyring is never unlocked. Without this, Chromium tries to open the
		// keyring on startup, a modal "Unlock Keyring" dialog blocks it, and the
		// page never renders (white screen). basic = don't use the system keyring.
		"--password-store=basic",
	}
	if s.headless {
		// --disable-gpu is for the headless TEST box only. On the Pi we must NOT
		// disable the GPU — that would kill hardware video decode.
		args = append(args, "--headless=new", "--disable-gpu")
	} else {
		args = append(args, "--kiosk")
	}
	args = append(args, s.extraArgs...) // e.g. --ozone-platform=wayland, VA-API flags
	return append(args, s.launcher)
}

// launchChrome starts a new Chromium in its own process group (so we can kill
// the whole tree cleanly) and installs a waiter that flips `alive`.
func (s *Supervisor) launchChrome() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cmd != nil {
		return errors.New("previous Chromium process was not cleaned up")
	}
	if s.profile == "" {
		s.profile = "/tmp/pitv-managed-profile"
		os.MkdirAll(s.profile, 0o755)
	}
	// Clear stale singleton locks so a recovered browser reuses the persistent
	// profile (cookies / Widevine licenses) instead of refusing to start.
	for _, f := range []string{"SingletonLock", "SingletonSocket", "SingletonCookie"} {
		os.Remove(s.profile + "/" + f)
	}
	cmd := exec.Command(s.chromeBin, s.chromeArgs()...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Stdout, cmd.Stderr = nil, nil
	if f, ferr := os.Create("/var/lib/pitv/chrome-stderr.log"); ferr == nil { // DIAGNOSTIC: capture chromium output
		defer f.Close()
		cmd.Stdout, cmd.Stderr = f, f
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	s.cmd = cmd
	done := make(chan struct{})
	s.chromeDone = done
	s.alive.Store(true)
	go func() {
		cmd.Wait()
		s.alive.Store(false)
		close(done)
	}()
	return nil
}

func (s *Supervisor) killChrome() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cmd == nil {
		return nil
	}
	// Kill the whole process group (Chromium spawns zygote/gpu/renderer kids).
	if err := syscall.Kill(-s.cmd.Process.Pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
		return err
	}
	select {
	case <-s.chromeDone:
		s.cmd = nil
		return nil
	case <-time.After(time.Second):
		return errors.New("Chromium did not exit after termination")
	}
}

func pause(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// connect publishes nothing until Chromium accepts Home and the renderer responds.
func (s *Supervisor) connect(ctx context.Context) (*cdp, error) {
	c, err := dialCDP(ctx, s.cdpHost, s.urlHint)
	if err != nil {
		return nil, err
	}
	if err := s.prepareLauncher(ctx, c); err != nil {
		c.conn.Close()
		return nil, err
	}
	return c, nil
}

func (s *Supervisor) prepareLauncher(ctx context.Context, c *cdp) error {
	if _, err := c.callContext(ctx, "Page.enable", nil); err != nil {
		return err
	}
	if _, err := c.callContext(ctx, "Runtime.enable", nil); err != nil {
		return err
	}
	if _, err := c.callContext(ctx, "DOM.enable", nil); err != nil {
		return err
	}
	c.callContext(ctx, "Media.enable", nil) // optional on older Chromium builds
	raw, err := c.callContext(ctx, "Page.addScriptToEvaluateOnNewDocument", map[string]interface{}{"source": s.navScript})
	if err != nil {
		return err
	}
	var script struct {
		Identifier string
	}
	if json.Unmarshal(raw, &script) != nil || script.Identifier == "" {
		return errors.New("Chromium did not install launcher navigation")
	}

	s.curMu.Lock()
	ua := s.defaultUA
	s.curMu.Unlock()
	if ua != "" {
		if _, err := c.callContext(ctx, "Emulation.setUserAgentOverride", map[string]interface{}{"userAgent": ua}); err != nil {
			return err
		}
	}
	for {
		err := navigateHome(ctx, c, s.launcher)
		if err == nil {
			break
		}
		if pause(ctx, 400*time.Millisecond) != nil {
			return fmt.Errorf("load launcher: %w", err)
		}
	}

	launcher, _ := json.Marshal(s.launcher)
	for {
		raw, err = c.callContext(ctx, "Runtime.evaluate", map[string]interface{}{
			"expression": "location.href === new URL(" + string(launcher) + ").href" +
				" && document.readyState !== 'loading' && window.__pitvNav === true ? navigator.userAgent : ''",
			"returnByValue": true,
		})
		if err != nil {
			return err
		}
		var result struct {
			Result struct{ Value string }
		}
		if json.Unmarshal(raw, &result) == nil && result.Result.Value != "" {
			ua = result.Result.Value
			break
		}
		if pause(ctx, 100*time.Millisecond) != nil {
			return errors.New("launcher renderer did not answer")
		}
	}
	s.curMu.Lock()
	s.defaultUA = ua
	s.h264ScriptID = ""
	s.curMu.Unlock()
	s.resetCursor()
	return ctx.Err()
}

func navigateHome(ctx context.Context, c *cdp, url string) error {
	raw, err := c.callContext(ctx, "Page.navigate", map[string]interface{}{"url": url})
	if err != nil {
		return err
	}
	var result struct {
		FrameID   string `json:"frameId"`
		ErrorText string `json:"errorText"`
	}
	if json.Unmarshal(raw, &result) != nil || result.FrameID == "" || result.ErrorText != "" {
		return errors.New("Chromium rejected launcher navigation")
	}
	return nil
}

func (s *Supervisor) start() {
	defer func() {
		s.recoveryMu.Lock()
		defer s.recoveryMu.Unlock()
		if c := s.cur.Swap(nil); c != nil {
			c.conn.Close()
		}
		if err := s.killChrome(); err != nil {
			log.Printf("Chromium shutdown: %v", err)
		}
		s.state.Store(browserStopped)
	}()
	s.recover(nil, "startup", false)
	s.healthLoop()
}

func (s *Supervisor) healthLoop() {
	fails := 0
	for pause(s.ctx, browserHealthInterval) == nil {
		if s.state.Load() == browserRecovering {
			continue
		}
		c := s.cur.Load()
		switch {
		case s.managed && !s.alive.Load():
			s.recover(c, "chrome process exited", true)
			fails = 0
		case c == nil:
			s.recover(nil, "CDP unavailable", false)
			fails = 0
		case c.ping(s.ctx) != nil:
			fails++
			if fails >= 2 {
				s.recover(c, "renderer unresponsive", true)
				fails = 0
			}
		default:
			fails = 0
		}
	}
}

// recover ignores observations made before another attempt installed a new connection.
func (s *Supervisor) recover(failed *cdp, reason string, restart bool) {
	if !s.recoveryMu.TryLock() {
		return
	}
	defer s.recoveryMu.Unlock()
	if s.ctx.Err() != nil || s.cur.Load() != failed || time.Now().Before(s.retryAt) {
		return
	}

	previous := s.state.Swap(browserRecovering)
	log.Printf("RECOVER: %s", reason)
	if failed != nil {
		s.cur.Store(nil)
		failed.conn.Close()
	}

	ctx, cancel := context.WithTimeout(s.ctx, browserAttachTimeout)
	defer cancel()
	if s.managed && (restart || !s.alive.Load() || s.failures == 1) {
		if err := s.killChrome(); err != nil {
			s.recordRecoveryFailure(err)
			return
		}
		if ctx.Err() != nil {
			s.state.Store(browserStopped)
			return
		}
		if err := s.launchChrome(); err != nil {
			s.recordRecoveryFailure(err)
			return
		}
	}
	c, err := s.connect(ctx)
	if err != nil {
		s.recordRecoveryFailure(err)
		return
	}
	if s.ctx.Err() != nil || (s.managed && !s.alive.Load()) {
		c.conn.Close()
		s.recordRecoveryFailure(errors.New("Chromium exited before readiness"))
		return
	}
	s.failures = 0
	s.retryAt = time.Time{}
	s.cur.Store(c)
	s.state.Store(browserReady)
	if previous != browserStopped {
		log.Printf("RECOVER: complete (total recoveries=%d)", s.recoveries.Add(1))
	} else {
		log.Print("CDP connected, launcher navigation ready")
	}
}

func (s *Supervisor) recordRecoveryFailure(err error) {
	if s.ctx.Err() != nil {
		s.state.Store(browserStopped)
		return
	}
	s.failures++
	if s.failures >= browserRetryLimit {
		s.failures = 0
		s.retryAt = time.Now().Add(browserRetryCooldown)
		log.Printf("Chromium unavailable: %v. Check kiosk Chromium/CDP configuration; retrying after %s", err, browserRetryCooldown)
	} else {
		delay := browserHealthInterval << (s.failures - 1)
		s.retryAt = time.Now().Add(delay)
		log.Printf("Chromium unavailable: %v. Retrying after %s", err, delay)
	}
	s.state.Store(browserFailed)
}

// home navigates normally and requests recovery when CDP cannot return to Home.
func (s *Supervisor) home() {
	c := s.cur.Load()
	if c == nil {
		s.recover(nil, "home while CDP unavailable", false)
		return
	}
	s.resetAppPolicy(c)
	if err := navigateHome(s.ctx, c, s.launcher); err != nil {
		s.recover(c, "home navigation failed", true)
		return
	}
	s.pushInput("dpad")
}

// registerDebug wires up LOCAL-ONLY fault-injection hooks used by the automated
// recovery test. Never enabled in a shipped image.
func (s *Supervisor) registerDebug(mux *http.ServeMux) {
	mux.HandleFunc("/debug/kill", func(w http.ResponseWriter, r *http.Request) {
		go s.killChrome() // simulate a browser crash; watchdog should auto-recover
		w.WriteHeader(202)
	})
	mux.HandleFunc("/debug/hang", func(w http.ResponseWriter, r *http.Request) {
		if c := s.cur.Load(); c != nil {
			// Wedge the renderer main thread. Fire-and-forget: the eval never returns.
			go c.call("Runtime.evaluate", map[string]interface{}{
				"expression": "while(true){}", "awaitPromise": false,
			})
		}
		w.WriteHeader(202)
	})
	mux.HandleFunc("/debug/leave", func(w http.ResponseWriter, r *http.Request) {
		if c := s.cur.Load(); c != nil {
			c.navigate("about:blank") // simulate an app leaving the launcher
		}
		w.WriteHeader(202)
	})
	mux.HandleFunc("/debug/status", func(w http.ResponseWriter, r *http.Request) {
		url, focus := "", ""
		if c := s.cur.Load(); c != nil {
			url = c.currentURL()
			focus = c.focusState()
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"alive":` + strconv.FormatBool(s.alive.Load()) +
			`,"recovering":` + strconv.FormatBool(s.state.Load() == browserRecovering) +
			`,"recoveries":` + strconv.Itoa(int(s.recoveries.Load())) +
			`,"url":"` + jsonEscape(url) + `","focus":"` + jsonEscape(focus) + `"}`))
	})
}

func jsonEscape(s string) string {
	out := make([]byte, 0, len(s))
	for _, r := range []byte(s) {
		switch r {
		case '"', '\\':
			out = append(out, '\\', r)
		case '\n', '\r', '\t':
			out = append(out, ' ')
		default:
			out = append(out, r)
		}
	}
	return string(out)
}
