// Copyright 2026 The k8shell Authors.
// SPDX-License-Identifier: Apache-2.0

package k8shell

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

type object = map[string]any

// apiSpec is the API's OpenAPI description.
type apiSpec struct {
	t   *testing.T
	doc object
}

func loadSpec(t *testing.T) apiSpec {
	t.Helper()
	b, err := os.ReadFile("spec/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	s := apiSpec{t: t}
	if err := json.Unmarshal(b, &s.doc); err != nil {
		t.Fatal(err)
	}
	return s
}

// resolve follows references.
func (s apiSpec) resolve(v any) object {
	o, _ := v.(object)
	for o["$ref"] != nil {
		var next any = s.doc
		for _, part := range strings.Split(strings.TrimPrefix(o["$ref"].(string), "#/"), "/") {
			next = next.(object)[part]
		}
		o = next.(object)
	}
	return o
}

// operation finds the operation of a request, a fixed path before one with
// parameters, and the parameters it takes in the query.
func (s apiSpec) operation(method, path string) (op object, query []string) {
	want := strings.Split(path, "/")
	fewest := 100
	for template, item := range s.doc["paths"].(object) {
		parts := strings.Split(template, "/")
		if len(parts) != len(want) {
			continue
		}
		params := 0
		for i, p := range parts {
			if strings.HasPrefix(p, "{") {
				params++
			} else if p != want[i] {
				params = 100
			}
		}
		found, ok := item.(object)[strings.ToLower(method)].(object)
		if !ok || params >= fewest {
			continue
		}
		op, query, fewest = found, nil, params
		for _, list := range []any{item.(object)["parameters"], found["parameters"]} {
			l, _ := list.([]any)
			for _, p := range l {
				if p := s.resolve(p); p["in"] == "query" {
					query = append(query, p["name"].(string))
				}
			}
		}
	}
	return op, query
}

// sample is a value of a schema with every property set.
func (s apiSpec) sample(v any) any {
	o := s.resolve(v)
	for _, key := range []string{"anyOf", "oneOf"} {
		if list, ok := o[key].([]any); ok {
			return s.sample(list[0])
		}
	}
	if enum, ok := o["enum"].([]any); ok {
		return enum[0]
	}
	kind := o["type"]
	if list, ok := kind.([]any); ok {
		kind = list[0]
	}
	switch kind {
	case "string":
		if o["format"] == "date-time" {
			return "2026-01-02T03:04:05Z"
		}
		return "x1"
	case "integer", "number":
		return 1.0
	case "boolean":
		return true
	case "array":
		return []any{s.sample(o["items"])}
	case "object":
		out := object{}
		props, _ := o["properties"].(object)
		for name, p := range props {
			out[name] = s.sample(p)
		}
		if len(props) == 0 {
			out["x1"] = s.sample(o["additionalProperties"])
		}
		return out
	}
	return "any"
}

// fill returns a value with every field set, so that a request has all of them.
func fill(t reflect.Type) reflect.Value {
	v := reflect.New(t).Elem()
	switch {
	case t == reflect.TypeFor[context.Context]():
		return reflect.ValueOf(context.Background())
	case t == reflect.TypeFor[io.Writer]():
		return reflect.ValueOf(io.Discard)
	case t == reflect.TypeFor[time.Time]():
		return reflect.ValueOf(time.Unix(1, 0))
	case t == reflect.TypeFor[ExecEncoding]():
		return reflect.ValueOf(ExecEncodingText)
	}
	switch t.Kind() {
	case reflect.String:
		v.SetString("x1")
	case reflect.Int, reflect.Int64:
		v.SetInt(1)
	case reflect.Float64:
		v.SetFloat(1)
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Interface:
		v.Set(reflect.ValueOf("any"))
	case reflect.Pointer:
		v.Set(reflect.New(t.Elem()))
		v.Elem().Set(fill(t.Elem()))
	case reflect.Slice:
		v.Set(reflect.Append(v, fill(t.Elem())))
	case reflect.Map:
		v.Set(reflect.MakeMap(t))
		v.SetMapIndex(fill(t.Key()), fill(t.Elem()))
	case reflect.Struct:
		for i := range t.NumField() {
			v.Field(i).Set(fill(t.Field(i).Type))
		}
	}
	return v
}

// TestContract calls every method of the client and checks its requests and
// what it makes of the answers against the API's description.
func TestContract(t *testing.T) {
	spec := loadSpec(t)
	var name string // of the method under test
	var answer any
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		op, query := spec.operation(r.Method, r.URL.Path)
		if op == nil {
			t.Errorf("%s: the API has no %s %s", name, r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		for q := range r.URL.Query() {
			if !slices.Contains(query, q) {
				t.Errorf("%s: %s %s doesn't take %s in the query, only %v", name, r.Method, r.URL.Path, q, query)
			}
		}
		b, _ := io.ReadAll(r.Body)
		body := spec.resolve(op["requestBody"])
		if (len(b) > 0) != (body != nil) {
			t.Errorf("%s: the request's body is %q, the API's is %v", name, b, body)
		}
		if content, ok := spec.resolve(body["content"])["application/json"].(object); ok {
			spec.checkBody(name, b, content["schema"])
		}
		if r.Header.Get("Accept") == "text/event-stream" {
			_, _ = w.Write([]byte("event: exit\ndata: {\"exitCode\":0}\n\n"))
			return
		}
		responses := op["responses"].(object)
		for _, code := range []int{200, 201, 202, 204} {
			resp := spec.resolve(responses[strconv.Itoa(code)])
			if resp == nil {
				continue
			}
			w.WriteHeader(code)
			if content, ok := spec.resolve(resp["content"])["application/json"].(object); ok {
				answer = spec.sample(content["schema"])
				_ = json.NewEncoder(w).Encode(answer)
			}
			return
		}
		t.Errorf("%s: no successful answer in the description", name)
	}))
	defer srv.Close()

	c := reflect.ValueOf(New(srv.URL, "tok"))
	for i := range c.NumMethod() {
		name, answer, called = c.Type().Method(i).Name, nil, false
		m := c.Method(i)
		args := make([]reflect.Value, m.Type().NumIn())
		for j := range args {
			args[j] = fill(m.Type().In(j))
		}
		switch name {
		case "Request": // takes any endpoint
			continue
		case "MonitorWorkspace":
			args[1] = reflect.ValueOf("/api/v1/jobs/x1")
		}
		out := m.Call(args)
		if err, _ := out[len(out)-1].Interface().(error); err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if !called {
			t.Errorf("%s sent nothing", name)
		}
		if len(out) == 2 && name != "ListProviders" && answer != nil {
			checkResult(t, name, out[0].Interface(), answer)
		}
	}
}

// checkBody checks that the API knows every field of a request.
func (s apiSpec) checkBody(name string, b []byte, schema any) {
	s.t.Helper()
	var sent object
	if err := json.Unmarshal(b, &sent); err != nil {
		s.t.Errorf("%s: the request is not an object: %s", name, b)
		return
	}
	known, _ := s.resolve(schema)["properties"].(object)
	for field := range sent {
		if known[field] == nil {
			s.t.Errorf("%s sends %s, which the API doesn't know", name, field)
		}
	}
}

// checkResult checks that a method returns what was in the answer. It may leave
// out fields, but only in types that are not generated.
func checkResult(t *testing.T, name string, result, answer any) {
	t.Helper()
	b, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var got any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if list, ok := answer.([]any); ok && !strings.HasPrefix(string(b), "[") {
		answer = list[0] // a method that picks one
	}
	typ := reflect.TypeOf(result)
	for typ.Kind() == reflect.Pointer || typ.Kind() == reflect.Slice {
		typ = typ.Elem()
	}
	if slices.Contains([]string{"WorkspaceCreateResponse", "UserToken", "OnboardApproval"}, typ.Name()) {
		full := answer.(object)
		part := object{}
		for field := range got.(object) {
			part[field] = full[field]
		}
		answer = part
	}
	if !reflect.DeepEqual(got, answer) {
		want, _ := json.Marshal(answer)
		t.Errorf("%s returns\n%s\nof the answer\n%s", name, b, want)
	}
}
