// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package contracts

import (
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/go-openapi/codegen/gentesting/internal/symbols"
	"github.com/go-openapi/codegen/gentesting/internal/typeutil"
)

// Call is one call of a [Stub]: its name and its arguments.
type Call struct {
	Name string
	Args []symbols.Entry
}

// Exchange is a request served by a [Server]: the response, and the stub calls the request made.
type Exchange struct {
	Response Recorded
	Calls    []Call
}

// RefusedError is the error [Server.Refuses] passes to its matchers: the status and body of the response.
type RefusedError struct {
	Status int
	Body   []byte
}

func (e *RefusedError) Error() string { return fmt.Sprintf("%d: %s", e.Status, e.Body) }

// Server checks the contract of a generated server: the response to a request, the params an operation handler
// gets, and the requests it refuses.
//
// The handlers of the operations are [Stub] values, set by the layer that builds the server.
// A Server runs one request at a time, so each [Exchange] holds the calls of its own request:
// subtests can share a Server under t.Parallel.
type Server struct {
	handler http.Handler
	stubs   []*Stub

	mu sync.Mutex
}

// NewServer returns the contract of the handler h, whose operations call stubs.
func NewServer(h http.Handler, stubs ...*Stub) *Server {
	return &Server{handler: h, stubs: stubs}
}

// Handler returns the handler of the server, to serve it with [httptest.NewServer].
func (s *Server) Handler() http.Handler { return s.handler }

// Session runs fn alone on the server, and returns the stub calls made while it ran.
//
// Use it to send requests another way than [Server.Serve], such as through a generated client.
func (s *Server) Session(fn func()) []Call {
	s.mu.Lock()
	defer s.mu.Unlock()

	before := make([]int, len(s.stubs))
	for i, stub := range s.stubs {
		before[i] = stub.count()
	}

	fn()

	var calls []Call
	for i, stub := range s.stubs {
		for _, args := range stub.Calls()[before[i]:] {
			calls = append(calls, Call{Name: stub.Name(), Args: args})
		}
	}

	return calls
}

// Serve sends req to the server and returns the exchange. It fails t when req cannot be built.
func (s *Server) Serve(t testing.TB, req Request) Exchange {
	t.Helper()

	httpReq, err := req.HTTPRequest(t.Context(), "http://gentesting.test")
	if err != nil {
		t.Fatalf("gentesting: request %s %s: %v", req.Method, req.Path, err)
	}

	rec := httptest.NewRecorder()
	calls := s.Session(func() { s.handler.ServeHTTP(rec, httpReq) })

	return Exchange{
		Response: Recorded{Status: rec.Code, Header: rec.Header(), Body: rec.Body.Bytes()},
		Calls:    calls,
	}
}

// Serves checks that the server answers req with a response that matches want.
func (s *Server) Serves(t testing.TB, req Request, want Response) bool {
	t.Helper()

	ex := s.Serve(t, req)
	if diffs := want.Match(ex.Response); len(diffs) > 0 {
		t.Errorf("gentesting: %s %s: response %s:\n%s", req.Method, req.Path, ex.Response, formatDiffs(diffs))

		return false
	}

	return true
}

// Binds checks that req reaches the stub named name, and that its first argument, the params of the operation,
// holds these fields. Each value is converted to the type of its field as for [Exports.ConstEquals],
// and compared with the value a pointer field points to. Fields left out are not checked.
func (s *Server) Binds(t testing.TB, req Request, name string, fields map[string]any) bool {
	t.Helper()

	ex := s.Serve(t, req)
	i := slices.IndexFunc(ex.Calls, func(c Call) bool { return c.Name == name })
	if i < 0 {
		t.Errorf("gentesting: %s %s did not reach %s: response %s", req.Method, req.Path, name, ex.Response)

		return false
	}

	if len(ex.Calls[i].Args) == 0 {
		t.Errorf("gentesting: %s got no params", name)

		return false
	}

	diffs := FieldDiffs(ex.Calls[i].Args[0], fields)
	if len(diffs) > 0 {
		t.Errorf("gentesting: %s %s: %s got params:\n%s", req.Method, req.Path, name, formatDiffs(diffs))

		return false
	}

	return true
}

// Refuses checks that the server answers req with status, without calling any stub, and that the matchers
// accept a [RefusedError] holding the response.
func (s *Server) Refuses(t testing.TB, req Request, status int, matchers ...ErrorMatcher) bool {
	t.Helper()

	ex := s.Serve(t, req)
	ok := true
	if len(ex.Calls) > 0 {
		t.Errorf("gentesting: %s %s reached %s, want it refused", req.Method, req.Path, ex.Calls[0].Name)
		ok = false
	}

	if ex.Response.Status != status {
		t.Errorf("gentesting: %s %s: status %d, want %d: %s", req.Method, req.Path, ex.Response.Status, status, ex.Response)
		ok = false
	}

	refused := &RefusedError{Status: ex.Response.Status, Body: ex.Response.Body}
	for _, m := range matchers {
		if err := m.Match(refused); err != nil {
			t.Errorf("gentesting: %s %s: want %s: %v", req.Method, req.Path, m, err)
			ok = false
		}
	}

	return ok
}

// FieldDiffs compares the fields of the struct entry, or of the struct it points to, with want,
// and returns the differences. Each value is converted to the type of its field, and compared with the value
// a pointer field points to.
func FieldDiffs(entry symbols.Entry, want map[string]any) []string {
	target, ok := entry.Elem()
	if !ok {
		return []string{"no value"}
	}

	var diffs []string
	for _, name := range slices.Sorted(maps.Keys(want)) {
		field, ok := target.Field(name)
		if !ok {
			diffs = append(diffs, "no field "+name)

			continue
		}

		if diff := fieldDiff(field.Value(), want[name], entry.Symbol().PkgPath); diff != "" {
			diffs = append(diffs, name+": "+diff)
		}
	}

	return diffs
}

func fieldDiff(got reflect.Value, want any, local string) string {
	for got.Kind() == reflect.Pointer && (want == nil || reflect.TypeOf(want) != got.Type()) {
		if want == nil {
			if got.IsNil() {
				return ""
			}

			return typeutil.FormatValue(got.Elem()) + ", want nil"
		}

		if got.IsNil() {
			return fmt.Sprintf("nil, want %v", want)
		}

		got = got.Elem()
	}

	w, err := typeutil.ConvertWant(want, got.Type(), local)
	if err != nil {
		return err.Error()
	}

	if !typeutil.EqualValues(got, w) {
		return fmt.Sprintf("%s, want %s", typeutil.FormatValue(got), typeutil.FormatValue(w))
	}

	return ""
}

func formatDiffs(diffs []string) string {
	return "\t" + strings.Join(diffs, "\n\t")
}
