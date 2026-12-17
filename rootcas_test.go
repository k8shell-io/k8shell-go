// Copyright 2026 The k8shell Authors.
// SPDX-License-Identifier: AGPL-3.0-only

package k8shell

import (
	"context"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWithRootCAs(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"username":"alice"}`))
	}))
	defer srv.Close()
	ctx := context.Background()

	// the test server's CA isn't a system CA
	if _, err := New(srv.URL, "tok").GetProfile(ctx); err == nil {
		t.Fatal("trusted a private CA without WithRootCAs")
	}
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	u, err := New(srv.URL, "tok", WithRootCAs(pool)).GetProfile(ctx)
	if err != nil || u.Username != "alice" {
		t.Fatalf("with the CA: %+v, %v", u, err)
	}
}
