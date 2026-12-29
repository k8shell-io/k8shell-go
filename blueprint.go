// Copyright 2026 The k8shell Authors.
// SPDX-License-Identifier: AGPL-3.0-only

package k8shell

import (
	"context"

	"github.com/k8shell-io/common/pkg/models"
)

// ComposeBlueprint submits a k8shell file for the named user and returns the
// blueprint composed by merging it with the blueprint it is based on.
// Only admin tokens, or the user themself, may compose their own file.
func (c *Client) ComposeBlueprint(ctx context.Context, username string, k8shellFile *models.K8shellFile) (*models.Blueprint, error) {
	var bp models.Blueprint
	if err := c.postYAML(ctx, c.userPath(username)+"/blueprints/compose", k8shellFile, &bp); err != nil {
		return nil, err
	}
	return &bp, nil
}

// SetBlueprintOrgRoles sets the roles whose users in org may use the named
// global blueprint, replacing those org had set, and returns the result. "*"
// allows all users of org; no roles removes them. An organization's own
// blueprints name their roles in their document instead.
func (c *Client) SetBlueprintOrgRoles(ctx context.Context, org, blueprint string, roles []string) (*models.BlueprintOrgRoles, error) {
	if roles == nil {
		roles = []string{}
	}
	req := struct {
		Roles []string `json:"roles"`
	}{roles}
	var out models.BlueprintOrgRoles
	if err := c.put(ctx, "/api/v1/organizations/"+org+"/blueprints/"+blueprint+"/roles", req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
