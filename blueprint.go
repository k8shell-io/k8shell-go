// Copyright 2026 The k8shell Authors.
// SPDX-License-Identifier: Apache-2.0

package k8shell

import (
	"context"
	"net/url"
)

// SetBlueprintOrgRoles sets the roles whose users in org may use the named
// global blueprint, replacing those org had set, and returns the result. "*"
// allows all users of org; no roles removes them. An organization's own
// blueprints name their roles in their document instead. It needs the
// permission blueprints:write.
func (c *Client) SetBlueprintOrgRoles(ctx context.Context, org, blueprint string, roles []string) (*BlueprintOrgRoles, error) {
	if roles == nil {
		roles = []string{}
	}
	req := BlueprintOrgRolesRequest{Roles: roles}
	var out BlueprintOrgRoles
	if err := c.put(ctx, "/organizations/"+url.PathEscape(org)+"/blueprints/"+url.PathEscape(blueprint)+"/roles", req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
