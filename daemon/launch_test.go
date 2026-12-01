package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/gorilla/websocket"
)

type launchCall struct {
	Method string                 `json:"method"`
	Params map[string]interface{} `json:"params"`
}

func launchFixture(t *testing.T, failNavigate bool) (*cdp, func() []launchCall) {
	t.Helper()
	var mu sync.Mutex
	var calls []launchCall
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			var req cdpMessage
			if conn.ReadJSON(&req) != nil {
				return
			}
			params, _ := req.Params.(map[string]interface{})
			mu.Lock()
			calls = append(calls, launchCall{Method: req.Method, Params: params})
			mu.Unlock()
			response := map[string]interface{}{"id": req.ID, "result": map[string]interface{}{}}
			if req.Method == "Page.addScriptToEvaluateOnNewDocument" {
				response["result"] = map[string]string{"identifier": "fixture-script"}
			}
			if req.Method == "Page.navigate" {
				if failNavigate {
					response = map[string]interface{}{"id": req.ID, "error": map[string]string{"message": "fixture failure"}}
				} else {
					response["result"] = map[string]string{"frameId": "fixture-frame"}
				}
			}
			if conn.WriteJSON(response) != nil {
				return
			}
		}
	}))
	t.Cleanup(server.Close)
	url := "ws" + strings.TrimPrefix(server.URL, "http")
	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatal(err)
	}
	c := &cdp{conn: conn, done: make(chan struct{}), pend: make(map[int]chan json.RawMessage)}
	go c.readLoop()
	t.Cleanup(func() {
		conn.Close()
		<-c.done
	})
	// The test reads after all synchronous CDP calls have completed.
	return c, func() []launchCall {
		mu.Lock()
		defer mu.Unlock()
		return append([]launchCall(nil), calls...)
	}
}

func TestTVAndRemoteLaunchUseSameRegistryPolicy(t *testing.T) {
	ids := make([]string, 0, len(appCatalog))
	for id := range appCatalog {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		t.Run(id, func(t *testing.T) {
			config := &ConfigStore{data: Config{JellyfinURL: "http://media.example:8096"}}
			tvCDP, tvCalls := launchFixture(t, false)
			remoteCDP, remoteCalls := launchFixture(t, false)
			tv := &Supervisor{launcher: "http://127.0.0.1:8090/grid.html", defaultUA: "fixture-default", h264Script: "fixture-filter", cfg: config}
			remote := &Supervisor{launcher: tv.launcher, defaultUA: tv.defaultUA, h264Script: tv.h264Script, cfg: config}
			tv.cur.Store(tvCDP)
			remote.cur.Store(remoteCDP)

			req := httptest.NewRequest(http.MethodPost, "/api/launch?app="+id, nil)
			req.RemoteAddr = "127.0.0.1:1234"
			res := httptest.NewRecorder()
			launchHandler(tv).ServeHTTP(res, req)
			if res.Code != http.StatusNoContent {
				t.Fatalf("TV launch status = %d, body %q", res.Code, res.Body.String())
			}
			if got := execAction(remote, "LAUNCH", id); got.status != "applied" {
				t.Fatalf("remote launch = %+v", got)
			}
			if !reflect.DeepEqual(tvCalls(), remoteCalls()) {
				t.Fatalf("TV CDP policy = %#v; remote CDP policy = %#v", tvCalls(), remoteCalls())
			}
			if tv.curInput != remote.curInput {
				t.Fatalf("TV input policy = %q; remote input policy = %q", tv.curInput, remote.curInput)
			}
		})
	}
}

func TestLaunchRejectsUnknownAndURLWithoutChangingRuntime(t *testing.T) {
	c, calls := launchFixture(t, false)
	sup := &Supervisor{cfg: &ConfigStore{data: Config{JellyfinURL: "http://media.example:8096"}}}
	sup.cur.Store(c)
	for _, id := range []string{"unknown", "https://example.com"} {
		if got := sup.launchApp(id); got.status != "rejected" {
			t.Errorf("launchApp(%q) = %+v, want rejected", id, got)
		}
	}
	if len(calls()) != 0 {
		t.Fatalf("rejected IDs issued CDP calls: %#v", calls())
	}
}

func TestHomeAndFailedLaunchResetUAAndCodecPolicy(t *testing.T) {
	t.Run("switching providers", func(t *testing.T) {
		c, calls := launchFixture(t, false)
		sup := &Supervisor{defaultUA: "fixture-default", h264Script: "fixture-filter"}
		sup.cur.Store(c)
		if got := sup.launchApp("youtube"); got.status != "applied" {
			t.Fatalf("YouTube launch = %+v", got)
		}
		if got := sup.launchApp("spotify"); got.status != "applied" {
			t.Fatalf("Spotify launch = %+v", got)
		}
		gotCalls := calls()
		if sup.h264ScriptID != "" || gotCalls[3].Method != "Page.removeScriptToEvaluateOnNewDocument" || gotCalls[4].Params["userAgent"] != "fixture-default" {
			t.Fatalf("provider switch retained prior policy: id=%q calls=%#v", sup.h264ScriptID, gotCalls)
		}
	})
	t.Run("home", func(t *testing.T) {
		c, calls := launchFixture(t, false)
		sup := &Supervisor{ctx: context.Background(), launcher: "http://127.0.0.1:8090/grid.html", defaultUA: "fixture-default", h264ScriptID: "active-filter"}
		sup.cur.Store(c)
		sup.home()
		if sup.h264ScriptID != "" {
			t.Fatalf("Home retained codec filter id %q", sup.h264ScriptID)
		}
		gotCalls := calls()
		if len(gotCalls) != 3 || gotCalls[0].Method != "Page.removeScriptToEvaluateOnNewDocument" || gotCalls[1].Method != "Emulation.setUserAgentOverride" || gotCalls[2].Method != "Page.navigate" {
			t.Fatalf("Home reset calls = %#v", gotCalls)
		}
		if got := gotCalls[1].Params["userAgent"]; got != "fixture-default" {
			t.Fatalf("Home UA = %v, want default", got)
		}
	})
	t.Run("failed provider navigation", func(t *testing.T) {
		c, calls := launchFixture(t, true)
		sup := &Supervisor{defaultUA: "fixture-default", h264Script: "fixture-filter"}
		sup.cur.Store(c)
		got := sup.launchApp("youtube")
		if got.status != "unknown" || sup.h264ScriptID != "" {
			t.Fatalf("failed launch = %+v, codec filter id %q", got, sup.h264ScriptID)
		}
		gotCalls := calls()
		if gotCalls[len(gotCalls)-2].Method != "Page.removeScriptToEvaluateOnNewDocument" || gotCalls[len(gotCalls)-1].Method != "Emulation.setUserAgentOverride" {
			t.Fatalf("failed launch did not restore policy: %#v", gotCalls)
		}
		if ua := gotCalls[len(gotCalls)-1].Params["userAgent"]; ua != "fixture-default" {
			t.Fatalf("failed launch UA = %v, want default", ua)
		}
	})
}
