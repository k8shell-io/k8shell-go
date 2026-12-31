// Copyright 2026 The k8shell Authors.
// SPDX-License-Identifier: Apache-2.0

package k8shell

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// WorkspaceCreateRequest is the payload for creating a workspace. Username and
// one of these must be set: Blueprint, RepoOwner and RepoName, or, to add the
// workspace to a workload that already runs, Namespace and WorkloadName.
type WorkspaceCreateRequest struct {
	Username  string `json:"username"`
	Blueprint string `json:"blueprint,omitempty"`
	RepoOwner string `json:"repoOwner,omitempty"`
	RepoName  string `json:"repoName,omitempty"`
	RepoRef   string `json:"repoRef,omitempty"`

	// Cluster is one of the user's clusters to create the workspace in.
	Cluster      string `json:"cluster,omitempty"`
	Namespace    string `json:"namespace,omitempty"`
	WorkloadName string `json:"workloadName,omitempty"`
	WorkloadKind string `json:"workloadKind,omitempty"`
	Pod          string `json:"pod,omitempty"`
}

// WorkspaceCreateResponse is the 202 Accepted body returned by CreateWorkspace.
type WorkspaceCreateResponse struct {
	Workspace  string `json:"workspace"`
	JobID      string `json:"jobId"`
	MonitorURL string `json:"monitorUrl"`
}

// ListWorkspaces returns workspaces visible to the authenticated token. When
// username is non-empty they are those of that user. Without a username they
// are the token owner's own, or with all those of every owner the token may
// see. It needs the permission workspace:list.
func (c *Client) ListWorkspaces(ctx context.Context, username string, all bool) ([]WorkspaceListItem, error) {
	q := url.Values{}
	if username != "" {
		q.Set("username", username)
	}
	if all {
		q.Set("all", "true")
	}
	var workspaces []WorkspaceListItem
	if err := c.get(ctx, "/workspaces", q, &workspaces); err != nil {
		return nil, err
	}
	return workspaces, nil
}

// CreateWorkspace submits a workspace creation request and returns the 202
// response containing the workspace name, job ID, and SSE monitor URL. With
// neither a blueprint nor a repository the server uses the default blueprint
// of the user. It answers 409 when the workspace exists already or a quota is
// exceeded. It needs the permission workspace:create.
func (c *Client) CreateWorkspace(ctx context.Context, req WorkspaceCreateRequest) (*WorkspaceCreateResponse, error) {
	var resp WorkspaceCreateResponse
	if err := c.post(ctx, "/workspaces", req, &resp); err != nil {
		return nil, err
	}
	cleanMonitorURL(&resp)
	return &resp, nil
}

// cleanMonitorURL strips a duplicated jobId segment that some server versions
// emit in a WorkspaceCreateResponse's MonitorURL.
func cleanMonitorURL(resp *WorkspaceCreateResponse) {
	if resp.JobID != "" && strings.Count(resp.MonitorURL, resp.JobID) > 1 {
		if idx := strings.LastIndex(resp.MonitorURL, "/"+resp.JobID); idx >= 0 {
			resp.MonitorURL = resp.MonitorURL[:idx]
		}
	}
}

// GetWorkspace returns the details of the named workspace. It needs the
// permission workspace:read.
func (c *Client) GetWorkspace(ctx context.Context, name string) (*WorkspaceDetails, error) {
	var ws WorkspaceDetails
	if err := c.get(ctx, "/workspaces/"+url.PathEscape(name), nil, &ws); err != nil {
		return nil, err
	}
	return &ws, nil
}

// StartWorkspace starts a previously stopped workspace and returns the 202
// response containing the workspace name, job ID, and SSE monitor URL —
// starting is a streamed provisioning operation on the server, the same as
// CreateWorkspace. It needs the permission workspace:delete, which also covers
// stopping, and workspace:start:force for a workspace whose schedule has
// expired.
func (c *Client) StartWorkspace(ctx context.Context, name string) (*WorkspaceCreateResponse, error) {
	var resp WorkspaceCreateResponse
	if err := c.post(ctx, "/workspaces/"+url.PathEscape(name)+"/start", nil, &resp); err != nil {
		return nil, err
	}
	cleanMonitorURL(&resp)
	return &resp, nil
}

// DeleteWorkspace shuts down the named workspace. When deleteData is true,
// workspace storage is permanently deleted. It needs the permission
// workspace:delete.
func (c *Client) DeleteWorkspace(ctx context.Context, name string, deleteData bool) error {
	q := url.Values{}
	if deleteData {
		q.Set("delete", "true")
	}
	return c.delete(ctx, "/workspaces/"+url.PathEscape(name), q, nil)
}

// MonitorWorkspace opens an SSE stream at monitorURL and returns the response
// body for the caller to consume. monitorURL may be a full URL or a path
// relative to the client's server, but not on another server: that would get
// the token. The caller is responsible for closing the returned ReadCloser.
// The data line of each event is a JSON [WorkspaceStreamEvent]. The server
// sends the events of the job from the start and closes the stream when the
// job has ended; the last event of the type status holds the outcome. It needs
// the permission workspace:read on the job's workspace.
func (c *Client) MonitorWorkspace(ctx context.Context, monitorURL string) (io.ReadCloser, error) {
	server, err := url.Parse(c.server)
	if err != nil {
		return nil, err
	}
	target, err := server.Parse(monitorURL)
	if err != nil {
		return nil, err
	}
	if target.Scheme != server.Scheme || target.Host != server.Host {
		return nil, fmt.Errorf("the monitor URL %s is not on %s", monitorURL, c.server)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "text/event-stream")
	resp, err := c.sendRequest(req, nil)
	if err != nil {
		return nil, err
	}
	return resp.Body, nil
}

// ReadFile returns the content of a file in one of the token owner's
// workspaces. A relative path starts at the user's home directory. It needs
// the permission workspace:files.
func (c *Client) ReadFile(ctx context.Context, workspace, path string) ([]byte, error) {
	return c.raw(ctx, call{
		method: http.MethodGet, path: "/workspaces/" + url.PathEscape(workspace) + "/files",
		query: url.Values{"path": {path}}, accept: "application/octet-stream", agent: true,
	})
}

// WriteFile writes a file of up to 20 MB, replacing what it had; see ReadFile.
// It needs the permission workspace:files.
func (c *Client) WriteFile(ctx context.Context, workspace, path string, data []byte) error {
	return c.do(ctx, call{
		method: http.MethodPut, path: "/workspaces/" + url.PathEscape(workspace) + "/files",
		query: url.Values{"path": {path}}, body: data, agent: true,
	}, nil)
}
