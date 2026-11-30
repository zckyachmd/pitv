package main

import (
	"encoding/json"
	"testing"
)

func TestDecodeFocusState(t *testing.T) {
	for _, tc := range []struct {
		name, response, want string
	}{
		{"password", `{"result":{"value":"password"}}`, "password"},
		{"text", `{"result":{"value":"text"}}`, "text"},
		{"contenteditable", `{"result":{"value":"contenteditable"}}`, "contenteditable"},
		{"non-text control", `{"result":{"value":"checkbox"}}`, "control"},
		{"missing focus", `{"result":{"value":"none"}}`, "none"},
		{"unexpected browser output", `{"result":{"value":"synthetic-fixture"}}`, "unavailable"},
		{"evaluation exception", `{"result":{"value":"text"},"exceptionDetails":{"text":"synthetic-fixture"}}`, "unavailable"},
		{"malformed CDP response", `{`, "unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := decodeFocusState(json.RawMessage(tc.response)); got != tc.want {
				t.Fatalf("focus category = %q, want %q", got, tc.want)
			}
		})
	}
}
