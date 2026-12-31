// Copyright 2026 The k8shell Authors.
// SPDX-License-Identifier: Apache-2.0

package k8shell

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestExec(t *testing.T) {
	events := "event:start\ndata:{\"sessionId\":\"ex-1\"}\n\nevent:stdout\ndata:{\"data\":\"AP8=\"}\n\n: keep-alive\n\n" +
		"event:stderr\ndata:{\"data\":\"ZXJy\"}\n\n"
	end := "event:exit\ndata:{\"exitCode\":3,\"timedOut\":false,\"durationMs\":5}\n\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req ExecRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || r.Method != http.MethodPost || r.URL.Path != "/api/v1/workspaces/ws-1/exec" {
			t.Errorf("%s %s %v", r.Method, r.URL, err)
		}
		if r.Header.Get("Accept") != "text/event-stream" {
			_, _ = w.Write([]byte(`{"sessionId":"ex-1","exitCode":null,"timedOut":true,"stdout":"` + req.Command + `"}`))
			return
		}
		if in, _ := base64.StdEncoding.DecodeString(req.Stdin); req.Encoding != ExecEncodingBase64 || string(in) != "in" {
			t.Errorf("stdin %q %s", req.Stdin, req.Encoding)
		}
		switch req.Command {
		case "ok":
			_, _ = w.Write([]byte(events + end))
		case "cut":
			_, _ = w.Write([]byte(events))
		case "lost":
			_, _ = w.Write([]byte(events + "event:error\ndata:{\"msg\":\"lost\"}\n\n"))
		default:
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"status":409,"msg":"not running"}`))
		}
	}))
	defer srv.Close()
	c := New(srv.URL, "tok")
	ctx := context.Background()

	res, err := c.Exec(ctx, "ws-1", ExecRequest{Command: "id"})
	if err != nil || res.Stdout != "id" || !res.TimedOut || res.ExitCode != nil || res.SessionID != "ex-1" {
		t.Fatalf("%+v %v", res, err)
	}
	var out, errOut bytes.Buffer
	st, err := c.ExecStream(ctx, "ws-1", ExecRequest{Command: "ok", Stdin: "in"}, &out, &errOut)
	if err != nil || *st.ExitCode != 3 || out.String() != "\x00\xff" || errOut.String() != "err" {
		t.Errorf("%+v %v %q %q", st, err, out.String(), errOut.String())
	}
	if _, err := c.ExecStream(ctx, "ws-1", ExecRequest{Command: "cut", Stdin: "in"}, nil, nil); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("cut: %v", err)
	}
	if _, err := c.ExecStream(ctx, "ws-1", ExecRequest{Command: "lost", Stdin: "in"}, nil, nil); err == nil || err.Error() != "lost" {
		t.Errorf("lost: %v", err)
	}
	var apiErr *APIError
	if _, err := c.ExecStream(ctx, "ws-1", ExecRequest{Command: "x", Stdin: "in"}, nil, nil); !errors.As(err, &apiErr) || !strings.Contains(apiErr.Message, "not running") {
		t.Errorf("409: %v", err)
	}
}

// Requests that didn't reach the workspace's agent are repeated, others not.
func TestAgentUnreachable(t *testing.T) {
	defer func(d, i time.Duration) { agentStartTimeout, agentRetryInterval = d, i }(agentStartTimeout, agentRetryInterval)
	agentStartTimeout, agentRetryInterval = 300*time.Millisecond, time.Millisecond
	const refused = `{"status":"error","msg":"dial tcp 10.0.0.1:2822: connect: connection refused"}`
	var (
		calls, failures int
		status          int
		answer          string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if b, _ := io.ReadAll(r.Body); r.Method != http.MethodGet && len(b) == 0 {
			t.Error("the body wasn't sent again")
		}
		if calls <= failures {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(answer))
			return
		}
		if r.Header.Get("Accept") == "text/event-stream" {
			_, _ = w.Write([]byte("event:exit\ndata:{\"exitCode\":0}\n\n"))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	c := New(srv.URL, "t")
	ctx := context.Background()
	do := map[string]func(context.Context) error{
		"exec": func(ctx context.Context) error {
			_, err := c.Exec(ctx, "ws", ExecRequest{Command: "x"})
			return err
		},
		"stream": func(ctx context.Context) error {
			_, err := c.ExecStream(ctx, "ws", ExecRequest{Command: "x"}, nil, nil)
			return err
		},
		"read":  func(ctx context.Context) error { _, err := c.ReadFile(ctx, "ws", "f"); return err },
		"write": func(ctx context.Context) error { return c.WriteFile(ctx, "ws", "f", []byte("x")) },
		"other": func(ctx context.Context) error { _, err := c.GetWorkspace(ctx, "ws"); return err },
	}
	for _, tt := range []struct {
		name, answer string
		status       int
		repeated     bool
	}{
		{"refused", refused, 503, true},
		{"sftp", `{"msg":"failed to create sftp client"}`, 500, true},
		{"unavailable", `{"msg":"unavailable"}`, 503, false},
		{"failed", `{"msg":"connection refused"}`, 500, false},
	} {
		for n, f := range do {
			calls, failures, status, answer = 0, 2, tt.status, tt.answer
			err := f(ctx)
			if again := tt.repeated && n != "other"; again != (err == nil) || again != (calls == 3) || !again && calls != 1 {
				t.Errorf("%s %s: %d calls, %v", tt.name, n, calls, err)
			}
		}
	}
	calls, failures, status, answer = 0, 1<<30, 503, refused
	var apiErr *APIError
	if err := do["exec"](ctx); !errors.As(err, &apiErr) || calls < 2 {
		t.Errorf("after the timeout: %d calls, %v", calls, err)
	}
	agentStartTimeout, agentRetryInterval = time.Minute, time.Minute
	short, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	if err := do["exec"](short); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("canceled: %v", err)
	}
}
