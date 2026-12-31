// Copyright 2026 The k8shell Authors.
// SPDX-License-Identifier: Apache-2.0

package k8shell

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"testing"
	"time"
)

// TestLive runs against a real installation: K8SHELL_URL with K8SHELL_TOKEN.
// It creates a workspace of K8SHELL_BLUEPRINT and deletes it.
func TestLive(t *testing.T) {
	server, blueprint := os.Getenv("K8SHELL_URL"), os.Getenv("K8SHELL_BLUEPRINT")
	if server == "" || blueprint == "" {
		t.Skip("K8SHELL_URL, K8SHELL_TOKEN and K8SHELL_BLUEPRINT are not set")
	}
	c := New(server, os.Getenv("K8SHELL_TOKEN"))
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	me, err := c.GetProfile(ctx)
	if err != nil {
		t.Fatal(err)
	}
	created, err := c.CreateWorkspace(ctx, WorkspaceCreateRequest{Username: me.Username, Blueprint: blueprint})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := c.DeleteWorkspace(context.Background(), created.Workspace, true); err != nil {
			t.Error(err)
		}
	}()
	events, err := c.MonitorWorkspace(ctx, created.MonitorURL)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := io.ReadAll(events); err != nil || !bytes.Contains(b, []byte("data:")) {
		t.Errorf("the job's events: %v, %q", err, b)
	}
	_ = events.Close()

	out, err := c.Exec(ctx, created.Workspace, ExecRequest{Command: "cat; exit 3", Stdin: "ž"})
	if err != nil || out.ExitCode == nil || *out.ExitCode != 3 || out.Stdout != "ž" {
		t.Fatalf("%+v, %v", out, err)
	}
	data := bytes.Repeat([]byte{0, 1, 0xfe, 0xff}, 6400)
	if err := c.WriteFile(ctx, created.Workspace, "sdk.bin", data); err != nil {
		t.Fatal(err)
	}
	if got, err := c.ReadFile(ctx, created.Workspace, "sdk.bin"); err != nil || !bytes.Equal(got, data) {
		t.Errorf("read %d bytes, %v", len(got), err)
	}
	var stdout bytes.Buffer
	status, err := c.ExecStream(ctx, created.Workspace, ExecRequest{Command: "cat sdk.bin"}, &stdout, nil)
	if err != nil || status.ExitCode == nil || *status.ExitCode != 0 || !bytes.Equal(stdout.Bytes(), data) {
		t.Errorf("streamed %d bytes, %+v, %v", stdout.Len(), status, err)
	}
	var apiErr *APIError
	if _, err := c.ReadFile(ctx, created.Workspace, "no-such-file"); !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusNotFound {
		t.Errorf("a missing file gives %v", err)
	}
	if ws, err := c.GetWorkspace(ctx, created.Workspace); err != nil || ws.Status != WorkspaceStatusRunning {
		t.Errorf("%+v, %v", ws, err)
	}
}
