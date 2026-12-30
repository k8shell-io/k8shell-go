// Copyright 2026 The k8shell Authors.
// SPDX-License-Identifier: AGPL-3.0-only

package k8shell

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/k8shell-io/common/pkg/models"
)

func TestExec(t *testing.T) {
	events := "event:start\ndata:{\"sessionId\":\"ex-1\"}\n\nevent:stdout\ndata:{\"data\":\"AP8=\"}\n\n: keep-alive\n\n" +
		"event:stderr\ndata:{\"data\":\"ZXJy\"}\n\n"
	end := "event:exit\ndata:{\"exitCode\":3,\"timedOut\":false,\"durationMs\":5}\n\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req models.ExecRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || r.Method != http.MethodPost || r.URL.Path != "/api/v1/workspaces/ws-1/exec" {
			t.Errorf("%s %s %v", r.Method, r.URL, err)
		}
		if r.Header.Get("Accept") != "text/event-stream" {
			_, _ = w.Write([]byte(`{"sessionId":"ex-1","exitCode":null,"timedOut":true,"stdout":"` + req.Command + `"}`))
			return
		}
		if in, _ := req.StdinBytes(); req.Encoding != models.ExecEncodingBase64 || string(in) != "in" {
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

	res, err := c.Exec(ctx, "ws-1", models.ExecRequest{Command: "id"})
	if err != nil || res.Stdout != "id" || !res.TimedOut || res.ExitCode != nil || res.SessionID != "ex-1" {
		t.Fatalf("%+v %v", res, err)
	}
	var out, errOut bytes.Buffer
	st, err := c.ExecStream(ctx, "ws-1", models.ExecRequest{Command: "ok", Stdin: "in"}, &out, &errOut)
	if err != nil || *st.ExitCode != 3 || out.String() != "\x00\xff" || errOut.String() != "err" {
		t.Errorf("%+v %v %q %q", st, err, out.String(), errOut.String())
	}
	if _, err := c.ExecStream(ctx, "ws-1", models.ExecRequest{Command: "cut", Stdin: "in"}, nil, nil); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("cut: %v", err)
	}
	if _, err := c.ExecStream(ctx, "ws-1", models.ExecRequest{Command: "lost", Stdin: "in"}, nil, nil); err == nil || err.Error() != "lost" {
		t.Errorf("lost: %v", err)
	}
	var apiErr *APIError
	if _, err := c.ExecStream(ctx, "ws-1", models.ExecRequest{Command: "x", Stdin: "in"}, nil, nil); !errors.As(err, &apiErr) || !strings.Contains(apiErr.Message, "not running") {
		t.Errorf("409: %v", err)
	}
}
