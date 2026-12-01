package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

func TestParseDelta(t *testing.T) {
	for _, tc := range []struct {
		value string
		ok    bool
	}{
		{"1,-2", true},
		{"2000,-2000", true},
		{"2000.1,0", false},
		{"NaN,0", false},
		{"+Inf,0", false},
		{"1e999,0", false},
		{"1", false},
		{"1,2,3", false},
		{"x,2", false},
		{" ,2", false},
	} {
		t.Run(tc.value, func(t *testing.T) {
			_, _, ok := parseDelta(tc.value)
			if ok != tc.ok {
				t.Fatalf("parseDelta(%q) ok=%t, want %t", tc.value, ok, tc.ok)
			}
		})
	}
}

func TestParseWSInputRejectsMalformedAndUnknownFields(t *testing.T) {
	for _, payload := range []string{
		`{"type":"cmd","action":"UP"} trailing`,
		`{"type":"cmd","action":"UP","url":"https://example.com"}`,
		`{"type":"cmd","seq":"one","action":"UP"}`,
		`{"type":"cmd","action":`,
	} {
		if _, err := parseWSInput([]byte(payload)); err == nil {
			t.Errorf("parseWSInput(%q) unexpectedly succeeded", payload)
		}
	}
	if _, err := parseWSInput([]byte{'{', '"', 'x', '"', ':', '"', 0xff, '"', '}'}); err == nil {
		t.Fatal("parseWSInput accepted invalid UTF-8")
	}
	if in, err := parseWSInput([]byte(`{"type":"cmd","seq":1,"action":"UP"}`)); err != nil || in.Action != "UP" {
		t.Fatalf("valid command parse = %+v, %v", in, err)
	}
}

func FuzzParseWSInput(f *testing.F) {
	for _, seed := range []string{
		`{"type":"cmd","seq":1,"action":"UP"}`,
		`{"type":"cmd","seq":1,"action":"LAUNCH","text":"youtube"}`,
		`{"type":"cmd","action":"UP","url":"https://example.com"}`,
		`{"type":"cmd","action":} trailing`,
		`null`,
	} {
		f.Add([]byte(seed))
	}
	f.Add([]byte{'{', '"', 'x', '"', ':', '"', 0xff, '"', '}'})
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = parseWSInput(data)
	})
}

func TestExecActionRejectsInvalidPayloads(t *testing.T) {
	for _, tc := range []struct{ action, text, code string }{
		{"BOGUS", "", "action_rejected"},
		{"UP", "unexpected", "unexpected_payload"},
		{"TEXT", strings.Repeat("x", 257), "text_too_large"},
		{"POINTER", "NaN,0", "invalid_delta"},
		{"SCROLL", "0,2001", "invalid_delta"},
		{"SCROLL", strings.Repeat("1", 65), "invalid_delta"},
		{"LAUNCH", "https://example.com", "app_rejected"},
	} {
		t.Run(tc.action+"/"+tc.code, func(t *testing.T) {
			got := execAction(&Supervisor{}, tc.action, tc.text)
			if got.status != "rejected" || got.code != tc.code {
				t.Fatalf("execAction() = %+v, want rejected/%s", got, tc.code)
			}
		})
	}
}

func TestExecActionDistinguishesUnavailableAndUnconfirmed(t *testing.T) {
	for _, action := range []string{"UP", "POINTER", "SCROLL", "CLICK"} {
		text := ""
		if action == "POINTER" || action == "SCROLL" {
			text = "1,1"
		}
		if got := execAction(&Supervisor{}, action, text); got.status != "unavailable" {
			t.Fatalf("%s without a runtime: got %+v, want unavailable", action, got)
		}
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		var request cdpMessage
		if err := conn.ReadJSON(&request); err != nil {
			return
		}
		_ = conn.WriteJSON(map[string]interface{}{"id": request.ID, "error": map[string]interface{}{"message": `fixture "failure`}})
	}))
	defer server.Close()

	url := "ws" + strings.TrimPrefix(server.URL, "http")
	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatal(err)
	}
	c := &cdp{conn: conn, done: make(chan struct{}), pend: make(map[int]chan json.RawMessage)}
	go c.readLoop()
	sup := &Supervisor{}
	sup.cur.Store(c)
	defer conn.Close()

	got := execAction(sup, "TEXT", "fixture")
	if got.status != "unknown" || got.code != "dispatch_unconfirmed" {
		t.Fatalf("CDP error: got %+v, want unknown/dispatch_unconfirmed", got)
	}
}

func TestServeWSReturnsTruthfulActionOutcomes(t *testing.T) {
	auth := NewAuth(filepath.Join(t.TempDir(), "devices.json"))
	server := httptest.NewServer(serveWS(&Supervisor{}, auth, true))
	defer server.Close()
	url := "ws" + strings.TrimPrefix(server.URL, "http")
	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var state wsFocus
	for state.Type != "state" {
		var initial wsOut
		if err := conn.ReadJSON(&initial); err != nil {
			t.Fatalf("read initial remote state: %v", err)
		}
		state.Type = initial.Type
	}

	if err := conn.WriteJSON(wsIn{Type: "cmd", Seq: 1, Action: "UP"}); err != nil {
		t.Fatal(err)
	}
	var result wsOut
	if err := conn.ReadJSON(&result); err != nil {
		t.Fatal(err)
	}
	if result.Type != "result" || result.Status != "unavailable" || result.Action != "UP" || result.Seq != 1 {
		t.Fatalf("unavailable outcome = %+v", result)
	}

	if err := conn.WriteMessage(websocket.TextMessage, []byte(`{"type":"cmd","action":`)); err != nil {
		t.Fatal(err)
	}
	if err := conn.ReadJSON(&result); err != nil {
		t.Fatal(err)
	}
	if result.Status != "rejected" || result.Code != "invalid_payload" {
		t.Fatalf("malformed outcome = %+v", result)
	}
}
