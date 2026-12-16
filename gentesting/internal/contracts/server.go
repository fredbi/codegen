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
	"sync"
	"testing"

	"github.com/go-openapi/codegen/gentesting/internal/symbols"
	"github.com/go-openapi/codegen/gentesting/internal/typeutil"
	"github.com/go-openapi/testify/v2/assert"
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

	return want.Assert(prefixed(t, req), s.Serve(t, req).Response)
}

// Binds checks that req reaches the stub named name, and that its first argument, the params of the operation,
// holds these fields, as for [AssertFields]. Fields left out are not checked.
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

	return AssertFields(prefixed(t, req), ex.Calls[i].Args[0], fields)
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

	ok = assert.Equal(prefixed(t, req), status, ex.Response.Status, "status of %s", ex.Response) && ok

	refused := &RefusedError{Status: ex.Response.Status, Body: ex.Response.Body}
	for _, m := range matchers {
		if err := m.Match(refused); err != nil {
			t.Errorf("gentesting: %s %s: want %s: %v", req.Method, req.Path, m, err)
			ok = false
		}
	}

	return ok
}

// AssertFields checks the fields of the struct entry, or of the struct it points to, and fails t once for each
// field that differs from want. Each value is converted to the type of its field as for [Exports.ConstEquals],
// and compared with the value a pointer field points to; nil wants a nil pointer.
func AssertFields(t assert.T, entry symbols.Entry, want map[string]any) bool {
	if h, ok := t.(interface{ Helper() }); ok {
		h.Helper()
	}

	target, ok := entry.Elem()
	if !ok {
		t.Errorf("gentesting: %s has no value", entry.Symbol().Name)

		return false
	}

	ok = true
	for _, name := range slices.Sorted(maps.Keys(want)) {
		field, found := target.Field(name)
		if !found {
			t.Errorf("gentesting: %s has no field %s", target.Symbol().Name, name)
			ok = false

			continue
		}

		ok = assertField(t, name, field.Value(), want[name], entry.Symbol().PkgPath) && ok
	}

	return ok
}

func assertField(t assert.T, name string, got reflect.Value, want any, local string) bool {
	if h, ok := t.(interface{ Helper() }); ok {
		h.Helper()
	}

	for got.Kind() == reflect.Pointer && (want == nil || reflect.TypeOf(want) != got.Type()) {
		switch {
		case want == nil && got.IsNil():
			return true
		case want == nil:
			t.Errorf("gentesting: field %s: %s, want nil", name, typeutil.FormatValue(got.Elem()))

			return false
		case got.IsNil():
			t.Errorf("gentesting: field %s: nil, want %v", name, want)

			return false
		}

		got = got.Elem()
	}

	w, err := typeutil.ConvertWant(want, got.Type(), local)
	if err != nil {
		t.Errorf("gentesting: field %s: %v", name, err)

		return false
	}

	if typeutil.EqualValues(got, w) {
		return true
	}

	if assert.Equal(t, w.Interface(), got.Interface(), "field %s", name) {
		// reflect.DeepEqual and the Equal method of the type disagree
		t.Errorf("gentesting: field %s: %s, want %s", name, typeutil.FormatValue(got), typeutil.FormatValue(w))
	}

	return false
}

// prefixed returns t, with "METHOD /path?query: " ahead of each failure message.
func prefixed(t testing.TB, req Request) assert.T {
	target := req.Path
	switch {
	case req.RawQuery != "":
		target += "?" + req.RawQuery
	case len(req.Query) > 0:
		target += "?" + req.Query.Encode()
	}

	return prefixT{TB: t, prefix: req.Method + " " + target + ": "}
}

type prefixT struct {
	testing.TB

	prefix string
}

func (p prefixT) Errorf(format string, args ...any) {
	p.Helper()
	p.TB.Errorf(p.prefix+format, args...)
}
