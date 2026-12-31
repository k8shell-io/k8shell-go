// Copyright 2026 The k8shell Authors.
// SPDX-License-Identifier: Apache-2.0

package k8shell

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Exec runs a command in one of the token owner's workspaces and returns its
// output and exit code when it has ended. A non-zero exit code is not an
// error. At most 1 MiB of each of stdout and stderr is returned; use
// ExecStream for more, or to get the output as it is written. Cancelling ctx
// stops the command. It needs the permission workspace:exec.
func (c *Client) Exec(ctx context.Context, workspace string, req ExecRequest) (*ExecResult, error) {
	var out ExecResult
	err := c.do(ctx, call{
		method: http.MethodPost, path: "/workspaces/" + url.PathEscape(workspace) + "/exec",
		body: req, agent: true,
	}, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// ExecStatus is how a command ended. ExitCode is nil when it was stopped, for
// example by its timeout.
type ExecStatus struct {
	ExitCode   *int64 `json:"exitCode"`
	TimedOut   bool   `json:"timedOut"`
	DurationMs int64  `json:"durationMs"`
}

// ExecStream is Exec with the output written to stdout and stderr as it comes,
// byte for byte and without a limit. A nil writer discards the output.
func (c *Client) ExecStream(ctx context.Context, workspace string, req ExecRequest, stdout, stderr io.Writer) (*ExecStatus, error) {
	stdin := []byte(req.Stdin)
	if req.Encoding == ExecEncodingBase64 {
		var err error
		if stdin, err = base64.StdEncoding.DecodeString(req.Stdin); err != nil {
			return nil, fmt.Errorf("stdin is not base64: %w", err)
		}
	}
	req.Encoding = ExecEncodingBase64
	req.Stdin = base64.StdEncoding.EncodeToString(stdin)
	resp, err := c.send(ctx, call{
		method: http.MethodPost, path: "/workspaces/" + url.PathEscape(workspace) + "/exec",
		body: req, accept: "text/event-stream", agent: true,
	})
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	return readExecEvents(resp.Body, stdout, stderr)
}

// readExecEvents passes the output on and returns the command's status.
func readExecEvents(body io.Reader, stdout, stderr io.Writer) (*ExecStatus, error) {
	rd := bufio.NewReader(body)
	event := ""
	for {
		line, err := rd.ReadString('\n')
		if err != nil {
			if errors.Is(err, io.EOF) {
				err = io.ErrUnexpectedEOF
			}
			return nil, fmt.Errorf("the output ended before the command: %w", err)
		}
		line = strings.TrimRight(line, "\r\n")
		if v, ok := strings.CutPrefix(line, "event:"); ok {
			event = strings.TrimSpace(v)
			continue
		}
		data, ok := strings.CutPrefix(line, "data:")
		if !ok {
			continue // a comment or the end of an event
		}
		switch event {
		case "stdout", "stderr":
			var out struct {
				Data []byte `json:"data"` // base64 in JSON
			}
			if err := json.Unmarshal([]byte(data), &out); err != nil {
				return nil, fmt.Errorf("read the command's output: %w", err)
			}
			w := stdout
			if event == "stderr" {
				w = stderr
			}
			if w == nil {
				continue
			}
			if _, err := w.Write(out.Data); err != nil {
				return nil, err
			}
		case "exit":
			var st ExecStatus
			if err := json.Unmarshal([]byte(data), &st); err != nil {
				return nil, fmt.Errorf("read the command's status: %w", err)
			}
			return &st, nil
		case "error":
			var e struct {
				Msg string `json:"msg"`
			}
			_ = json.Unmarshal([]byte(data), &e)
			return nil, errors.New(e.Msg)
		}
	}
}
