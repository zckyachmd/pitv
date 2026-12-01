// pitv input-injection proof daemon.
//
// Vertical slice being proven:
//
//	phone (browser) --WS /ws--> daemon --CDP 127.0.0.1:9222--> Chromium
//
// The daemon:
//  1. Serves the phone controller UI and the TV test page over HTTP.
//  2. Connects to Chromium's DevTools Protocol on LOOPBACK ONLY.
//  3. Injects spatialnav.js so an otherwise un-navigable page responds to arrows.
//  4. Receives semantic actions ({"action":"RIGHT"} etc.) from phones and
//     translates them to Input.dispatchKeyEvent — never exposing CDP to the LAN.
//  5. Reports the focused element's editing capability over CDP.
package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/gorilla/websocket"
)

var (
	httpAddr    = flag.String("http", ":8090", "HTTP+phone-WS listen address (LAN)")
	cdpHost     = flag.String("cdp", "127.0.0.1:9222", "Chromium DevTools address (LOOPBACK ONLY)")
	webDir      = flag.String("web", "web", "directory with grid.html / phone.html / spatialnav.js")
	launchFlag  = flag.Bool("launch-chrome", false, "supervise Chromium: launch it, watch it, recover it")
	chromeBin   = flag.String("chrome", "google-chrome", "Chromium/Chrome binary (managed mode)")
	headless    = flag.Bool("headless", false, "run managed Chromium headless (for automated tests)")
	launcherURL = flag.String("launcher", "http://127.0.0.1:8090/grid.html", "the Home / launcher URL")
	debugHooks  = flag.Bool("debug", false, "expose /debug/{kill,hang,leave,status} test hooks (LOCAL ONLY)")
	profileDir  = flag.String("profile", "", "Chromium user-data-dir (managed mode; default /tmp/pitv-managed-profile)")
	statePath   = flag.String("state", "/tmp/pitv-devices.json", "paired-device store (public keys only)")
	configPath  = flag.String("config", "/tmp/pitv-config.json", "appliance config store (Jellyfin URL etc.)")
	allowUnauth = flag.Bool("allow-unauth-ws", false, "TEST ONLY: accept unauthenticated control on /ws")
	pairTTLFlag = flag.Duration("pair-ttl", 90*time.Second, "pairing-token lifetime")
	useTLS      = flag.Bool("tls", false, "serve HTTPS/WSS with a persisted self-signed cert (needed for phone-browser WebCrypto)")
	httpsAddr   = flag.String("https", ":8443", "TLS listen address for phones (when -tls)")
	certPath    = flag.String("cert", "/tmp/pitv-cert.pem", "self-signed cert path (created if absent)")
	keyPath     = flag.String("key", "/tmp/pitv-key.pem", "self-signed key path (created if absent)")
	chromeExtra = flag.String("chrome-extra", "", "extra Chromium flags, space-separated (e.g. '--ozone-platform=wayland')")
)

// ---- CDP client -----------------------------------------------------------

type cdp struct {
	conn   *websocket.Conn
	mu     sync.Mutex
	id     int
	done   chan struct{}
	pend   map[int]chan json.RawMessage
	pendMu sync.Mutex

	// CDP Media domain: latest player properties, keyed by playerId then name.
	// Captured verbatim (robust to Chromium-version property-name changes) so
	// the /api/mediastats probe reports GROUND TRUTH codec/decoder/hw-vs-sw.
	mediaMu    sync.Mutex
	mediaProps map[string]map[string]string
}

type cdpMessage struct {
	ID     int             `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Params interface{}     `json:"params,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func (c *cdp) readLoop() {
	defer close(c.done)
	for {
		_, data, err := c.conn.ReadMessage()
		if err != nil {
			log.Printf("cdp read closed: %v", err)
			return
		}
		var m cdpMessage
		if json.Unmarshal(data, &m) != nil {
			continue
		}
		if m.ID != 0 { // command reply
			c.pendMu.Lock()
			ch := c.pend[m.ID]
			delete(c.pend, m.ID)
			c.pendMu.Unlock()
			if ch != nil {
				if m.Error != nil {
					ch <- json.RawMessage{0}
				} else {
					ch <- m.Result
				}
			}
		} else if m.Method == "Media.playerPropertiesChanged" {
			c.onMediaProps(data)
		}
		// other events (m.Method != "") are ignored.
	}
}

// onMediaProps merges a Media.playerPropertiesChanged event into mediaProps.
func (c *cdp) onMediaProps(data []byte) {
	var ev struct {
		Params struct {
			PlayerID   string `json:"playerId"`
			Properties []struct {
				Name  string `json:"name"`
				Value string `json:"value"`
			} `json:"properties"`
		} `json:"params"`
	}
	if json.Unmarshal(data, &ev) != nil {
		return
	}
	c.mediaMu.Lock()
	defer c.mediaMu.Unlock()
	p := c.mediaProps[ev.Params.PlayerID]
	if p == nil {
		p = map[string]string{}
		c.mediaProps[ev.Params.PlayerID] = p
	}
	for _, kv := range ev.Params.Properties {
		p[kv.Name] = kv.Value
	}
}

// resetMedia clears collected player props (call on navigate so a new page's
// player isn't confused with a previous one's stale properties).
func (c *cdp) resetMedia() {
	c.mediaMu.Lock()
	c.mediaProps = map[string]map[string]string{}
	c.mediaMu.Unlock()
}

// mediaSnapshot returns a copy of the collected per-player properties.
func (c *cdp) mediaSnapshot() map[string]map[string]string {
	c.mediaMu.Lock()
	defer c.mediaMu.Unlock()
	out := map[string]map[string]string{}
	for id, p := range c.mediaProps {
		cp := map[string]string{}
		for k, v := range p {
			cp[k] = v
		}
		out[id] = cp
	}
	return out
}

// ---- input model ----------------------------------------------------------

type keySpec struct {
	Key  string
	Code string
	VK   int
}

var actionKeys = map[string]keySpec{
	"UP":     {"ArrowUp", "ArrowUp", 38},
	"DOWN":   {"ArrowDown", "ArrowDown", 40},
	"LEFT":   {"ArrowLeft", "ArrowLeft", 37},
	"RIGHT":  {"ArrowRight", "ArrowRight", 39},
	"SELECT": {"Enter", "Enter", 13},
	"BACK":   {"Escape", "Escape", 27},
}

func (c *cdp) sendKey(k keySpec) error {
	base := map[string]interface{}{
		"key":                   k.Key,
		"code":                  k.Code,
		"windowsVirtualKeyCode": k.VK,
		"nativeVirtualKeyCode":  k.VK,
	}
	down := map[string]interface{}{"type": "rawKeyDown"}
	up := map[string]interface{}{"type": "keyUp"}
	for k, v := range base {
		down[k] = v
		up[k] = v
	}
	if _, err := c.call("Input.dispatchKeyEvent", down); err != nil {
		return err
	}
	_, err := c.call("Input.dispatchKeyEvent", up)
	return err
}

func (c *cdp) sendText(s string) error {
	// Input.insertText delivers real text to the focused field — the "phone
	// keyboard forwarding" path for login/search boxes.
	_, err := c.call("Input.insertText", map[string]interface{}{"text": s})
	return err
}

func (c *cdp) navigate(url string) error {
	_, err := c.call("Page.navigate", map[string]interface{}{"url": url})
	return err
}

// ---- trackpad mouse dispatch (CDP synthetic pointer) ----------------------

func (c *cdp) mouseMove(x, y float64) error {
	return c.sendAsync("Input.dispatchMouseEvent", map[string]interface{}{
		"type": "mouseMoved", "x": x, "y": y, "button": "none", "buttons": 0,
	})
}

func (c *cdp) mouseClick(x, y float64) error {
	down := map[string]interface{}{
		"type": "mousePressed", "x": x, "y": y,
		"button": "left", "buttons": 1, "clickCount": 1,
	}
	up := map[string]interface{}{
		"type": "mouseReleased", "x": x, "y": y,
		"button": "left", "buttons": 0, "clickCount": 1,
	}
	if _, err := c.call("Input.dispatchMouseEvent", down); err != nil {
		return err
	}
	_, err := c.call("Input.dispatchMouseEvent", up)
	return err
}

func (c *cdp) mouseWheel(x, y, dx, dy float64) error {
	return c.sendAsync("Input.dispatchMouseEvent", map[string]interface{}{
		"type": "mouseWheel", "x": x, "y": y, "deltaX": dx, "deltaY": dy,
	})
}

// setUA overrides the User-Agent for this session (all subsequent navigations).
// Used to request TV/10-foot web UIs (e.g. YouTube's leanback at /tv).
func (c *cdp) setUA(ua string) error {
	_, err := c.call("Emulation.setUserAgentOverride", map[string]interface{}{"userAgent": ua})
	return err
}

// viewport reports the page's inner width/height (cursor clamp bounds). Returns
// 0,0 on failure so the caller can fall back to a default.
func (c *cdp) viewport() (float64, float64) {
	res, err := c.call("Runtime.evaluate", map[string]interface{}{
		"expression": "JSON.stringify([window.innerWidth,window.innerHeight])", "returnByValue": true,
	})
	if err != nil {
		return 0, 0
	}
	var r struct {
		Result struct {
			Value string `json:"value"`
		} `json:"result"`
	}
	json.Unmarshal(res, &r)
	var a []float64
	json.Unmarshal([]byte(r.Result.Value), &a)
	if len(a) == 2 {
		return a[0], a[1]
	}
	return 0, 0
}

// currentURL reports location.href (used by the /debug/status probe).
func (c *cdp) currentURL() string {
	res, err := c.call("Runtime.evaluate", map[string]interface{}{
		"expression": "location.href", "returnByValue": true,
	})
	if err != nil {
		return ""
	}
	var r struct {
		Result struct {
			Value string `json:"value"`
		} `json:"result"`
	}
	json.Unmarshal(res, &r)
	return r.Result.Value
}

const focusExpression = `(() => {
	const element = document.activeElement;
	if (!element || element === document.body) return "none";
	if (element.isContentEditable) return "contenteditable";
	if (element.disabled || element.readOnly) return "control";
	if (element.tagName === "TEXTAREA") return "textarea";
	if (element.tagName === "INPUT") return element.type;
	return "control";
})()`

// focusState reports only a fixed set of focus categories.
func (c *cdp) focusState() string {
	res, err := c.call("Runtime.evaluate", map[string]interface{}{
		"expression": focusExpression, "returnByValue": true,
	})
	if err != nil {
		return "unavailable"
	}
	return decodeFocusState(res)
}

func decodeFocusState(res json.RawMessage) string {
	var r struct {
		Result struct {
			Value string `json:"value"`
		} `json:"result"`
		Exception json.RawMessage `json:"exceptionDetails"`
	}
	if json.Unmarshal(res, &r) != nil || r.Exception != nil {
		return "unavailable"
	}
	switch r.Result.Value {
	case "none", "control", "contenteditable", "textarea", "text", "password",
		"email", "search", "tel", "url", "number":
		return r.Result.Value
	case "button", "checkbox", "color", "date", "datetime-local", "file", "hidden", "image",
		"month", "radio", "range", "reset", "submit", "time", "week":
		return "control"
	default:
		return "unavailable"
	}
}

// addScript registers a document-start script and returns its identifier so it
// can be removed later. Unlike inject(), it does NOT eval on the current page —
// the codec filter must run BEFORE the page's own scripts, i.e. on the next
// navigation only.
func (c *cdp) addScript(source string) (string, error) {
	res, err := c.call("Page.addScriptToEvaluateOnNewDocument", map[string]interface{}{"source": source})
	if err != nil {
		return "", err
	}
	var r struct {
		Identifier string `json:"identifier"`
	}
	json.Unmarshal(res, &r)
	return r.Identifier, nil
}

func (c *cdp) removeScript(id string) error {
	_, err := c.call("Page.removeScriptToEvaluateOnNewDocument", map[string]interface{}{"identifier": id})
	return err
}

// playbackQuality reads the <video> element's independent frame counters
// (getVideoPlaybackQuality) plus resolution — a second dropped-frame source next
// to the CDP Media domain. Returns a JSON string ("{}" if no video).
func (c *cdp) playbackQuality() string {
	expr := `(function(){var v=document.querySelector('video');if(!v)return '{}';` +
		`var q=v.getVideoPlaybackQuality?v.getVideoPlaybackQuality():{};` +
		`return JSON.stringify({w:v.videoWidth,h:v.videoHeight,ct:Math.round(v.currentTime*100)/100,` +
		`dur:Math.round(v.duration),total:q.totalVideoFrames||0,dropped:q.droppedVideoFrames||0,paused:v.paused});})()`
	res, err := c.call("Runtime.evaluate", map[string]interface{}{"expression": expr, "returnByValue": true})
	if err != nil {
		return "{}"
	}
	var r struct {
		Result struct {
			Value string `json:"value"`
		} `json:"result"`
	}
	json.Unmarshal(res, &r)
	if r.Result.Value == "" {
		return "{}"
	}
	return r.Result.Value
}

// ---- phone control channel ------------------------------------------------

type wsIn struct {
	Type   string `json:"type"`             // "auth" | "cmd" | "pong"
	Device string `json:"device,omitempty"` // deviceId (auth)
	Sig    string `json:"sig,omitempty"`    // base64url ECDSA r||s
	Seq    int64  `json:"seq,omitempty"`    // monotonic per session (cmd)
	Action string `json:"action,omitempty"`
	Text   string `json:"text,omitempty"`
}

type wsOut struct {
	Type      string `json:"type"`
	Sid       string `json:"sid,omitempty"`
	Challenge string `json:"challenge,omitempty"`
	Name      string `json:"name,omitempty"`
	Code      string `json:"code,omitempty"`
	Action    string `json:"action,omitempty"`
	Seq       int64  `json:"seq,omitempty"`
	Status    string `json:"status,omitempty"`
	Value     string `json:"value,omitempty"`
}

type wsFocus struct {
	Type  string `json:"type"`
	Focus string `json:"focus"`
}

// Origin is validated explicitly inside serveWS; the upgrader must not also
// gate it (we want to distinguish "missing" from "mismatched").
var upgrader = websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}

// wsConn serializes writes: the heartbeat goroutine and the read loop both emit.
type wsConn struct {
	c   *websocket.Conn
	wmu sync.Mutex
}

func (w *wsConn) send(v interface{}) error {
	w.wmu.Lock()
	defer w.wmu.Unlock()
	return w.c.WriteJSON(v)
}

// controlActions is the closed set of semantic actions a controller may send.
// No shell, no arbitrary URLs — LAUNCH takes an app id resolved server-side.
var controlActions = map[string]bool{
	"UP": true, "DOWN": true, "LEFT": true, "RIGHT": true,
	"SELECT": true, "BACK": true, "HOME": true, "TEXT": true, "LAUNCH": true,
	// Trackpad mode: relative pointer move, click at the cursor, wheel scroll.
	// POINTER/SCROLL carry "dx,dy" in the text field (already covered by the
	// command signature, so no protocol change).
	"POINTER": true, "CLICK": true, "SCROLL": true,
}

// appAllowlist maps known app ids to server-side URLs. The controller sends only
// the id; the URL never crosses the wire. (Security allowlist, not a manifest.)
var appAllowlist = map[string]string{
	"launcher": "http://127.0.0.1:8090/grid.html",
	"jellyfin": "http://127.0.0.1:8090/grid.html", // stand-ins for the proof
	"youtube":  "http://127.0.0.1:8090/grid.html",
}

// tvUA requests YouTube's 10-foot "TV" (leanback) interface — D-pad-native, so
// no trackpad needed. It's ONE string; swap it if YouTube stops accepting it.
// (This is the same UA-spoof trick VacuumTube uses, but we already own a CDP
// session so no Electron wrapper is required.)
const tvUA = "Mozilla/5.0 (PlayStation; PlayStation 4/12.00) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/16.0 Safari/605.1.15"

// appCatalog drives the TV-initiated launch endpoint (/api/launch). Unlike the
// phone LAUNCH action, these entries can carry a per-app UA override so a tile
// can request a TV-shaped UI. Prototype: only YouTube so far.
type appEntry struct {
	URL   string
	UA    string
	H264  bool   // force H.264 (Pi 4 hardware-decodes H.264/HEVC but NOT VP9/AV1)
	Input string // preferred phone input on launch: "dpad" (default) | "trackpad"
}

var appCatalog = map[string]appEntry{
	// --- Tier 1: first-class, hardware H.264, D-pad-native -------------------
	// YouTube: TV/leanback UI via PS4 UA + H.264 filter → the Pi's V4L2 hardware
	// decoder engages (0 dropped frames vs ~50% on software VP9).
	"youtube": {URL: "https://www.youtube.com/tv", UA: tvUA, H264: true, Input: "dpad"},
	// Jellyfin: URL is filled at launch from the user's config (see launchApp).
	// H264 filter on so the web client transcodes any VP9/AV1 to H.264 (the Pi
	// hardware-decodes H.264/HEVC only); the user's x264 library direct-plays.
	"jellyfin": {H264: true, Input: "dpad"},
	// Plex: self-hosted media like Jellyfin. The web client finds the user's
	// server through their plex.tv account (no URL config needed).
	"plex": {URL: "https://app.plex.tv/desktop/", H264: true, Input: "dpad"},

	// --- Spotify: audio (Widevine L3, no resolution cap); dense mouse-y UI ---
	"spotify": {URL: "https://open.spotify.com", Input: "trackpad"},

	// --- Tier 3: DRM browser (no Linux app, Widevine L3 ~480p). Default UA,
	// no codec filter (encrypted streams negotiate their own codecs); phone
	// defaults to trackpad since these UIs are mouse-driven. Max/Peacock are
	// effectively hard-blocked on Linux but kept for completeness. -----------
	"netflix": {URL: "https://www.netflix.com", Input: "trackpad"},
	"prime":   {URL: "https://www.primevideo.com", Input: "trackpad"},
	"disney":  {URL: "https://www.disneyplus.com", Input: "trackpad"},
	"max":     {URL: "https://play.max.com", Input: "trackpad"},
	"peacock": {URL: "https://www.peacocktv.com/watch/home", Input: "trackpad"},
	"hulu":    {URL: "https://www.hulu.com", Input: "trackpad"},

	// Codec experiment fixtures (same video: Big Buck Bunny, 1080p H.264 avail).
	"yt-tv":      {URL: "https://www.youtube.com/tv#/watch?v=aqz-KE-bpKQ", UA: tvUA, H264: true},
	"yt-desktop": {URL: "https://www.youtube.com/watch?v=aqz-KE-bpKQ", H264: true},
	// GPU-wedge isolation fixtures.
	"blank": {URL: "about:blank"},
	"gpu":   {URL: "chrome://gpu"},
}

type actionResult struct {
	status string
	code   string
}

func rejected(code string) actionResult { return actionResult{status: "rejected", code: code} }

func parseWSInput(data []byte) (wsIn, error) {
	var in wsIn
	if !utf8.Valid(data) {
		return wsIn{}, errors.New("invalid UTF-8")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return wsIn{}, err
	}
	var trailing interface{}
	if err := dec.Decode(&trailing); err != io.EOF {
		return wsIn{}, errors.New("trailing JSON data")
	}
	return in, nil
}

// execAction reports only backend acknowledgement; it cannot prove visible output.
func execAction(sup *Supervisor, action, text string) actionResult {
	if !controlActions[action] {
		return rejected("action_rejected")
	}
	if action != "TEXT" && action != "LAUNCH" && action != "POINTER" && action != "SCROLL" && text != "" {
		return rejected("unexpected_payload")
	}
	switch action {
	case "HOME":
		sup.home()
		return actionResult{status: "accepted"}
	case "TEXT":
		if len(text) > 256 {
			return rejected("text_too_large")
		}
		if !utf8.ValidString(text) {
			return rejected("invalid_text")
		}
		if c := sup.cur.Load(); c != nil {
			if err := c.sendText(text); err != nil {
				return actionResult{status: "unknown", code: "dispatch_unconfirmed"}
			}
			return actionResult{status: "applied"}
		}
		return actionResult{status: "unavailable", code: "runtime_unavailable"}
	case "LAUNCH":
		url, ok := appAllowlist[text]
		if !ok {
			return rejected("app_rejected")
		}
		if c := sup.cur.Load(); c != nil {
			if err := c.navigate(url); err != nil {
				return actionResult{status: "unknown", code: "dispatch_unconfirmed"}
			}
			return actionResult{status: "applied"}
		}
		return actionResult{status: "unavailable", code: "runtime_unavailable"}
	case "POINTER":
		dx, dy, ok := parseDelta(text)
		if !ok {
			return rejected("invalid_delta")
		}
		if err := sup.pointerMove(dx, dy); err != nil {
			if errors.Is(err, errInputRuntimeUnavailable) {
				return actionResult{status: "unavailable", code: "runtime_unavailable"}
			}
			return actionResult{status: "unknown", code: "dispatch_unconfirmed"}
		}
		return actionResult{status: "accepted"}
	case "SCROLL":
		dx, dy, ok := parseDelta(text)
		if !ok {
			return rejected("invalid_delta")
		}
		if err := sup.pointerScroll(dx, dy); err != nil {
			if errors.Is(err, errInputRuntimeUnavailable) {
				return actionResult{status: "unavailable", code: "runtime_unavailable"}
			}
			return actionResult{status: "unknown", code: "dispatch_unconfirmed"}
		}
		return actionResult{status: "accepted"}
	case "CLICK":
		if err := sup.pointerClick(); err != nil {
			if errors.Is(err, errInputRuntimeUnavailable) {
				return actionResult{status: "unavailable", code: "runtime_unavailable"}
			}
			return actionResult{status: "unknown", code: "dispatch_unconfirmed"}
		}
		return actionResult{status: "applied"}
	default:
		if c := sup.cur.Load(); c != nil {
			if err := c.sendKey(actionKeys[action]); err != nil {
				return actionResult{status: "unknown", code: "dispatch_unconfirmed"}
			}
			return actionResult{status: "applied"}
		}
		return actionResult{status: "unavailable", code: "runtime_unavailable"}
	}
}

// parseDelta rejects malformed, nonfinite and out-of-range pointer payloads.
func parseDelta(s string) (float64, float64, bool) {
	if len(s) > 64 {
		return 0, 0, false
	}
	parts := strings.SplitN(s, ",", 2)
	if len(parts) != 2 || strings.Contains(parts[1], ",") {
		return 0, 0, false
	}
	dx, errX := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	dy, errY := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if errX != nil || errY != nil || math.IsNaN(dx) || math.IsNaN(dy) || math.IsInf(dx, 0) || math.IsInf(dy, 0) || math.Abs(dx) > 2000 || math.Abs(dy) > 2000 {
		return 0, 0, false
	}
	return dx, dy, true
}

var pairTTL = 90 * time.Second

func isLoopback(r *http.Request) bool {
	ip := net.ParseIP(clientIPStr(r))
	return ip != nil && ip.IsLoopback()
}

func clientIPStr(r *http.Request) string {
	if h, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return h
	}
	return r.RemoteAddr
}

// tlsPort is the phone-facing HTTPS port (from -https), used to build the
// pairing URL the phone connects to. Defaults to 8443.
func tlsPort() string {
	if _, p, err := net.SplitHostPort(*httpsAddr); err == nil && p != "" {
		return p
	}
	return "8443"
}

func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func requireAuthStore(w http.ResponseWriter, auth *Auth) bool {
	if auth.available() {
		return true
	}
	writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": authStoreUnavailable})
	return false
}

// registerAuthRoutes wires pairing + device management.
//   - admin/pairing-init endpoints are LOOPBACK ONLY (the physically-present
//     console); a phone on the LAN cannot mint tokens or revoke devices.
//   - enrollment endpoints are LAN-reachable but require the QR secret proof
//     and are rate-limited per source IP.
func registerAuthRoutes(mux *http.ServeMux, auth *Auth) {
	// Mint a one-use pairing token (shown as a QR on the TV). LOOPBACK ONLY.
	mux.HandleFunc("/api/pair/new", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "method", 405)
			return
		}
		if !isLoopback(r) {
			auditf("pair_new_forbidden ip=%s", clientIPStr(r))
			http.Error(w, "loopback only", 403)
			return
		}
		id, secret := auth.NewPairing(pairTTL)
		if id == "" {
			if requireAuthStore(w, auth) {
				writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "pairing_capacity"})
			}
			return
		}
		auditf("pair_new id=%s ttl=%s", id, pairTTL)
		writeJSON(w, 200, map[string]interface{}{
			"enrollId": id, "enrollSecret": secret, "ttlSeconds": int(pairTTL.Seconds()),
		})
	})

	// Phone requests a one-use challenge for its pairing. LAN, rate-limited.
	mux.HandleFunc("/api/enroll/challenge", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "method", 405)
			return
		}
		if !auth.limiter.Allow("enroll:"+clientIPStr(r), 30, time.Minute) {
			http.Error(w, "rate", 429)
			return
		}
		var body struct {
			EnrollID string `json:"enrollId"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
			http.Error(w, "bad json", 400)
			return
		}
		nonce, ok := auth.EnrollChallenge(body.EnrollID)
		if !ok {
			if !requireAuthStore(w, auth) {
				return
			}
			auditf("enroll_challenge_reject ip=%s", clientIPStr(r))
			writeJSON(w, 400, map[string]string{"error": "enrollment_invalid_or_expired"})
			return
		}
		writeJSON(w, 200, map[string]string{"nonce": nonce})
	})

	// Phone submits pubkey + HMAC proof of the QR secret. LAN, rate-limited.
	mux.HandleFunc("/api/enroll", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "method", 405)
			return
		}
		if !auth.limiter.Allow("enroll:"+clientIPStr(r), 30, time.Minute) {
			http.Error(w, "rate", 429)
			return
		}
		var body struct {
			EnrollID   string `json:"enrollId"`
			Nonce      string `json:"nonce"`
			DeviceName string `json:"deviceName"`
			PublicKey  string `json:"publicKey"`
			Proof      string `json:"proof"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
			http.Error(w, "bad json", 400)
			return
		}
		id, errCode := auth.Enroll(body.EnrollID, body.Nonce, body.DeviceName, body.PublicKey, body.Proof)
		if errCode != "" {
			auditf("enroll_fail ip=%s code=%s", clientIPStr(r), errCode)
			status := http.StatusBadRequest
			if errCode == authStoreUnavailable {
				status = http.StatusServiceUnavailable
			}
			writeJSON(w, status, map[string]string{"error": errCode})
			return
		}
		auditf("enroll_ok device=%s name=%q ip=%s", id, body.DeviceName, clientIPStr(r))
		writeJSON(w, 200, map[string]string{"deviceId": id})
	})

	// List paired devices. LOOPBACK ONLY. (Public keys omitted — not needed here.)
	mux.HandleFunc("/api/devices", func(w http.ResponseWriter, r *http.Request) {
		if !isLoopback(r) {
			http.Error(w, "loopback only", 403)
			return
		}
		if !requireAuthStore(w, auth) {
			return
		}
		type row struct {
			ID, Name, CreatedAt, LastSeen string
			Revoked                       bool
		}
		var out []row
		for _, d := range auth.List() {
			out = append(out, row{d.ID, d.Name, d.CreatedAt, d.LastSeen, d.Revoked})
		}
		writeJSON(w, 200, out)
	})

	// Pairing status for the TV's onboarding screen. LOOPBACK ONLY — only the
	// kiosk itself ever learns the enrollment secret; it reaches the phone
	// solely via the on-screen QR. Reports whether pairing is currently open
	// (first-run with no devices, or a paired phone opened an add-a-device
	// window) and the live phone-facing pair URL.
	mux.HandleFunc("/api/pair/active", func(w http.ResponseWriter, r *http.Request) {
		if !isLoopback(r) {
			http.Error(w, "loopback only", 403)
			return
		}
		active, id, secret, ttl, count := auth.PairState(pairTTL)
		if !requireAuthStore(w, auth) {
			return
		}
		resp := map[string]interface{}{"active": active, "deviceCount": count, "ttlSeconds": ttl}
		if active {
			host := localIPv4()
			if host == "" {
				host = "pitv.local"
			}
			resp["pairUrl"] = "https://" + host + ":" + tlsPort() + "/#pair=" + id + "." + secret
		}
		writeJSON(w, 200, resp)
	})

	// Render the CURRENT pairing token as a QR PNG (via the system `qrencode`,
	// the same tool pitv-pair uses — no third-party code in the browser).
	// LOOPBACK ONLY. 404 when pairing is closed or qrencode is unavailable, so
	// the onboarding page falls back to showing the URL text.
	mux.HandleFunc("/api/pair/qr.png", func(w http.ResponseWriter, r *http.Request) {
		if !isLoopback(r) {
			http.Error(w, "loopback only", 403)
			return
		}
		active, id, secret, _, _ := auth.PairState(pairTTL)
		if !requireAuthStore(w, auth) {
			return
		}
		if !active {
			http.Error(w, "no active pairing", 404)
			return
		}
		host := localIPv4()
		if host == "" {
			host = "pitv.local"
		}
		url := "https://" + host + ":" + tlsPort() + "/#pair=" + id + "." + secret
		out, err := exec.Command("qrencode", "-t", "PNG", "-s", "12", "-m", "2", "-o", "-", url).Output()
		if err != nil {
			http.Error(w, "qr unavailable", 404)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(out)
	})

	// Revoke a device and drop its live sessions. LOOPBACK ONLY.
	mux.HandleFunc("/api/devices/revoke", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "method", 405)
			return
		}
		if !isLoopback(r) {
			http.Error(w, "loopback only", 403)
			return
		}
		var body struct {
			DeviceID string `json:"deviceId"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
			http.Error(w, "bad json", 400)
			return
		}
		ok, err := auth.Revoke(body.DeviceID)
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]interface{}{"ok": false, "error": authStoreUnavailable})
			return
		}
		auditf("device_revoke device=%s ok=%v", body.DeviceID, ok)
		writeJSON(w, 200, map[string]bool{"ok": ok})
	})
}

func originOK(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return true // non-browser client (native app); no Origin to check
	}
	return o == "http://"+r.Host || o == "https://"+r.Host
}

func serveWS(sup *Supervisor, auth *Auth, allowUnauth bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !originOK(r) {
			auditf("ws_origin_reject origin=%q host=%q ip=%s", r.Header.Get("Origin"), r.Host, clientIPStr(r))
			http.Error(w, "bad origin", http.StatusForbidden)
			return
		}
		if !requireAuthStore(w, auth) {
			return
		}
		raw, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		raw.SetReadLimit(2048) // reject oversized messages (close with 1009)
		conn := &wsConn{c: raw}
		defer raw.Close()
		ip := clientIPStr(r)

		deviceID := "dev-open"
		var sid string

		if !allowUnauth {
			// --- challenge/response authentication BEFORE any control ---
			sid = b64().EncodeToString(randToken(9))
			challenge := b64().EncodeToString(randToken(32))
			conn.send(wsOut{Type: "challenge", Sid: sid, Challenge: challenge})

			raw.SetReadDeadline(time.Now().Add(10 * time.Second))
			var in wsIn
			if err := raw.ReadJSON(&in); err != nil || in.Type != "auth" {
				auditf("ws_auth_nohandshake ip=%s", ip)
				return
			}
			if !auth.limiter.Allow("auth:"+ip, 20, time.Minute) {
				auditf("ws_auth_ratelimited ip=%s", ip)
				conn.send(wsOut{Type: "error", Code: "rate_limited"})
				return
			}
			if in.Device == "" || !auth.VerifySig(in.Device, "auth|"+sid+"|"+challenge, in.Sig) {
				auditf("ws_auth_fail ip=%s device=%q", ip, in.Device)
				conn.send(wsOut{Type: "error", Code: "auth_failed"})
				return
			}
			deviceID = in.Device
			raw.SetReadDeadline(time.Time{})

			h := &connHandle{close: func() { raw.Close() }}
			if !auth.registerConn(deviceID, h) {
				conn.send(wsOut{Type: "error", Code: "auth_failed"})
				return
			}
			defer auth.unregisterConn(deviceID, h)
			auth.touch(deviceID)
			conn.send(wsOut{Type: "authok", Name: auth.nameOf(deviceID)})
			auditf("ws_auth_ok device=%s ip=%s", deviceID, ip)
		}

		// Track this controller so app launches can push it the right input
		// profile; registerPhone also syncs it to the currently-active app.
		sup.registerPhone(conn)
		defer sup.unregisterPhone(conn)

		emit(conn, sup)

		// heartbeat: server pings; client's pong (or any msg) resets the deadline.
		stop := make(chan struct{})
		defer close(stop)
		go func() {
			t := time.NewTicker(20 * time.Second)
			defer t.Stop()
			for {
				select {
				case <-stop:
					return
				case <-t.C:
					conn.send(wsOut{Type: "ping"})
				}
			}
		}()

		var lastSeq int64
		for {
			raw.SetReadDeadline(time.Now().Add(45 * time.Second))
			_, data, err := raw.ReadMessage()
			if err != nil {
				auditf("ws_close device=%s ip=%s", deviceID, ip)
				return
			}
			in, err := parseWSInput(data)
			if err != nil {
				conn.send(wsOut{Type: "result", Status: "rejected", Code: "invalid_payload"})
				continue
			}
			if in.Type == "" && in.Action != "" {
				in.Type = "cmd" // legacy/test clients (unauth mode)
			}
			switch in.Type {
			case "pong":
				continue
			case "cmd":
				if !allowUnauth {
					if in.Seq <= lastSeq { // replay / out-of-order
						auditf("ws_replay device=%s seq=%d last=%d", deviceID, in.Seq, lastSeq)
						conn.send(wsOut{Type: "result", Seq: in.Seq, Status: "rejected", Code: "sequence_rejected"})
						continue
					}
					sigMsg := "cmd|" + sid + "|" + strconv.FormatInt(in.Seq, 10) + "|" + in.Action + "|" + in.Text
					if !auth.VerifySig(deviceID, sigMsg, in.Sig) {
						auditf("ws_badsig device=%s seq=%d", deviceID, in.Seq)
						conn.send(wsOut{Type: "result", Seq: in.Seq, Status: "rejected", Code: "authentication_failed"})
						continue
					}
					lastSeq = in.Seq
					auth.touch(deviceID)
				}
				// "Add a device": an ALREADY-PAIRED phone opens a short pairing
				// window and the TV surfaces its QR. Because this arrives only
				// after control auth, a stranger can't reopen pairing once the
				// box is set up. Handled here (not execAction) since it needs
				// auth + isn't a CDP input action.
				if in.Action == "PAIR" {
					if in.Text != "" {
						conn.send(wsOut{Type: "result", Action: in.Action, Seq: in.Seq, Status: "rejected", Code: "unexpected_payload"})
						continue
					}
					auth.OpenPairWindow(2 * pairTTL)
					sup.home() // bring the TV to the launcher so the QR overlay shows
					auditf("pair_window_open device=%s ip=%s", deviceID, ip)
					conn.send(wsOut{Type: "result", Action: in.Action, Seq: in.Seq, Status: "accepted"})
					emit(conn, sup)
					continue
				}
				result := execAction(sup, in.Action, in.Text)
				conn.send(wsOut{Type: "result", Action: in.Action, Seq: in.Seq, Status: result.status, Code: result.code})
				if result.status == "applied" || result.status == "accepted" {
					// POINTER/SCROLL fire ~60/s; a focus-state emit per event
					// would flood the renderer with CDP evals for no benefit.
					if in.Action != "POINTER" && in.Action != "SCROLL" {
						emit(conn, sup)
					}
				} else if result.status == "rejected" {
					auditf("ws_action_reject device=%s action=%q code=%s", deviceID, in.Action, result.code)
				}
			default:
				auditf("ws_unknown_type device=%s type=%q", deviceID, in.Type)
				conn.send(wsOut{Type: "result", Seq: in.Seq, Status: "rejected", Code: "unsupported_type"})
			}
		}
	}
}

func emit(conn *wsConn, sup *Supervisor) {
	c := sup.cur.Load()
	if c == nil {
		conn.send(wsFocus{Type: "state", Focus: "recovering"})
		return
	}
	conn.send(wsFocus{Type: "state", Focus: c.focusState()})
}

// ---- main -----------------------------------------------------------------

func main() {
	flag.Parse()

	navScript, err := os.ReadFile(filepath.Join(*webDir, "spatialnav.js"))
	if err != nil {
		log.Fatalf("read spatialnav.js: %v", err)
	}
	// Codec filter is optional: absent file just means no H.264 forcing.
	h264Script, _ := os.ReadFile(filepath.Join(*webDir, "h264ify.js"))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	sup := &Supervisor{
		ctx:        ctx,
		cdpHost:    *cdpHost,
		navScript:  string(navScript),
		h264Script: string(h264Script),
		launcher:   *launcherURL,
		managed:    *launchFlag,
		chromeBin:  *chromeBin,
		headless:   *headless,
		profile:    *profileDir,
		extraArgs:  strings.Fields(*chromeExtra),
		urlHint:    "grid.html",
		phones:     map[*wsConn]struct{}{},
		curInput:   "dpad",
	}

	cfg := NewConfigStore(*configPath)
	sup.cfg = cfg

	pairTTL = *pairTTLFlag
	auth := NewAuth(*statePath)

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", serveWS(sup, auth, *allowUnauth))
	mux.HandleFunc("/ready", func(w http.ResponseWriter, r *http.Request) {
		if !requireAuthStore(w, auth) {
			return
		}
		if sup.cur.Load() == nil {
			http.Error(w, "Chromium unavailable. Check PiTV service logs.", http.StatusServiceUnavailable)
			return
		}
		io.WriteString(w, "ready")
	})
	// /api/launch — TV-initiated app launch (loopback only; the kiosk grid page
	// fetches it). The daemon applies any per-app UA override then navigates, so
	// a tile can request a TV-shaped UI (e.g. youtube.com/tv). An optional ?ua=
	// override exists for on-device UA testing; harmless because it's loopback.
	mux.HandleFunc("/api/launch", func(w http.ResponseWriter, r *http.Request) {
		if !isLoopback(r) {
			http.Error(w, "loopback only", http.StatusForbidden)
			return
		}
		q := r.URL.Query()
		if sup.launchApp(q.Get("app"), q.Get("ua"), q.Get("h264") == "1") {
			w.WriteHeader(http.StatusNoContent)
		} else {
			http.Error(w, "unknown app", http.StatusNotFound)
		}
	})
	// /api/mediastats — loopback ground-truth readout for the codec experiment:
	// the CDP Media domain's captured player properties (codec/decoder/hw-vs-sw)
	// plus an independent getVideoPlaybackQuality snapshot.
	mux.HandleFunc("/api/mediastats", func(w http.ResponseWriter, r *http.Request) {
		if !isLoopback(r) {
			http.Error(w, "loopback only", http.StatusForbidden)
			return
		}
		c := sup.cur.Load()
		if c == nil {
			http.Error(w, "no page", http.StatusServiceUnavailable)
			return
		}
		out := map[string]interface{}{
			"quality": json.RawMessage(c.playbackQuality()),
			"media":   c.mediaSnapshot(),
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(out)
	})
	registerConfigRoutes(mux, cfg)
	registerAuthRoutes(mux, auth)
	if *debugHooks {
		sup.registerDebug(mux)
		log.Printf("DEBUG hooks enabled: /debug/{kill,hang,leave,status}")
	}
	if *allowUnauth {
		log.Printf("WARNING: -allow-unauth-ws set — /ws accepts UNAUTHENTICATED control (test mode)")
	}
	mux.Handle("/", http.FileServer(http.Dir(*webDir)))

	server := &http.Server{Addr: *httpAddr, Handler: mux}
	serve := server.ListenAndServe
	var local *http.Server
	if *useTLS {
		certPEM, keyPEM, err := genOrLoadCert(*certPath, *keyPath)
		if err != nil {
			log.Fatalf("tls cert: %v", err)
		}
		cert, err := tls.X509KeyPair(certPEM, keyPEM)
		if err != nil {
			log.Fatalf("tls keypair: %v", err)
		}
		// Loopback plain HTTP for the TV-side kiosk browser: 127.0.0.1 is already
		// a secure context (no WebCrypto needed there), and this sidesteps the
		// self-signed-cert handshake the local browser won't complete. NOT on LAN.
		local = &http.Server{Addr: "127.0.0.1" + portSuffix(*httpAddr), Handler: mux}
		log.Printf("loopback HTTP (TV browser) on %s", local.Addr)
		// TLS on the LAN for phones (WebCrypto secure context + confidentiality).
		server.Addr = *httpsAddr
		server.TLSConfig = &tls.Config{Certificates: []tls.Certificate{cert}}
		serve = func() error { return server.ListenAndServeTLS("", "") }
		log.Printf("self-signed TLS (phones) on %s — accept cert once. SANs: local IPs + pitv.local", *httpsAddr)
	} else {
		log.Printf("PiTV daemon: http+ws on %s, serving %s/ (managed=%v)", *httpAddr, *webDir, *launchFlag)
	}

	listenErr := make(chan error, 2)
	if local != nil {
		go func() { listenErr <- local.ListenAndServe() }()
	}
	go func() { listenErr <- serve() }()
	supervisorDone := make(chan struct{})
	go func() {
		defer close(supervisorDone)
		sup.start()
	}()
	var serverErr error
	select {
	case <-ctx.Done():
	case serverErr = <-listenErr:
	}
	stop()
	server.Close()
	if local != nil {
		local.Close()
	}
	<-supervisorDone
	if serverErr != nil {
		log.Fatal(serverErr)
	}
}

// portSuffix returns the ":port" part of a listen address (":8090" -> ":8090",
// "0.0.0.0:8090" -> ":8090").
func portSuffix(addr string) string {
	if i := strings.LastIndex(addr, ":"); i >= 0 {
		return addr[i:]
	}
	return ":8090"
}
