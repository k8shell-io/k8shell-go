# k8shell-go

Go SDK for the [k8shell](https://github.com/k8shell-io/k8shell) API: workspaces,
commands and files in them, clusters, users, organizations and roles.

## Installation

```sh
go get github.com/k8shell-io/k8shell-go
```

It needs Go 1.24 or later and has no dependencies.

## Usage

```go
import "github.com/k8shell-io/k8shell-go"

c := k8shell.New("https://k8shell.example.com", token)

// Create a workspace from a blueprint
resp, err := c.CreateWorkspace(ctx, k8shell.WorkspaceCreateRequest{
    Username:  "alice",
    Blueprint: "go-dev",
})

// Stream creation progress (SSE)
stream, err := c.MonitorWorkspace(ctx, resp.MonitorURL)
defer stream.Close()

// Run a command in it, once it is running
out, err := c.Exec(ctx, resp.Workspace, k8shell.ExecRequest{Command: "go version"})
fmt.Println(*out.ExitCode, out.Stdout)

// Write and read files
err = c.WriteFile(ctx, resp.Workspace, "notes.txt", []byte("hello"))
data, err := c.ReadFile(ctx, resp.Workspace, "notes.txt")

// List workspaces
workspaces, err := c.ListWorkspaces(ctx, "", false)
```

An empty username stands for the token's own user in every method that takes
one, except `DeleteUser`.

## Client options

| Option | Description |
|---|---|
| `WithDebug()` | Log request/response headers to stderr |
| `WithDebugWriter(w)` | Log to a custom `io.Writer` (implies `WithDebug`) |
| `WithRootCAs(pool)` | Verify the server's certificate against your own certificate authorities |
| `WithInsecure()` | Skip TLS certificate verification |
| `WithCurl()` | Print a `curl` command, with the token, instead of sending the request |

## Browser login flow

Use `NewAnonymous` to acquire a PAT without a pre-existing token:

```go
anon := k8shell.NewAnonymous("https://k8shell.example.com")

providers, err := anon.ListProviders(ctx)
// redirect user to the provider login URL, then poll:
for {
    token, err := anon.PollToken(ctx, oauthState)
    if err != nil { /* handle */ }
    if token != nil {
        c := k8shell.New("https://k8shell.example.com", token.Token)
        break
    }
    time.Sleep(2 * time.Second)
}
```

## Error handling

Non-2xx responses return `*APIError` with the HTTP status code, the message
from the response body and, for some errors, a code such as `limit_reached`:

```go
var apiErr *k8shell.APIError
if errors.As(err, &apiErr) {
    fmt.Println(apiErr.StatusCode, apiErr.Message, apiErr.Code)
}
```

## Methods

The [package documentation](https://pkg.go.dev/github.com/k8shell-io/k8shell-go)
describes them all.

| For | Methods |
|---|---|
| Login | `ListProviders`, `PollToken` |
| Workspaces | `ListWorkspaces`, `CreateWorkspace`, `MonitorWorkspace`, `GetWorkspace`, `StartWorkspace`, `DeleteWorkspace` |
| Commands and files | `Exec`, `ExecStream`, `ReadFile`, `WriteFile` |
| Sessions | `ListSessions`, `QuerySessions` |
| Clusters | `ListClusterPlans`, `ListClusters`, `GetCluster`, `CreateCluster`, `DeleteCluster`, `GetClusterKubeconfig` |
| Users | `GetProfile`, `GetCapabilities`, `ListUsers`, `QueryUsers`, `CreateUser`, `DeleteUser`, `GetUserProfile`, `UpdateUserProfile`, `SetUserPassword`, `ClearUserPasswordLockout`, `GetUserBlueprints` |
| Users' roles and SSH keys | `AddUserRoles`, `RemoveUserRoles`, `AddUserKeys`, `ListUserAuthKeys`, `RemoveUserAuthKey` |
| Credentials | `ListUserCredentials`, `GetUserCredential`, `ResolveUserCredential`, `UpdateUserCredential`, `DeleteUserCredential`, `AddGitUserCredential`, `AddRegistryUserCredential`, `AddKubernetesUserCredential`, `AddHTTPUserCredential` |
| Access tokens | `ListUserTokens`, `GetUserToken`, `CreateUserToken`, `UpdateUserToken`, `DeleteUserToken` |
| Organizations | `ListOrganizations`, `GetOrganization`, `CreateOrganization`, `UpdateOrganization`, `DeleteOrganization`, `SetBlueprintOrgRoles` |
| Onboarding rules | `ListOnboardRules`, `CreateOnboardRule`, `UpdateOnboardRule`, `DeleteOnboardRule`, `ApproveOnboardRule`, `RejectOnboardRule` |
| Roles | `ListRoles`, `GetRole`, `CreateRole`, `UpdateRole`, `DeleteRole` |
| Everything else | `Request` calls any endpoint |

## Development

The types in `types.go` are generated from `spec/openapi.json`, the API's own
description, which an installation serves at `/api/v1/openapi`.

```sh
go generate ./...   # after a change of spec/openapi.json
go test ./...       # also checks every method against the description
```

`TestLive` needs an installation: set `K8SHELL_URL`, `K8SHELL_TOKEN` and
`K8SHELL_BLUEPRINT`.

## License

[Apache-2.0](LICENSE)
