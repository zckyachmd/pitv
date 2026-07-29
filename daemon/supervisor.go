package main

import (
	"log"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// Supervisor owns the Chromium lifecycle and guarantees the appliance invariants:
//
//   - Home ALWAYS returns to the launcher.
//   - A crashed or hung browser recovers WITHOUT rebooting the Pi.
//   - Recovery restores a working, navigable launcher.
//
// It detects three failure modes:
//   1. process death   — Chromium exited (crash, OOM kill, segfault).
//   2. renderer hang    — process alive but the page stopped answering CDP.
//   3. off-launcher     — an app navigated away / crashed to about:blank.
//
// In the product this pairs with a systemd unit (Restart=on-failure) so the
// daemon itself is also supervised; here the daemon owns the browser directly
// so recovery is fully demonstrable on a dev box.
type Supervisor struct {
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
	alive      atomic.Bool
	cur        atomic.Pointer[cdp]
	recovering atomic.Bool
	recoveries atomic.Int32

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

// launchApp applies the H.264 codec filter (if requested), a per-app UA override
// (or the default), and navigates. Only appCatalog entries are launchable.
// uaOverride and h264 are on-device test hooks for the codec experiment.
func (s *Supervisor) launchApp(id, uaOverride string, h264 bool) bool {
	c := s.cur.Load()
	if c == nil {
		return false
	}
	app, ok := appCatalog[id]
	if !ok {
		return false
	}
	// Jellyfin's URL is not static — it's the user's own server from config.
	// Unconfigured → refuse the launch (the grid routes to Settings instead).
	if id == "jellyfin" {
		u := ""
		if s.cfg != nil {
			u = s.cfg.Get().JellyfinURL
		}
		if u == "" {
			return false
		}
		app.URL = u + "/web/"
	}
	s.setH264Filter(c, h264 || app.H264) // per-app default OR the test-hook param
	ua := app.UA
	if uaOverride != "" {
		ua = uaOverride
	}
	s.applyUA(c, ua)
	c.resetMedia() // fresh page → drop the previous player's stale props
	if c.navigate(app.URL) != nil {
		return false
	}
	s.pushInput(app.Input) // auto-switch the phone to this app's input profile
	return true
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

func (s *Supervisor) pointerMove(dx, dy float64) {
	c := s.cur.Load()
	if c == nil {
		return
	}
	s.ensureViewport(c)
	s.curMu.Lock()
	s.curX = clampf(s.curX+dx, 0, s.vpW)
	s.curY = clampf(s.curY+dy, 0, s.vpH)
	x, y := s.curX, s.curY
	s.curMu.Unlock()
	c.mouseMove(x, y)
}

func (s *Supervisor) pointerClick() {
	c := s.cur.Load()
	if c == nil {
		return
	}
	s.ensureViewport(c)
	s.curMu.Lock()
	x, y := s.curX, s.curY
	s.curMu.Unlock()
	c.mouseClick(x, y)
}

func (s *Supervisor) pointerScroll(dx, dy float64) {
	c := s.cur.Load()
	if c == nil {
		return
	}
	s.ensureViewport(c)
	s.curMu.Lock()
	x, y := s.curX, s.curY
	s.curMu.Unlock()
	c.mouseWheel(x, y, dx, dy)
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
		cmd.Stdout, cmd.Stderr = f, f
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	s.mu.Lock()
	s.cmd = cmd
	s.mu.Unlock()
	s.alive.Store(true)
	go func() {
		cmd.Wait()
		s.alive.Store(false)
	}()
	return nil
}

func (s *Supervisor) killChrome() {
	s.mu.Lock()
	cmd := s.cmd
	s.mu.Unlock()
	if cmd == nil || cmd.Process == nil {
		return
	}
	// Kill the whole process group (Chromium spawns zygote/gpu/renderer kids).
	syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	for i := 0; i < 50 && s.alive.Load(); i++ {
		time.Sleep(20 * time.Millisecond)
	}
}

// connect attaches CDP to the current browser, enables domains, and injects the
// spatial-nav script (covering both the loaded page and all future documents).
func (s *Supervisor) connect() (*cdp, error) {
	c, err := dialCDP(s.cdpHost, s.urlHint)
	if err != nil {
		return nil, err
	}
	c.call("Page.enable", nil)
	c.call("Runtime.enable", nil)
	c.call("DOM.enable", nil)
	c.call("Media.enable", nil) // stream real codec/decoder/hw-vs-sw player props
	if err := c.inject(s.navScript); err != nil {
		log.Printf("inject warning: %v", err)
	}
	// Capture the real UA once (fresh session has no override yet) so we can
	// restore it and never leak a TV/DRM User-Agent between apps.
	if ua := c.userAgent(); ua != "" {
		s.curMu.Lock()
		s.defaultUA = ua
		s.curMu.Unlock()
	}
	// Always (re)load the launcher now that CDP is attached and the HTTP server
	// is up. Chromium's initial launch-arg navigation can race the listener and
	// land on an error page; this forces a clean load. Retry briefly.
	for i := 0; i < 5; i++ {
		if err := c.navigate(s.launcher); err == nil {
			break
		}
		time.Sleep(400 * time.Millisecond)
	}
	s.resetCursor() // new page → re-learn viewport + re-center on next trackpad use
	s.curMu.Lock()
	s.h264ScriptID = "" // fresh CDP session: any prior filter registration is gone
	s.curMu.Unlock()
	return c, nil
}

func (s *Supervisor) start() {
	if s.managed {
		if err := s.launchChrome(); err != nil {
			log.Fatalf("launch chrome: %v", err)
		}
	}
	c, err := s.connect()
	if err != nil {
		log.Fatalf("cdp connect: %v", err)
	}
	s.cur.Store(c)
	log.Printf("CDP connected to %s, spatialnav injected", s.cdpHost)
	go s.healthLoop()
}

// healthLoop is the watchdog: every tick it checks for process death and pings
// the renderer. Consecutive ping failures (a hang) trigger recovery, because
// systemd's Restart= only catches death, never a wedged main thread.
func (s *Supervisor) healthLoop() {
	const interval = 1500 * time.Millisecond
	fails := 0
	for {
		time.Sleep(interval)
		if s.recovering.Load() {
			continue
		}
		if s.managed && !s.alive.Load() {
			s.recover("chrome process exited")
			fails = 0
			continue
		}
		c := s.cur.Load()
		if c == nil {
			continue
		}
		if err := c.ping(); err != nil {
			fails++
			if fails >= 2 {
				s.recover("renderer unresponsive (hang)")
				fails = 0
			}
		} else {
			fails = 0
		}
	}
}

// recover performs a single-flight browser recovery: kill (managed), relaunch,
// reattach CDP, and land back on the launcher.
func (s *Supervisor) recover(reason string) {
	if !s.recovering.CompareAndSwap(false, true) {
		return
	}
	defer s.recovering.Store(false)
	log.Printf("RECOVER: %s", reason)
	s.cur.Store(nil)

	if s.managed {
		s.killChrome()
		if err := s.launchChrome(); err != nil {
			log.Printf("recover relaunch failed: %v", err)
			return
		}
	}
	c, err := s.connect()
	if err != nil {
		log.Printf("recover reconnect failed: %v", err)
		return
	}
	// connect() already navigates to the launcher.
	s.cur.Store(c)
	s.recoveries.Add(1)
	log.Printf("RECOVER: complete (total recoveries=%d)", s.recoveries.Load())
}

// home enforces the Home invariant. Normal path: navigate over CDP. If CDP is
// gone or won't answer, escalate to a full recovery (which also lands on Home).
func (s *Supervisor) home() {
	c := s.cur.Load()
	if c == nil {
		s.recover("home while recovering")
		return
	}
	s.applyUA(c, "") // clear any TV/DRM UA override so the launcher + next app are clean
	if err := c.navigate(s.launcher); err != nil {
		s.recover("home navigate failed")
		return
	}
	s.pushInput("dpad") // the launcher is D-pad-driven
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
			`,"recovering":` + strconv.FormatBool(s.recovering.Load()) +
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
