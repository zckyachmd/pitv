package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

var cdpHTTPClient = &http.Client{Timeout: time.Second}

func discoverPageWS(ctx context.Context, host, hint string) (string, error) {
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+host+"/json/list", nil)
		if err != nil {
			return "", err
		}
		resp, err := cdpHTTPClient.Do(req)
		if err == nil {
			var targets []struct {
				Type                 string `json:"type"`
				URL                  string `json:"url"`
				WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
			}
			err = json.NewDecoder(resp.Body).Decode(&targets)
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK && err == nil {
				fallback := ""
				for _, target := range targets {
					if target.Type != "page" || target.WebSocketDebuggerURL == "" {
						continue
					}
					if hint != "" && strings.Contains(target.URL, hint) {
						return target.WebSocketDebuggerURL, nil
					}
					if fallback == "" {
						fallback = target.WebSocketDebuggerURL
					}
				}
				if fallback != "" {
					return fallback, nil
				}
			}
		}
		if err := pause(ctx, 300*time.Millisecond); err != nil {
			return "", fmt.Errorf("await CDP page: %w", err)
		}
	}
}

func dialCDP(ctx context.Context, host, hint string) (*cdp, error) {
	wsURL, err := discoverPageWS(ctx, host, hint)
	if err != nil {
		return nil, err
	}
	conn, _, err := websocket.DefaultDialer.DialContext(ctx, wsURL, nil)
	if err != nil {
		return nil, err
	}
	c := &cdp{
		conn: conn, pend: make(map[int]chan json.RawMessage),
		mediaProps: map[string]map[string]string{}, done: make(chan struct{}),
	}
	go c.readLoop()
	return c, nil
}

func (c *cdp) call(method string, params interface{}) (json.RawMessage, error) {
	return c.callContext(context.Background(), method, params)
}

func (c *cdp) callContext(ctx context.Context, method string, params interface{}) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	ch := make(chan json.RawMessage, 1)
	id, err := c.write(ctx, method, params, ch)
	defer func() {
		c.pendMu.Lock()
		delete(c.pend, id)
		c.pendMu.Unlock()
	}()
	if err != nil {
		return nil, err
	}
	select {
	case res := <-ch:
		if len(res) > 0 && res[0] == 0 {
			return nil, fmt.Errorf("CDP %s returned a protocol error", method)
		}
		return res, nil
	case <-c.done:
		return nil, fmt.Errorf("CDP closed during %s", method)
	case <-ctx.Done():
		return nil, fmt.Errorf("CDP %s: %w", method, ctx.Err())
	}
}

// sendAsync writes without waiting for a response on the pointer input path.
func (c *cdp) sendAsync(method string, params interface{}) error {
	_, err := c.write(context.Background(), method, params, nil)
	return err
}

func (c *cdp) write(ctx context.Context, method string, params interface{}, reply chan json.RawMessage) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	c.id++
	id := c.id
	if reply != nil {
		c.pendMu.Lock()
		c.pend[id] = reply
		c.pendMu.Unlock()
	}
	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(time.Second)
	}
	c.conn.SetWriteDeadline(deadline)
	return id, c.conn.WriteJSON(cdpMessage{ID: id, Method: method, Params: params})
}

func (c *cdp) ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 750*time.Millisecond)
	defer cancel()
	res, err := c.callContext(ctx, "Runtime.evaluate", map[string]interface{}{
		"expression": "1+1", "returnByValue": true,
	})
	if err == nil && bytes.Contains(res, []byte("__error")) {
		return fmt.Errorf("CDP renderer evaluation failed")
	}
	return err
}
