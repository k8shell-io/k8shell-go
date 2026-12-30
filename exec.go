// Copyright 2026 The k8shell Authors.
// SPDX-License-Identifier: AGPL-3.0-only

package k8shell

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/k8shell-io/common/pkg/models"
)

// Exec runs a command in one of the token owner's workspaces and returns its
// output and exit code when it has ended. A non-zero exit code is not an
// error. At most 1 MiB of each of stdout and stderr is returned; use ExecStream
// for more, or to get the output as it is written. Cancelling ctx stops the
// command.
func (c *Client) Exec(ctx context.Context, workspace string, req models.ExecRequest) (*models.ExecResult, error) {
	var out models.ExecResult
	if err := c.post(ctx, "/api/v1/workspaces/"+workspace+"/exec", req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ExecStream is Exec with the output written to stdout and stderr as it comes,
// byte for byte and without a limit. A nil writer discards the output.
func (c *Client) ExecStream(ctx context.Context, workspace string, req models.ExecRequest, stdout, stderr io.Writer) (*models.ExecStatus, error) {
	stdin, err := req.StdinBytes()
	if err != nil {
		return nil, err
	}
	req.Encoding = models.ExecEncodingBase64
	req.Stdin = base64.StdEncoding.EncodeToString(stdin)
	b, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, c.server+"/api/v1/workspaces/"+workspace+"/exec", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	if c.token != "" {
		r.Header.Set("Authorization", "Bearer "+c.token)
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "text/event-stream")
	if c.debug {
		c.debugRequest(r)
	}
	if c.curl {
		c.printCurl(r, b)
		return nil, ErrDryRun
	}
	resp, err := c.http.Do(r)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if c.debug {
		c.debugResponse(resp)
	}
	if resp.StatusCode >= 400 {
		return nil, newAPIError(resp)
	}
	return readExecEvents(resp.Body, stdout, stderr)
}

// readExecEvents passes the output on and returns the command's status.
func readExecEvents(body io.Reader, stdout, stderr io.Writer) (*models.ExecStatus, error) {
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
			var st models.ExecStatus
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
