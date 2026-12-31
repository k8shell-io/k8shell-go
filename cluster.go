// Copyright 2026 The k8shell Authors.
// SPDX-License-Identifier: Apache-2.0

package k8shell

import (
	"context"
	"net/http"
	"net/url"
)

// Clusters (k8shell#52): a user's own Kubernetes clusters, reachable
// from the owner's workspaces only. What a token may do is decided by the
// API server's policy; a workspace token covers its owner's clusters.

// ListClusterPlans returns the plans clusters can be created from.
func (c *Client) ListClusterPlans(ctx context.Context) ([]ClusterPlan, error) {
	var plans []ClusterPlan
	if err := c.get(ctx, "/clusters/plans", nil, &plans); err != nil {
		return nil, err
	}
	return plans, nil
}

// ListClusters returns clusters: the caller's own when username is empty and
// all is false, username's when set, or with all every cluster the caller may
// see. It needs the permission cluster:list.
func (c *Client) ListClusters(ctx context.Context, username string, all bool) ([]Cluster, error) {
	q := url.Values{}
	if username != "" {
		q.Set("username", username)
	}
	if all {
		q.Set("all", "true")
	}
	var clusters []Cluster
	if err := c.get(ctx, "/clusters", q, &clusters); err != nil {
		return nil, err
	}
	return clusters, nil
}

// GetCluster returns one cluster by its ID. It needs the permission
// cluster:read.
func (c *Client) GetCluster(ctx context.Context, id string) (*Cluster, error) {
	var cl Cluster
	if err := c.get(ctx, "/clusters/"+url.PathEscape(id), nil, &cl); err != nil {
		return nil, err
	}
	return &cl, nil
}

// CreateCluster starts creating a cluster; it is returned in the provisioning
// phase. req.Username empty creates it for the caller. It needs the permission
// cluster:create.
func (c *Client) CreateCluster(ctx context.Context, req CreateClusterRequest) (*Cluster, error) {
	var cl Cluster
	if err := c.post(ctx, "/clusters", req, &cl); err != nil {
		return nil, err
	}
	return &cl, nil
}

// DeleteCluster starts deleting a cluster. It needs the permission
// cluster:delete.
func (c *Client) DeleteCluster(ctx context.Context, id string) error {
	return c.delete(ctx, "/clusters/"+url.PathEscape(id), nil, nil)
}

// GetClusterKubeconfig returns a cluster's admin kubeconfig (YAML). It holds
// the cluster's admin credentials: keep it private. It needs the permission
// cluster:kubeconfig.
func (c *Client) GetClusterKubeconfig(ctx context.Context, id string) ([]byte, error) {
	return c.raw(ctx, call{method: http.MethodGet, path: "/clusters/" + url.PathEscape(id) + "/kubeconfig", accept: "application/yaml"})
}
