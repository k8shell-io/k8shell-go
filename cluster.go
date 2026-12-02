// Copyright 2026 The k8shell Authors.
// SPDX-License-Identifier: AGPL-3.0-only

package k8shell

import (
	"context"
	"io"
	"net/http"
	"net/url"

	"github.com/k8shell-io/common/pkg/models"
)

// Training clusters (k8shell#52): a user's own Kubernetes clusters, reachable
// from the owner's workspaces only. What a token may do is decided by the
// API server's policy; a workspace token covers its owner's clusters.

// ListClusterPlans returns the plans training clusters can be created from.
func (c *Client) ListClusterPlans(ctx context.Context) ([]models.TrainingClusterPlan, error) {
	var plans []models.TrainingClusterPlan
	if err := c.get(ctx, "/api/v1/clusters/plans", &plans); err != nil {
		return nil, err
	}
	return plans, nil
}

// ListClusters returns training clusters: the caller's own when username is
// empty and all is false, username's when set, or with all every cluster the
// caller may see.
func (c *Client) ListClusters(ctx context.Context, username string, all bool) ([]models.TrainingCluster, error) {
	q := url.Values{}
	if username != "" {
		q.Set("username", username)
	}
	if all {
		q.Set("all", "true")
	}
	path := "/api/v1/clusters"
	if len(q) > 0 {
		path += "?" + q.Encode()
	}
	var clusters []models.TrainingCluster
	if err := c.get(ctx, path, &clusters); err != nil {
		return nil, err
	}
	return clusters, nil
}

// GetCluster returns one training cluster by its ID.
func (c *Client) GetCluster(ctx context.Context, id string) (*models.TrainingCluster, error) {
	var cl models.TrainingCluster
	if err := c.get(ctx, "/api/v1/clusters/"+url.PathEscape(id), &cl); err != nil {
		return nil, err
	}
	return &cl, nil
}

// CreateCluster starts creating a training cluster; it is returned in the
// provisioning phase. req.Username empty creates it for the caller.
func (c *Client) CreateCluster(ctx context.Context, req models.CreateTrainingClusterRequest) (*models.TrainingCluster, error) {
	var cl models.TrainingCluster
	if err := c.post(ctx, "/api/v1/clusters", req, &cl); err != nil {
		return nil, err
	}
	return &cl, nil
}

// DeleteCluster starts deleting a training cluster.
func (c *Client) DeleteCluster(ctx context.Context, id string) error {
	return c.delete(ctx, "/api/v1/clusters/"+url.PathEscape(id))
}

// GetClusterKubeconfig returns a training cluster's admin kubeconfig (YAML).
// It holds the cluster's admin credentials: keep it private.
func (c *Client) GetClusterKubeconfig(ctx context.Context, id string) ([]byte, error) {
	return c.getRaw(ctx, "/api/v1/clusters/"+url.PathEscape(id)+"/kubeconfig", "application/yaml")
}

// getRaw is get for a non-JSON body, returned as is.
func (c *Client) getRaw(ctx context.Context, path, accept string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.server+path, nil)
	if err != nil {
		return nil, err
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	req.Header.Set("Accept", accept)
	if c.debug {
		c.debugRequest(req)
	}
	if c.curl {
		c.printCurl(req, nil)
		return nil, ErrDryRun
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if c.debug {
		c.debugResponse(resp)
	}
	if resp.StatusCode >= 400 {
		return nil, newAPIError(resp)
	}
	return io.ReadAll(resp.Body)
}
