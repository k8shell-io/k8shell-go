// Copyright 2026 The k8shell Authors.
// SPDX-License-Identifier: AGPL-3.0-only

package k8shell

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBlueprintRoleCalls(t *testing.T) {
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/users/jane/blueprints":
			_, _ = w.Write([]byte(`[{"name":"go-dev","org":"","isGlobal":true,"orgRoles":[{"org":"acme","roles":["dev"]}]}]`))
		case "PUT /api/v1/organizations/acme/blueprints/go-dev/roles":
			b, _ := io.ReadAll(r.Body)
			bodies = append(bodies, string(b))
			_, _ = w.Write([]byte(`{"org":"acme","roles":["dev"]}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusTeapot)
		}
	}))
	defer srv.Close()
	c := New(srv.URL, "tok")
	ctx := context.Background()

	bps, err := c.GetUserBlueprints(ctx, "jane")
	if err != nil || len(bps) != 1 || bps[0].Name != "go-dev" || len(bps[0].OrgRoles) != 1 || bps[0].OrgRoles[0].Roles[0] != "dev" {
		t.Fatalf("user blueprints %+v %v", bps, err)
	}
	got, err := c.SetBlueprintOrgRoles(ctx, "acme", "go-dev", []string{"dev"})
	if err != nil || got.Org != "acme" || len(got.Roles) != 1 {
		t.Fatalf("set roles %+v %v", got, err)
	}
	if _, err := c.SetBlueprintOrgRoles(ctx, "acme", "go-dev", nil); err != nil {
		t.Fatal(err)
	}
	want := []string{`{"roles":["dev"]}`, `{"roles":[]}`}
	for i, w := range want {
		if i >= len(bodies) || bodies[i] != w {
			t.Errorf("request bodies %q, want %q", bodies, want)
			break
		}
	}
}
