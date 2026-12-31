// Copyright 2026 The k8shell Authors.
// SPDX-License-Identifier: Apache-2.0

package k8shell

import (
	"cmp"
	"context"
	"errors"
	"net/url"
	"strconv"
)

// GetProfile returns the profile of the authenticated user.
func (c *Client) GetProfile(ctx context.Context) (*UserProfile, error) {
	var u UserProfile
	if err := c.get(ctx, "/me/profile", nil, &u); err != nil {
		return nil, err
	}
	return &u, nil
}

// GetCapabilities returns the named user's policy capabilities: which actions
// they are allowed or denied, why, and any obligations attached. Pass an empty
// username for the authenticated user's own capabilities. resourceOwner, if
// non-empty, checks capabilities as they'd apply to resources owned by that
// user (e.g. an org-scoped policy obligation) rather than the caller's own.
// Allowed is nil for an action the server could not evaluate; Reason says what
// is missing.
func (c *Client) GetCapabilities(ctx context.Context, username, resourceOwner string) ([]Capability, error) {
	q := url.Values{}
	if resourceOwner != "" {
		q.Set("resource_owner", resourceOwner)
	}
	var caps []Capability
	if err := c.get(ctx, userPath(username)+"/capabilities", q, &caps); err != nil {
		return nil, err
	}
	return caps, nil
}

// ListUsers returns the profiles of all users visible to the authenticated
// token. It needs the permission user:list.
func (c *Client) ListUsers(ctx context.Context) ([]UserProfile, error) {
	return allPages(func(limit, offset int64) ([]UserProfile, error) {
		return c.QueryUsers(ctx, QueryPayload{Page: &QueryPage{Limit: limit, Offset: offset}})
	})
}

// QueryUsers returns the users that match a query, one page at a time: 50
// users without a page, and at most 100 with one. It needs the permission
// user:list.
func (c *Client) QueryUsers(ctx context.Context, query QueryPayload) ([]UserProfile, error) {
	var users []UserProfile
	if err := c.post(ctx, "/users/_query", query, &users); err != nil {
		return nil, err
	}
	return users, nil
}

// CreateUser creates a new local user record with no backing identity provider
// and returns it. It needs the permission user:create.
func (c *Client) CreateUser(ctx context.Context, req UserCreateRequest) (*User, error) {
	var u User
	if err := c.post(ctx, "/users", req, &u); err != nil {
		return nil, err
	}
	return &u, nil
}

// DeleteUser permanently deletes the named user. When preserveWorkspaces is
// true, the user's workspaces are kept instead of being deleted along with the
// account. It needs the permission user:delete.
func (c *Client) DeleteUser(ctx context.Context, username string, preserveWorkspaces bool) error {
	if username == "" {
		return errors.New("a username is required")
	}
	return c.delete(ctx, userPath(username), nil, UserDeleteRequest{PreserveWorkspaces: preserveWorkspaces})
}

// GetUserProfile returns the profile of the named user. It needs the
// permission user:read:profile.
func (c *Client) GetUserProfile(ctx context.Context, username string) (*UserProfile, error) {
	var u UserProfile
	if err := c.get(ctx, userPath(username)+"/profile", nil, &u); err != nil {
		return nil, err
	}
	return &u, nil
}

// UpdateUserProfile applies a partial update to the named user's profile and
// returns the updated record. Each field needs its own permission:
// user:write:profile, user:write:sudo, user:write:locked, user:write:org,
// user:write:posix or user:write:roles.
func (c *Client) UpdateUserProfile(ctx context.Context, username string, req UserUpdateRequest) (*User, error) {
	var u User
	if err := c.patch(ctx, userPath(username)+"/profile", req, &u); err != nil {
		return nil, err
	}
	return &u, nil
}

// ClearUserPasswordLockout clears the named user's transient brute-force
// lockout on password auth (UserProfile.PasswordLocked), leaving any admin-set
// account lock (UserProfile.AccountLocked) untouched. It needs the permission
// user:write:password.
func (c *Client) ClearUserPasswordLockout(ctx context.Context, username string) error {
	return c.delete(ctx, userPath(username)+"/password-lockout", nil, nil)
}

// SetUserPassword sets or replaces the named user's local password and returns
// the updated record. Pass an empty username to set the authenticated user's
// own password. currentPassword is required by the server when a non-sudo user
// is changing their own password, and ignored otherwise; pass "" when not
// needed. The server bcrypt-hashes the password before persisting it. It needs
// the permission user:write:password.
func (c *Client) SetUserPassword(ctx context.Context, username, password, currentPassword string) (*User, error) {
	req := UserPasswordRequest{Password: password, CurrentPassword: currentPassword}
	var u User
	if err := c.put(ctx, userPath(username)+"/password", req, &u); err != nil {
		return nil, err
	}
	return &u, nil
}

// GetUserBlueprints returns the blueprints the named user may create
// workspaces from: those whose roles include one of the user's roles.
// Templates are listed too (IsTemplate); no workspace can be created from them
// directly. It needs the permission user:read:blueprints.
func (c *Client) GetUserBlueprints(ctx context.Context, username string) ([]BlueprintSummary, error) {
	var blueprints []BlueprintSummary
	if err := c.get(ctx, userPath(username)+"/blueprints", nil, &blueprints); err != nil {
		return nil, err
	}
	return blueprints, nil
}

// AddUserRoles grants the given roles to the named user, in addition to any
// existing roles. It needs the permission user:write:roles, and to be allowed
// to list each of the roles.
func (c *Client) AddUserRoles(ctx context.Context, username string, roles []string) error {
	return c.post(ctx, userPath(username)+"/roles", UserRolesRequest{Roles: roles}, nil)
}

// RemoveUserRoles revokes the given roles from the named user, leaving other
// roles untouched. It needs the permission user:write:roles.
func (c *Client) RemoveUserRoles(ctx context.Context, username string, roles []string) error {
	return c.delete(ctx, userPath(username)+"/roles", nil, UserRolesRequest{Roles: roles})
}

// AddUserKeys adds the given SSH public keys to the named user, in addition to
// any existing keys. The server answers 409 when a key exists already. It
// needs the permission user:write:keys.
func (c *Client) AddUserKeys(ctx context.Context, username string, keys []string) error {
	return c.post(ctx, userPath(username)+"/keys", UserKeysRequest{Keys: keys}, nil)
}

// ListUserAuthKeys returns the SSH public keys registered for the named user,
// in digest (fingerprint) form. Each key's Index identifies its position for
// use with RemoveUserAuthKey. It needs the permission user:read:keys.
func (c *Client) ListUserAuthKeys(ctx context.Context, username string) ([]UserAuthKey, error) {
	q := url.Values{}
	q.Set("format", "digest")
	var keys []UserAuthKey
	if err := c.get(ctx, userPath(username)+"/keys", q, &keys); err != nil {
		return nil, err
	}
	return keys, nil
}

// RemoveUserAuthKey removes a single SSH public key from the named user,
// identified by its index in the list returned by ListUserAuthKeys. The
// authenticated token identifies who is performing the removal; username
// identifies whose key it is. It needs the permission user:write:keys.
func (c *Client) RemoveUserAuthKey(ctx context.Context, username string, index int) error {
	return c.delete(ctx, userPath(username)+"/keys/"+strconv.Itoa(index), nil, nil)
}

// ListUserCredentials returns the external service credentials stored for the
// named user. It returns the types that the permissions
// user:read:credentials:<type> allow.
func (c *Client) ListUserCredentials(ctx context.Context, username string) ([]UserCredential, error) {
	var creds []UserCredential
	if err := c.get(ctx, userPath(username)+"/credentials", nil, &creds); err != nil {
		return nil, err
	}
	return creds, nil
}

// GetUserCredential returns the named user's credential with the given ID. The
// error is an [APIError] with the status 404 when there is none. It needs the
// permission user:read:credentials:<type>.
func (c *Client) GetUserCredential(ctx context.Context, username string, id int64) (*UserCredential, error) {
	q := url.Values{}
	q.Set("id", strconv.FormatInt(id, 10))
	var creds []UserCredential
	if err := c.get(ctx, userPath(username)+"/credentials", q, &creds); err != nil {
		return nil, err
	}
	if len(creds) == 0 {
		return nil, &APIError{StatusCode: 404, Message: "credential not found"}
	}
	return &creds[0], nil
}

// ResolveUserCredential returns the named user's credential for the given
// service name and scope, as resolved by the server (e.g. narrowest matching
// scope wins). Unlike GetUserCredential, which looks a credential up by its
// stored ID, this mirrors the server's /credentials/{service_name}?scope=
// resolution endpoint used by credential helpers (git, docker, kubernetes). It
// needs the permission user:read:credentials:<type>.
func (c *Client) ResolveUserCredential(ctx context.Context, username, serviceName, scope string) (*UserCredential, error) {
	q := url.Values{}
	q.Set("scope", scope)
	var cred UserCredential
	if err := c.get(ctx, userPath(username)+"/credentials/"+url.PathEscape(serviceName), q, &cred); err != nil {
		return nil, err
	}
	return &cred, nil
}

// UpdateUserCredential partially updates the named user's credential with the
// given type and ID and returns the updated record. Only non-nil fields in req
// are applied. It needs the permission user:write:credentials:<type>.
func (c *Client) UpdateUserCredential(ctx context.Context, username string, credentialType CredentialType, id int64, req UserCredentialUpdateRequest) (*UserCredential, error) {
	var out UserCredential
	if err := c.patch(ctx, credentialPath(username, credentialType, id), req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteUserCredential deletes the named user's credential with the given type
// and ID. It needs the permission user:write:credentials:<type>.
func (c *Client) DeleteUserCredential(ctx context.Context, username string, credentialType CredentialType, id int64) error {
	return c.delete(ctx, credentialPath(username, credentialType, id), nil, nil)
}

// CredentialType is the kind of a credential, which is part of its address.
type CredentialType string

const (
	CredentialTypeGit        CredentialType = "git"
	CredentialTypeRegistry   CredentialType = "registry"
	CredentialTypeKubernetes CredentialType = "kubernetes"
	CredentialTypeHTTP       CredentialType = "http"
)

func credentialPath(username string, credentialType CredentialType, id int64) string {
	return userPath(username) + "/credentials/" + url.PathEscape(string(credentialType)) + "/" + strconv.FormatInt(id, 10)
}

// AddHTTPUserCredential stores a credential for an HTTPS API for the named
// user and returns the stored record. It needs the permission
// user:write:credentials:http.
func (c *Client) AddHTTPUserCredential(ctx context.Context, username string, req UserHTTPCredentialRequest) (*UserCredential, error) {
	var out UserCredential
	if err := c.post(ctx, userPath(username)+"/credentials/http", req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// AddKubernetesUserCredential provisions a Kubernetes service-account
// credential for the named user and returns the stored record. It needs the
// permission user:write:credentials:kubernetes.
func (c *Client) AddKubernetesUserCredential(ctx context.Context, username string, req UserKubernetesCredentialRequest) (*UserCredential, error) {
	var out UserCredential
	if err := c.post(ctx, userPath(username)+"/credentials/kubernetes", req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// AddGitUserCredential stores a Git credential for the named user and returns
// the stored record. It needs the permission user:write:credentials:git.
func (c *Client) AddGitUserCredential(ctx context.Context, username string, req UserGitCredentialRequest) (*UserCredential, error) {
	var out UserCredential
	if err := c.post(ctx, userPath(username)+"/credentials/git", req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// AddRegistryUserCredential stores a container registry credential for the
// named user and returns the stored record. It needs the permission
// user:write:credentials:registry.
func (c *Client) AddRegistryUserCredential(ctx context.Context, username string, req UserRegistryCredentialRequest) (*UserCredential, error) {
	var out UserCredential
	if err := c.post(ctx, userPath(username)+"/credentials/registry", req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListUserTokens returns the personal access tokens issued for the named user.
// The raw token values are never returned, only metadata (name, scopes,
// preview, etc). It needs the permission token:read.
func (c *Client) ListUserTokens(ctx context.Context, username string) ([]AccessToken, error) {
	var tokens []AccessToken
	if err := c.get(ctx, userPath(username)+"/tokens", nil, &tokens); err != nil {
		return nil, err
	}
	return tokens, nil
}

// GetUserToken returns the named user's personal access token with the given
// ID. The server has no single-token lookup endpoint, so this filters the
// result of ListUserTokens client-side. It needs the permission token:read.
func (c *Client) GetUserToken(ctx context.Context, username string, id int64) (*AccessToken, error) {
	tokens, err := c.ListUserTokens(ctx, username)
	if err != nil {
		return nil, err
	}
	for _, t := range tokens {
		if t.ID == id {
			return &t, nil
		}
	}
	return nil, &APIError{StatusCode: 404, Message: "token not found"}
}

// CreateUserToken issues a new personal access token for the named user and
// returns its ID and raw secret value. The secret is returned exactly once —
// it cannot be retrieved again after this call. It needs the permission
// token:create, which by default covers only tokens for oneself.
func (c *Client) CreateUserToken(ctx context.Context, username string, req AccessTokenCreateRequest) (*AccessTokenCreated, error) {
	var out AccessTokenCreated
	if err := c.post(ctx, userPath(username)+"/tokens", req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateUserToken partially updates the named user's personal access token
// with the given ID — its active state and/or scopes — and returns the updated
// record. Name and expiry are immutable after creation. It needs the
// permission token:write.
func (c *Client) UpdateUserToken(ctx context.Context, username string, id int64, req AccessTokenUpdateRequest) (*AccessToken, error) {
	var out AccessToken
	if err := c.patch(ctx, userPath(username)+"/tokens/"+strconv.FormatInt(id, 10), req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteUserToken revokes the named user's personal access token with the
// given ID. It needs the permission token:delete.
func (c *Client) DeleteUserToken(ctx context.Context, username string, id int64) error {
	return c.delete(ctx, userPath(username)+"/tokens/"+strconv.FormatInt(id, 10), nil, nil)
}

// SessionFilter narrows the results of ListSessions. Empty fields impose no
// restriction.
type SessionFilter struct {
	Username  string
	Workspace string
	// Limit is the number of sessions, 50 when it is 0.
	Limit int
}

// ListSessions returns the most recent sessions visible to the authenticated
// token, the oldest of them first. It needs the permission session:list.
func (c *Client) ListSessions(ctx context.Context, filter SessionFilter) ([]SSHSession, error) {
	limit := strconv.Itoa(cmp.Or(filter.Limit, 50))
	q := url.Values{"last_n": {limit}, "limit": {limit}}
	if filter.Username != "" {
		q.Set("username", filter.Username)
	}
	if filter.Workspace != "" {
		q.Set("workspace", filter.Workspace)
	}
	var sessions []SSHSession
	if err := c.get(ctx, "/sessions", q, &sessions); err != nil {
		return nil, err
	}
	return sessions, nil
}

// QuerySessions returns the sessions that match a query, one page at a time:
// 50 sessions without a page, and at most 100 with one. It needs the
// permission session:list.
func (c *Client) QuerySessions(ctx context.Context, query QueryPayload) ([]SSHSession, error) {
	var sessions []SSHSession
	if err := c.post(ctx, "/sessions/_query", query, &sessions); err != nil {
		return nil, err
	}
	return sessions, nil
}
