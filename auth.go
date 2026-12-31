// Copyright 2026 The k8shell Authors.
// SPDX-License-Identifier: Apache-2.0

package k8shell

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
)

// CapabilityOnboardUserWebFlow is the provider capability required for browser-based login.
const CapabilityOnboardUserWebFlow = "OnboardUserWebFlow"

// ListProviders returns the names of identity providers that support the
// OnboardUserWebFlow capability (i.e. browser-based login).
func (c *Client) ListProviders(ctx context.Context) ([]string, error) {
	var providers []ProviderInfo
	if err := c.get(ctx, "/auth/providers", nil, &providers); err != nil {
		return nil, err
	}
	var names []string
	for _, p := range providers {
		for _, cap := range p.Capabilities {
			if cap == CapabilityOnboardUserWebFlow {
				names = append(names, p.Name)
				break
			}
		}
	}
	return names, nil
}

// UserToken is the token issued by a browser login.
type UserToken struct {
	Username string `json:"username"`
	Token    string `json:"token"`
}

// PollToken checks whether the PAT for the given OAuth state is ready. Returns
// (nil, nil) when the login is still pending (202 Accepted), or (token, nil)
// once the token is issued (200 OK). The error is an [APIError] with the
// status 410 when the server knows no pending login for the state (before the
// browser has opened the login URL, after the token was picked up, or when it
// has expired), and 422 when no token could be issued.
func (c *Client) PollToken(ctx context.Context, state string) (*UserToken, error) {
	resp, err := c.send(ctx, call{method: http.MethodGet, path: "/auth/token", query: url.Values{"state": {state}}})
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusAccepted {
		return nil, nil
	}
	var token UserToken
	if err := json.NewDecoder(resp.Body).Decode(&token); err != nil {
		return nil, err
	}
	return &token, nil
}
