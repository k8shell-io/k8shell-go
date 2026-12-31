// Copyright 2026 The k8shell Authors.
// SPDX-License-Identifier: Apache-2.0

package k8shell

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// serve starts a server and returns a client of it.
func serve(t *testing.T, h http.HandlerFunc, opts ...Option) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return New(srv.URL, "tok", opts...)
}

func TestAPIError(t *testing.T) {
	for body, want := range map[string]APIError{
		`{"msg":"too many","code":"limit_reached"}`: {409, "too many", "limit_reached"},
		"bad gateway\n": {409, "bad gateway", ""},
		"":              {409, "", ""},
	} {
		c := serve(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusConflict)
			_, _ = io.WriteString(w, body)
		})
		_, err := c.GetProfile(context.Background())
		var got *APIError
		if !errors.As(err, &got) || *got != want {
			t.Errorf("%q gives %#v, want %#v", body, err, want)
		}
		if err.Error() == "" {
			t.Errorf("%q gives an error without a text", body)
		}
	}
}

// TestPages checks that the lists have what is on every page.
func TestPages(t *testing.T) {
	for _, total := range []int{0, 99, 100, 250} {
		c := serve(t, func(w http.ResponseWriter, r *http.Request) {
			var q QueryPayload
			_ = json.NewDecoder(r.Body).Decode(&q)
			items := []map[string]any{}
			for i := int(q.Page.Offset); i < total && len(items) < int(min(q.Page.Limit, 100)); i++ {
				items = append(items, map[string]any{"uid": i, "id": i})
			}
			_ = json.NewEncoder(w).Encode(items)
		})
		users, err := c.ListUsers(context.Background())
		if err != nil || len(users) != total {
			t.Errorf("%d users of %d, %v", len(users), total, err)
		}
		rules, err := c.ListOnboardRules(context.Background(), "acme", OnboardRuleFilter{})
		if err != nil || len(rules) != total {
			t.Errorf("%d rules of %d, %v", len(rules), total, err)
		}
		for i, u := range users {
			if u.UID != int64(i) {
				t.Fatalf("user %d is %d", i, u.UID)
			}
		}
	}
}

func TestRequests(t *testing.T) {
	var got string
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = fmt.Sprintf("%s %s %s %s", r.Method, r.URL.RequestURI(), r.Header.Get("Content-Type"), b)
		if r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("%s without the token", got)
		}
		_, _ = io.WriteString(w, "null")
	})
	ctx := context.Background()
	const api = "/api/v1"
	yes := true
	for want, send := range map[string]func() error{
		"DELETE " + api + "/me/credentials/http/7  ": func() error {
			return c.DeleteUserCredential(ctx, "", CredentialTypeHTTP, 7)
		},
		"GET " + api + "/users/a%2Fb/profile  ": func() error {
			_, err := c.GetUserProfile(ctx, "a/b")
			return err
		},
		"GET " + api + "/sessions?last_n=50&limit=50  ": func() error {
			_, err := c.ListSessions(ctx, SessionFilter{})
			return err
		},
		"GET " + api + "/sessions?last_n=5&limit=5&username=ann&workspace=w  ": func() error {
			_, err := c.ListSessions(ctx, SessionFilter{Username: "ann", Workspace: "w", Limit: 5})
			return err
		},
		// only what is set, and what is set to nothing
		"PATCH " + api + `/users/ann/tokens/3 application/json {"active":true,"scopes":[]}`: func() error {
			_, err := c.UpdateUserToken(ctx, "ann", 3, AccessTokenUpdateRequest{Active: &yes, Scopes: []string{}})
			return err
		},
		"PUT " + api + "/workspaces/w/files?path=a+b%26c application/octet-stream \x00\xff": func() error {
			return c.WriteFile(ctx, "w", "a b&c", []byte("\x00\xff"))
		},
		"PUT " + api + "/workspaces/w/files?path=empty application/octet-stream ": func() error {
			return c.WriteFile(ctx, "w", "empty", nil)
		},
		"POST " + api + `/x?y=1 application/json {"a":1}`: func() error {
			return c.Request(ctx, http.MethodPost, "/x?y=1", map[string]int{"a": 1}, nil)
		},
	} {
		got = ""
		if err := send(); err != nil {
			t.Errorf("%s: %v", want, err)
		}
		if got != want {
			t.Errorf("sent %q, want %q", got, want)
		}
	}
	got = ""
	if err := c.DeleteUser(ctx, "", false); err == nil || got != "" {
		t.Errorf("DeleteUser without a username: %v, sent %q", err, got)
	}
}

func TestReadFile(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("\x00\xff{")) })
	if b, err := c.ReadFile(context.Background(), "w", "f"); err != nil || string(b) != "\x00\xff{" {
		t.Errorf("read %q, %v", b, err)
	}
}

// TestMonitorWorkspace checks that the token only goes to the client's server.
func TestMonitorWorkspace(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, r.URL.Path) })
	for _, u := range []string{"/api/v1/jobs/1", c.server + "/api/v1/jobs/1"} {
		body, err := c.MonitorWorkspace(context.Background(), u)
		if err != nil {
			t.Fatal(err)
		}
		if b, _ := io.ReadAll(body); string(b) != "/api/v1/jobs/1" {
			t.Errorf("%s reads %s", u, b)
		}
		_ = body.Close()
	}
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("the other server was asked") }))
	defer other.Close()
	for _, u := range []string{other.URL + "/api/v1/jobs/1", strings.TrimPrefix(other.URL, "http:"), strings.Replace(c.server, "http", "https", 1)} {
		if _, err := c.MonitorWorkspace(context.Background(), u); err == nil {
			t.Errorf("%s is accepted", u)
		}
	}
}

func TestApprove(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		_, _ = io.WriteString(w, `{"approved":true,"onboarded":false,"message":"later"}`)
	})
	got, err := c.ApproveOnboardRule(context.Background(), "acme", 1)
	if err != nil || !got.Approved || got.Onboarded || got.User != nil || got.Message != "later" {
		t.Errorf("%+v, %v", got, err)
	}
}

func TestPollToken(t *testing.T) {
	status := http.StatusAccepted
	c := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, `{"username":"ann","token":"t"}`)
	})
	if tok, err := c.PollToken(context.Background(), "s"); tok != nil || err != nil {
		t.Errorf("a pending login gives %v, %v", tok, err)
	}
	status = http.StatusOK
	if tok, err := c.PollToken(context.Background(), "s"); err != nil || *tok != (UserToken{"ann", "t"}) {
		t.Errorf("a finished login gives %v, %v", tok, err)
	}
}

func TestDryRunAndDebug(t *testing.T) {
	c := serve(t, func(http.ResponseWriter, *http.Request) { t.Error("sent") }, WithCurl())
	if _, err := c.GetProfile(context.Background()); !errors.Is(err, ErrDryRun) {
		t.Errorf("a dry run gives %v", err)
	}
	var log strings.Builder
	c = serve(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "{}") }, WithDebugWriter(&log))
	c.token = "k8sh_secretsecret"
	if _, err := c.GetProfile(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log.String(), "/me/profile") || strings.Contains(log.String(), "secretsecret") {
		t.Errorf("the log is %s", log.String())
	}
}
