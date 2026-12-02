// Copyright 2026 The k8shell Authors.
// SPDX-License-Identifier: AGPL-3.0-only

package k8shell

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/k8shell-io/common/pkg/models"
)

func TestClusterCalls(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Method+" "+r.URL.RequestURI())
		if r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("no token on %s", r.URL)
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/clusters/plans":
			_, _ = w.Write([]byte(`[{"name":"small","workers":2}]`))
		case "GET /api/v1/clusters":
			_, _ = w.Write([]byte(`[{"id":"tc-1","name":"lab","phase":"ready"}]`))
		case "GET /api/v1/clusters/tc-1":
			_, _ = w.Write([]byte(`{"id":"tc-1","name":"lab","phase":"ready"}`))
		case "POST /api/v1/clusters":
			var req models.CreateTrainingClusterRequest
			b, _ := io.ReadAll(r.Body)
			if json.Unmarshal(b, &req) != nil || req.Name != "lab" || req.Plan != "small" || req.Username != "" {
				t.Errorf("create body %s", b)
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"tc-1","name":"lab","phase":"provisioning"}`))
		case "DELETE /api/v1/clusters/tc-1":
			w.WriteHeader(http.StatusAccepted)
		case "GET /api/v1/clusters/tc-1/kubeconfig":
			if r.Header.Get("Accept") != "application/yaml" {
				t.Errorf("kubeconfig accept %q", r.Header.Get("Accept"))
			}
			_, _ = w.Write([]byte("apiVersion: v1\nkind: Config\n"))
		case "GET /api/v1/clusters/tc-2/kubeconfig":
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"status":403,"msg":"Forbidden"}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusTeapot)
		}
	}))
	defer srv.Close()
	c := New(srv.URL, "tok")
	ctx := context.Background()

	if p, err := c.ListClusterPlans(ctx); err != nil || len(p) != 1 || p[0].Workers != 2 {
		t.Fatalf("plans %v %v", p, err)
	}
	if l, err := c.ListClusters(ctx, "", false); err != nil || len(l) != 1 || l[0].ID != "tc-1" {
		t.Fatalf("list %v %v", l, err)
	}
	if _, err := c.ListClusters(ctx, "alice", true); err != nil {
		t.Fatal(err)
	}
	if cl, err := c.GetCluster(ctx, "tc-1"); err != nil || cl.Phase != "ready" {
		t.Fatalf("get %v %v", cl, err)
	}
	if cl, err := c.CreateCluster(ctx, models.CreateTrainingClusterRequest{Name: "lab", Plan: "small"}); err != nil || cl.Phase != "provisioning" {
		t.Fatalf("create %v %v", cl, err)
	}
	if err := c.DeleteCluster(ctx, "tc-1"); err != nil {
		t.Fatal(err)
	}
	if kc, err := c.GetClusterKubeconfig(ctx, "tc-1"); err != nil || string(kc) != "apiVersion: v1\nkind: Config\n" {
		t.Fatalf("kubeconfig %q %v", kc, err)
	}
	_, err := c.GetClusterKubeconfig(ctx, "tc-2")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusForbidden || apiErr.Message != "Forbidden" {
		t.Fatalf("kubeconfig error %v", err)
	}
	if got[2] != "GET /api/v1/clusters?all=true&username=alice" {
		t.Errorf("list query %q", got[2])
	}
}
