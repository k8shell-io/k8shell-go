// Copyright 2026 The k8shell Authors.
// SPDX-License-Identifier: Apache-2.0

package k8shell

import (
	"context"
	"net/url"
)

// ListOrganizations returns the registered organizations. It needs the
// permission org:list.
func (c *Client) ListOrganizations(ctx context.Context) ([]Organization, error) {
	var orgs []Organization
	if err := c.get(ctx, "/organizations", nil, &orgs); err != nil {
		return nil, err
	}
	return orgs, nil
}

// GetOrganization returns a single organization by name. It needs the
// permission org:read.
func (c *Client) GetOrganization(ctx context.Context, name string) (*Organization, error) {
	var org Organization
	if err := c.get(ctx, "/organizations/"+url.PathEscape(name), nil, &org); err != nil {
		return nil, err
	}
	return &org, nil
}

// CreateOrganization registers a new organization and returns it. The name is
// a lowercase DNS label of at most 40 characters. It needs the permission
// org:create.
func (c *Client) CreateOrganization(ctx context.Context, req OrganizationCreateRequest) (*Organization, error) {
	var org Organization
	if err := c.post(ctx, "/organizations", req, &org); err != nil {
		return nil, err
	}
	return &org, nil
}

// UpdateOrganization applies a partial update to an organization's description
// and returns the updated record. The name is immutable and cannot be changed.
// It needs the permission org:update.
func (c *Client) UpdateOrganization(ctx context.Context, name string, req OrganizationUpdateRequest) (*Organization, error) {
	var org Organization
	if err := c.patch(ctx, "/organizations/"+url.PathEscape(name), req, &org); err != nil {
		return nil, err
	}
	return &org, nil
}

// DeleteOrganization removes an organization from the registry. req controls
// what happens to the organization's users and their workspaces — see
// OrganizationDeleteRequest. It returns when the deletion has started; the
// built-in organization "default" cannot be deleted. It needs the permission
// org:delete.
func (c *Client) DeleteOrganization(ctx context.Context, name string, req OrganizationDeleteRequest) error {
	return c.delete(ctx, "/organizations/"+url.PathEscape(name), nil, req)
}
