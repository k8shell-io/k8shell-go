// Copyright 2026 The k8shell Authors.
// SPDX-License-Identifier: Apache-2.0

// Package k8shell provides a Go client for the k8shell API.
//
// Create an authenticated client with a server URL and personal access token:
//
//	c := k8shell.New("https://k8shell.example.com", token)
//	ws, err := c.ListWorkspaces(ctx, "", false)
//
// Every method sends one request, except for a few that read page after page. An
// empty username stands for the token's own user, except in
// [Client.DeleteUser]. The comments name the permission a call needs: the
// policies of the installation must allow it to the user, and the scopes of the
// token must include it. A response that isn't a success is returned as an
// [APIError]. [Client.Request] calls the endpoints without a method.
//
// Commands and files are requests to an agent in the workspace, which can take
// a moment to answer after a start: a request that didn't reach it is repeated
// for up to 15 seconds.
//
// # Browser login
//
// A program without a token can sign its user in through the browser:
//
//  1. Create a client with [NewAnonymous] and let the user pick one of
//     [Client.ListProviders].
//  2. Generate a random state and open this URL in the browser:
//     <server>/api/v1/auth/login?provider=<name>&redirect_uri=<uri>&createPAT=true&state=<state>.
//     The console's page <console>/auth/callback?provider=<name> can be the
//     redirect_uri; the provider must accept it.
//  3. Call [Client.PollToken] with the state every few seconds until it returns
//     a token, and use that with [New].
package k8shell
