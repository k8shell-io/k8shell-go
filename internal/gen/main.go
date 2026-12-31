// Copyright 2026 The k8shell Authors.
// SPDX-License-Identifier: Apache-2.0

// Command gen writes types.go from the API's OpenAPI description in
// spec/openapi.json. Run it with go generate; with -check it only says whether
// types.go is up to date.
package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"go/format"
	"log"
	"maps"
	"os"
	"slices"
	"strings"
	"unicode"
)

// enums names the string types with known values, by the fields that use them.
// A field with values that is missing here stops the generator.
var enums = map[string]string{
	"AppStatus.status":                       "AppRuntimeStatus",
	"DetectionOverride.detect":               "DetectionCategory",
	"DetectionOverrideRequest.detect":        "DetectionCategory",
	"ExecRequest.encoding":                   "ExecEncoding",
	"OnboardRule.action":                     "OnboardAction",
	"OnboardRule.status":                     "OnboardStatus",
	"RecordingOverrideRequest.record":        "RecordingType",
	"UserCredential.authType":                "HTTPAuthType",
	"UserHTTPCredentialRequest.authType":     "HTTPAuthType",
	"WorkspaceDetails.internet":              "InternetAccess",
	"WorkspaceDetails.status":                "WorkspaceStatus",
	"WorkspaceDetails.workspaceType":         "WorkspaceType",
	"WorkspaceDetection.detect":              "DetectionCategory",
	"WorkspaceDetection.source":              "SettingSource",
	"WorkspaceListItem.internet":             "InternetAccess",
	"WorkspaceListItem.status":               "WorkspaceStatus",
	"WorkspaceListItem.workspaceType":        "WorkspaceType",
	"WorkspaceNetworkUpdateRequest.internet": "InternetAccess",
	"WorkspaceRecording.source":              "SettingSource",
	"WorkspaceStreamEvent.status":            "WorkspaceStatus",
	"WorkspaceStreamEvent.type":              "WorkspaceStreamEventType",
}

// constants names the values whose name doesn't follow from the value.
var constants = map[string]string{"AppRuntimeStatus.-": "Unknown"}

// pointers are the optional fields where the API tells none from the zero
// value: "unknown" in an answer, "leave it as it is" in an update.
var pointers = map[string]bool{
	"AccessTokenCreateRequest.active":                 true,
	"AccessTokenUpdateRequest.active":                 true,
	"AnnouncementCreateRequest.active":                true,
	"AnnouncementCreateRequest.emailEnabled":          true,
	"AnnouncementUpdateRequest.active":                true,
	"AnnouncementUpdateRequest.emailEnabled":          true,
	"AnnouncementUpdateRequest.name":                  true,
	"ClusterUsagePoint.cpuUsed":                       true,
	"ClusterUsagePoint.diskUsedBytes":                 true,
	"ClusterUsagePoint.memoryUsedBytes":               true,
	"ClusterUsagePoint.networkReceiveBytesPerSecond":  true,
	"ClusterUsagePoint.networkTransmitBytesPerSecond": true,
	"EnvVarUpdateRequest.isSecret":                    true,
	"EnvVarUpdateRequest.value":                       true,
	"GPUDevice.memoryUsedBytes":                       true,
	"GPUDevice.utilizationPercent":                    true,
	"GPUUsage.computeLimitPercent":                    true,
	"GPUUsage.memoryUtilizationPercent":               true,
	"GPUUsage.powerDrawW":                             true,
	"GPUUsage.powerLimitW":                            true,
	"GPUUsage.temperatureC":                           true,
	"GPUUsage.utilizationPercent":                     true,
	"LicenseUsage.organizations":                      true,
	"MachineNode.containers":                          true,
	"MachineNode.pods":                                true,
	"MachineUpdateRequest.address":                    true,
	"MachineUpdateRequest.description":                true,
	"MachineUsagePoint.cpuUsed":                       true,
	"MachineUsagePoint.diskUsedBytes":                 true,
	"MachineUsagePoint.memoryUsedBytes":               true,
	"MachineUsagePoint.networkReceiveBytesPerSecond":  true,
	"MachineUsagePoint.networkTransmitBytesPerSecond": true,
	"OrganizationQuota.gpus":                          true,
	"OrganizationQuota.workspaces":                    true,
	"OrganizationUpdateRequest.description":           true,
	"RecordingCommand.exitCode":                       true,
	"RoleUpdateRequest.description":                   true,
	"UserCredentialUpdateRequest.active":              true,
	"UserCredentialUpdateRequest.scope":               true,
	"UserCredentialUpdateRequest.secret":              true,
	"UserCredentialUpdateRequest.subject":             true,
	"UserUpdateRequest.email":                         true,
	"UserUpdateRequest.fullname":                      true,
	"UserUpdateRequest.gid":                           true,
	"UserUpdateRequest.locked":                        true,
	"UserUpdateRequest.org":                           true,
	"UserUpdateRequest.shell":                         true,
	"UserUpdateRequest.sudo":                          true,
	"UserUpdateRequest.uid":                           true,
	"VscodeTerminalInfo.exitCode":                     true,
	"WorkspaceDetails.blueprintOutdated":              true,
	"WorkspaceDetails.replicaCount":                   true,
	"WorkspaceDetails.replicaIndex":                   true,
	"WorkspaceListItem.blueprintOutdated":             true,
	"WorkspaceListItem.replicaCount":                  true,
	"WorkspaceListItem.replicaIndex":                  true,
	"WorkspaceNetworkUpdateRequest.webProxyAlias":     true,
	"WorkspaceResourcesUpdateRequest.cpu":             true,
	"WorkspaceResourcesUpdateRequest.memory":          true,
	"WorkspaceScheduleUpdateRequest.stopGrace":        true,
	"WorkspaceScheduleUpdateRequest.terminateGrace":   true,
	"WorkspaceScheduleUpdateRequest.to":               true,
}

var initialisms = map[string]string{
	"api": "API", "cidr": "CIDR", "cidrs": "CIDRs", "cpu": "CPU", "cpus": "CPUs", "fs": "FS",
	"gid": "GID", "gpu": "GPU", "gpus": "GPUs", "html": "HTML", "http": "HTTP", "id": "ID",
	"idp": "IDP", "ids": "IDs", "io": "IO", "ip": "IP", "ips": "IPs", "json": "JSON", "os": "OS", "pid": "PID",
	"pids": "PIDs", "sftp": "SFTP", "ssh": "SSH", "tcpip": "TCPIP", "tls": "TLS", "uid": "UID",
	"url": "URL", "uuid": "UUID", "vm": "VM", "vscode": "VSCode", "yaml": "YAML",
}

type schema struct {
	Ref                  string            `json:"$ref"`
	AnyOf                []*schema         `json:"anyOf"`
	Type                 kinds             `json:"type"`
	Format               string            `json:"format"`
	ContentEncoding      string            `json:"contentEncoding"`
	Enum                 []string          `json:"enum"`
	Items                *schema           `json:"items"`
	Properties           map[string]schema `json:"properties"`
	Required             []string          `json:"required"`
	AdditionalProperties *schema           `json:"additionalProperties"`
	Description          string            `json:"description"`
}

// UnmarshalJSON also takes true, which stands for any value.
func (s *schema) UnmarshalJSON(b []byte) error {
	if string(b) == "true" || string(b) == "false" {
		return nil
	}
	type raw schema
	return json.Unmarshal(b, (*raw)(s))
}

// kinds is one type or a list of them.
type kinds []string

func (k *kinds) UnmarshalJSON(b []byte) error {
	if b[0] == '"' {
		b = slices.Concat([]byte("["), b, []byte("]"))
	}
	return json.Unmarshal(b, (*[]string)(k))
}

func main() {
	log.SetFlags(0)
	b, err := os.ReadFile("spec/openapi.json")
	if err != nil {
		log.Fatal(err)
	}
	out, err := generate(b)
	if err != nil {
		log.Fatal(err)
	}
	if len(os.Args) > 1 && os.Args[1] == "-check" {
		if old, err := os.ReadFile("types.go"); err != nil || !bytes.Equal(old, out) {
			log.Fatal("types.go is out of date: run go generate")
		}
		return
	}
	if err := os.WriteFile("types.go", out, 0o644); err != nil { //nolint:gosec // source code
		log.Fatal(err)
	}
}

func generate(b []byte) ([]byte, error) {
	var spec struct {
		Components struct {
			Schemas map[string]*schema `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(b, &spec); err != nil {
		return nil, err
	}
	g := generator{values: map[string][]string{}}
	g.printf("// Copyright 2026 The k8shell Authors.\n// SPDX-License-Identifier: Apache-2.0\n\n")
	g.printf("// Code generated by internal/gen from spec/openapi.json; DO NOT EDIT.\n\n")
	g.printf("package k8shell\n\nimport \"time\"\n\n")
	for _, name := range slices.Sorted(maps.Keys(spec.Components.Schemas)) {
		if err := g.object(name, spec.Components.Schemas[name]); err != nil {
			return nil, err
		}
	}
	for _, name := range slices.Sorted(maps.Keys(g.values)) {
		g.enum(name, g.values[name])
	}
	return format.Source(g.Bytes())
}

type generator struct {
	bytes.Buffer
	values map[string][]string // of the enums
}

func (g *generator) printf(format string, args ...any) { _, _ = fmt.Fprintf(g, format, args...) }

func (g *generator) object(name string, s *schema) error {
	g.printf("// %s is an object of the API.%s\n", name, sentence(s.Description))
	if len(s.Properties) == 0 {
		t, err := g.typeOf(name, s)
		if err != nil {
			return err
		}
		g.printf("type %s %s\n\n", name, t)
		return nil
	}
	g.printf("type %s struct {\n", name)
	for _, prop := range slices.Sorted(maps.Keys(s.Properties)) {
		p := s.Properties[prop]
		path := name + "." + prop
		t, err := g.typeOf(path, &p)
		if err != nil {
			return err
		}
		tag := prop
		if !slices.Contains(s.Required, prop) {
			tag += ",omitzero"
			if object := strings.HasPrefix(p.Ref, "#"); object || pointers[path] {
				t = "*" + t
			}
		}
		if p.Description != "" {
			g.printf("\t// %s\n", strings.Join(strings.Fields(p.Description), " "))
		}
		g.printf("\t%s %s `json:%q`\n", goName(prop), t, tag)
	}
	g.printf("}\n\n")
	return nil
}

func (g *generator) typeOf(path string, s *schema) (string, error) {
	if s == nil {
		return "any", nil
	}
	if s.Ref != "" {
		return s.Ref[strings.LastIndex(s.Ref, "/")+1:], nil
	}
	list, nullable := []*schema{}, false
	for _, a := range s.AnyOf {
		if slices.Equal(a.Type, []string{"null"}) {
			nullable = true
		} else {
			list = append(list, a)
		}
	}
	if len(list) > 1 {
		return "", fmt.Errorf("%s: more than one type", path)
	}
	if len(list) == 1 {
		t, err := g.typeOf(path, list[0])
		return pointer(t, nullable), err
	}
	var kind string
	for _, k := range s.Type {
		switch {
		case k == "null":
			nullable = true
		case kind != "":
			return "", fmt.Errorf("%s: more than one type", path)
		default:
			kind = k
		}
	}
	switch kind {
	case "":
		return "any", nil
	case "boolean":
		return pointer("bool", nullable), nil
	case "integer":
		return pointer("int64", nullable), nil
	case "number":
		return pointer("float64", nullable), nil
	case "string":
		t := "string"
		switch {
		case len(s.Enum) > 0:
			t = enums[path]
			if t == "" {
				return "", fmt.Errorf("%s has values, but no name in enums", path)
			}
			for _, v := range s.Enum {
				if !slices.Contains(g.values[t], v) {
					g.values[t] = append(g.values[t], v)
				}
			}
		case s.Format == "date-time":
			t = "time.Time"
		case s.ContentEncoding == "base64":
			return "[]byte", nil
		}
		return pointer(t, nullable), nil
	case "array":
		t, err := g.typeOf(path, s.Items)
		return "[]" + t, err
	case "object":
		if len(s.Properties) > 0 {
			return "", fmt.Errorf("%s: an object without a name", path)
		}
		t, err := g.typeOf(path, s.AdditionalProperties)
		return "map[string]" + t, err
	}
	return "", fmt.Errorf("%s: unknown type %s", path, kind)
}

func (g *generator) enum(name string, values []string) {
	g.printf("// %s is a string with these values.\ntype %s string\n\nconst (\n", name, name)
	for _, v := range values {
		id := constants[name+"."+v]
		if id == "" && strings.ToUpper(v) == v {
			id = goName(strings.ToLower(v))
		}
		g.printf("\t%s%s %s = %q\n", name, cmp.Or(id, goName(v)), name, v)
	}
	g.printf(")\n\n")
}

func pointer(t string, nullable bool) string {
	if nullable && t != "any" {
		return "*" + t
	}
	return t
}

func sentence(s string) string {
	if s == "" {
		return ""
	}
	return " " + strings.Join(strings.Fields(s), " ")
}

// goName makes an exported Go name of a JSON name: jobId, expires_at and
// not-defined become JobID, ExpiresAt and NotDefined.
func goName(name string) string {
	var words []string
	start := 0
	runes := []rune(name)
	for i := 1; i <= len(runes); i++ {
		end := i == len(runes)
		if !end && !separator(runes[i]) && (!unicode.IsUpper(runes[i]) || unicode.IsUpper(runes[i-1])) {
			continue
		}
		if word := strings.TrimFunc(string(runes[start:i]), separator); word != "" {
			words = append(words, word)
		}
		start = i
	}
	var b strings.Builder
	for _, w := range words {
		if known := initialisms[strings.ToLower(w)]; known != "" {
			b.WriteString(known)
			continue
		}
		r := []rune(w)
		b.WriteString(string(unicode.ToUpper(r[0])) + string(r[1:]))
	}
	return b.String()
}

func separator(r rune) bool { return r == '_' || r == '-' || r == ' ' }
