// Copyright 2026 The k8shell Authors.
// SPDX-License-Identifier: Apache-2.0

package k8shell

import (
	"context"
	"net/url"
)

// ListRoles returns the roles assignable within org: those scoped to it plus
// all global roles. It needs the permission role:list.
func (c *Client) ListRoles(ctx context.Context, org string) ([]RoleInfo, error) {
	var roles []RoleInfo
	if err := c.get(ctx, "/organizations/"+url.PathEscape(org)+"/roles", nil, &roles); err != nil {
		return nil, err
	}
	return roles, nil
}

// GetRole returns the named role scoped to org (or a global role visible
// within it). The server has no single-role lookup endpoint, so this filters
// the result of ListRoles client-side. It needs the permission role:list.
func (c *Client) GetRole(ctx context.Context, org, name string) (*RoleInfo, error) {
	roles, err := c.ListRoles(ctx, org)
	if err != nil {
		return nil, err
	}
	for _, r := range roles {
		if r.Name == name {
			return &r, nil
		}
	}
	return nil, &APIError{StatusCode: 404, Message: "role not found"}
}

// CreateRole registers a new assignable role scoped to org and returns it.
// Global roles cannot be created through this method. It needs the permission
// role:create.
func (c *Client) CreateRole(ctx context.Context, org string, req RoleCreateRequest) (*RoleInfo, error) {
	var role RoleInfo
	if err := c.post(ctx, "/organizations/"+url.PathEscape(org)+"/roles", req, &role); err != nil {
		return nil, err
	}
	return &role, nil
}

// UpdateRole updates a role's description and returns the updated record. Name
// and org are immutable. Global roles cannot be updated through this method.
// It needs the permission role:update.
func (c *Client) UpdateRole(ctx context.Context, org, name string, req RoleUpdateRequest) (*RoleInfo, error) {
	var role RoleInfo
	if err := c.patch(ctx, "/organizations/"+url.PathEscape(org)+"/roles/"+url.PathEscape(name), req, &role); err != nil {
		return nil, err
	}
	return &role, nil
}

// DeleteRole removes a role from the registry. Fails if any user still holds
// the role. Global roles cannot be removed through this method. It needs the
// permission role:delete.
func (c *Client) DeleteRole(ctx context.Context, org, name string) error {
	return c.delete(ctx, "/organizations/"+url.PathEscape(org)+"/roles/"+url.PathEscape(name), nil, nil)
}
