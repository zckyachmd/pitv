package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestSupervisorRetriesUnavailableCDP(t *testing.T) {
	var attachments atomic.Int32
	var available atomic.Bool
	server := testBrowser(t, func(w http.ResponseWriter, r *http.Request) {
		attachments.Add(1)
		if !available.Load() {
			http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
			return
		}
		serveBrowserTarget(w, r, false)
	})
	s := &Supervisor{ctx: context.Background(), cdpHost: strings.TrimPrefix(server.URL, "http://"), launcher: server.URL + "/grid.html"}
	s.alive.Store(true)

	for i := 1; i <= browserRetryLimit; i++ {
		s.retryAt = time.Time{}
		s.recover(nil, "CDP unavailable", false)
		if s.cur.Load() != nil || s.state.Load() != browserFailed || attachments.Load() != int32(i) {
			t.Fatalf("attempt %d: expected one failed reattach and no ready connection", i)
		}
		s.recover(nil, "retry before backoff expires", false)
		if attachments.Load() != int32(i) {
			t.Fatal("another attach attempted during backoff")
		}
	}
	if time.Until(s.retryAt) < browserRetryCooldown-time.Second {
		t.Fatal("retry budget did not trigger the longer cooldown")
	}
	available.Store(true)
	s.retryAt = time.Time{}
	s.recover(nil, "CDP available", false)
	c := s.cur.Load()
	if c == nil || s.state.Load() != browserReady {
		t.Fatal("reattachment did not restore the launcher")
	}
	defer c.conn.Close()
	s.recover(nil, "stale CDP failure", false)
	if s.cur.Load() != c || attachments.Load() != int32(browserRetryLimit+1) {
		t.Fatal("stale observation replaced the healthy connection")
	}
}

func TestSupervisorHangAndShutdown(t *testing.T) {
	var attachments atomic.Int32
	server := testBrowser(t, func(w http.ResponseWriter, r *http.Request) {
		serveBrowserTarget(w, r, attachments.Add(1) == 1)
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := &Supervisor{ctx: ctx, cdpHost: strings.TrimPrefix(server.URL, "http://"), launcher: server.URL + "/grid.html"}
	stopped := make(chan struct{})
	go func() {
		s.start()
		close(stopped)
	}()
	deadline := time.Now().Add(8 * time.Second)
	for s.recoveries.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if s.cur.Load() == nil || s.recoveries.Load() != 1 || attachments.Load() != 2 {
		t.Fatal("hung renderer did not recover exactly once")
	}
	cancel()
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("watchdog did not stop after cancellation")
	}
	if s.cur.Load() != nil || s.state.Load() != browserStopped {
		t.Fatal("shutdown left a ready connection")
	}
}

func TestSupervisorCancelsSingleFlightDiscovery(t *testing.T) {
	var requests atomic.Int32
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) == 1 {
			close(started)
		}
		<-r.Context().Done()
	}))
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := &Supervisor{ctx: ctx, cdpHost: strings.TrimPrefix(server.URL, "http://")}
	stopped := make(chan struct{})
	go func() {
		s.start()
		close(stopped)
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("discovery did not begin")
	}
	s.recover(nil, "concurrent Home", false)
	cancel()
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("shutdown did not cancel CDP discovery")
	}
	if requests.Load() != 1 || s.state.Load() != browserStopped {
		t.Fatal("discovery overlapped or continued after shutdown")
	}
}

func testBrowser(t *testing.T, target http.HandlerFunc) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/json/list", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode([]map[string]string{{
			"type": "page", "webSocketDebuggerUrl": "ws://" + r.Host + "/target",
		}})
	})
	mux.HandleFunc("/target", target)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

func serveBrowserTarget(w http.ResponseWriter, r *http.Request, hung bool) {
	upgrader := websocket.Upgrader{}
	c, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer c.Close()
	for {
		var cmd struct {
			ID     int
			Method string
			Params struct{ Expression string }
		}
		if err := c.ReadJSON(&cmd); err != nil {
			return
		}
		result := json.RawMessage(`{}`)
		switch cmd.Method {
		case "Page.addScriptToEvaluateOnNewDocument":
			result = json.RawMessage(`{"identifier":"nav"}`)
		case "Page.navigate":
			result = json.RawMessage(`{"frameId":"home"}`)
		case "Runtime.evaluate":
			if cmd.Params.Expression == "1+1" {
				if hung {
					continue
				}
			} else {
				result = json.RawMessage(`{"result":{"value":"Test Chromium"}}`)
			}
		}
		if err := c.WriteJSON(cdpMessage{ID: cmd.ID, Result: result}); err != nil {
			return
		}
	}
}
