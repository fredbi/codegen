// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package contracts

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/go-openapi/codegen/gentesting/internal/symbols"
	"github.com/go-openapi/testify/v2/assert"
	"github.com/go-openapi/testify/v2/require"
)

// failures records Errorf and Fatalf instead of failing, so a test can check the messages of failures it provokes.
type failures struct {
	*testing.T

	mu   sync.Mutex
	msgs []string
}

func (f *failures) Errorf(format string, args ...any) { f.recordf(format, args...) }
func (f *failures) Fatalf(format string, args ...any) { f.recordf(format, args...) }

func (f *failures) recordf(format string, args ...any) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.msgs = append(f.msgs, fmt.Sprintf(format, args...))
}

func (f *failures) text() string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return strings.Join(f.msgs, "\n")
}

// assertFails runs check against a recorder of failures, and checks that it fails with messages containing want.
func assertFails(t *testing.T, check func(testing.TB) bool, want ...string) {
	t.Helper()

	f := &failures{T: t}
	assert.False(t, check(f))
	for _, w := range want {
		assert.Contains(t, f.text(), w)
	}
}

func TestRequestAssert(t *testing.T) {
	got := Recorded{
		Method:   http.MethodGet,
		Path:     "/api/pets/5",
		RawQuery: "verbose=true&tag=a&tag=b",
		Header:   http.Header{"X-Request-Id": {"abc"}, "Content-Type": {"application/json"}},
		Body:     []byte(`{"name":"rex","id":5}`),
	}

	assert.True(t, Request{}.Assert(t, got), "an empty request matches anything")
	assert.True(t, Request{
		Method: http.MethodGet,
		Path:   "/api/pets/5",
		Query:  url.Values{"tag": {"a", "b"}, "verbose": {"true"}},
		Header: map[string]string{"x-request-id": "abc"},
		Body:   `{"id":5,"name":"rex"}`,
	}.Assert(t, got), "keys in any order, header names in any case, body as JSON")
	assert.True(t, Request{RawQuery: "verbose=true&tag=a&tag=b"}.Assert(t, got))

	assertFails(t, func(t testing.TB) bool {
		return Request{
			Method: http.MethodPost,
			Path:   "/api/pets/6",
			Query:  url.Values{"tag": {"b", "a"}, "verbose": {"true"}},
			Header: map[string]string{"X-Request-Id": "xyz", "Accept": "application/json"},
			Body:   `{"id":6}`,
		}.Assert(t, got)
	},
		"method of GET /api/pets/5?verbose=true&tag=a&tag=b (application/json)",
		"path of GET", "query of GET", "header Accept of GET", "header X-Request-Id of GET", "body of GET",
		`"POST"`, `"/api/pets/6"`, `"xyz"`,
	)

	assertFails(t, func(t testing.TB) bool { return Request{RawQuery: "tag=a&tag=b&verbose=true"}.Assert(t, got) },
		`"tag=a&tag=b&verbose=true"`) // a raw query keeps the order
	assertFails(t, func(t testing.TB) bool { return Request{Query: url.Values{}}.Assert(t, got) },
		"query of GET")
	assertFails(t, func(t testing.TB) bool { return Request{Query: url.Values{}}.Assert(t, Recorded{RawQuery: "%"}) },
		"invalid URL escape")

	text := Recorded{Header: http.Header{"Content-Type": {"text/plain"}}, Body: []byte("hi")}
	assert.True(t, Request{Body: "hi"}.Assert(t, text))
	assertFails(t, func(t testing.TB) bool { return Request{Body: "ho"}.Assert(t, text) }, `"ho"`, `"hi"`)
}

func TestResponseAssert(t *testing.T) {
	got := Recorded{Status: 404, Header: http.Header{"Content-Type": {"application/problem+json"}}, Body: []byte(`{"code":404}`)}

	assert.True(t, Response{}.Assert(t, got))
	assert.True(t, Response{Status: 404, Body: `{ "code": 404 }`}.Assert(t, got), "+json is JSON")
	assertFails(t, func(t testing.TB) bool { return Response{Status: 200, Body: `{"code":200}`}.Assert(t, got) },
		"status of 404 (application/problem+json)", "expected: 200", "body of 404")
	assertFails(t, func(t testing.TB) bool { return Response{Body: `{`}.Assert(t, got) }, "not valid json")
}

func TestRecorder(t *testing.T) {
	rec := NewRecorder(t)
	rec.Reply(Response{Status: http.StatusCreated, Body: `{"id":1}`})

	req, err := Request{
		Method: http.MethodPost, Path: "/api/pets", Query: url.Values{"dry": {"1"}},
		Header: map[string]string{"X-Request-Id": "abc"}, Body: `{"name":"rex"}`,
	}.HTTPRequest(t.Context(), rec.URL())
	require.NoError(t, err)

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	assert.Equal(t, http.StatusCreated, resp.StatusCode)
	assert.Equal(t, "application/json", resp.Header.Get("Content-Type"))
	assert.NotEmpty(t, rec.Host())

	assert.True(t, rec.Sent(t, Request{
		Method: http.MethodPost, Path: "/api/pets", Query: url.Values{"dry": {"1"}},
		Header: map[string]string{"Content-Type": "application/json"}, Body: `{"name":"rex"}`,
	}))
	assert.Len(t, rec.Requests(), 1)

	assertFails(t, func(t testing.TB) bool { return rec.Sent(t, Request{Path: "/api/pets/1"}) },
		`path of POST /api/pets?dry=1 (application/json) {"name":"rex"}`, `"/api/pets/1"`)
	assertFails(t, func(t testing.TB) bool { return NewRecorder(t).Sent(t, Request{Method: "GET", Path: "/x"}) },
		"no request received, want GET /x")
}

// petParams and petHandlerFunc stand for a generated operation: its params and its handler func type.
type (
	petParams struct {
		ID      int64
		Verbose *bool
		Tags    []string
	}

	petHandlerFunc func(petParams) int
)

// petServer binds GET /pets/{id}?verbose=&tag= into petParams and calls handle, as a generated server does.
func petServer(handle petHandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/pets/"), 10, 64)
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = fmt.Fprint(w, `{"code":602,"message":"id in path must be of type int64"}`)

			return
		}

		p := petParams{ID: id, Tags: r.URL.Query()["tag"]}
		if v := r.URL.Query().Get("verbose"); v != "" {
			b := v == "true"
			p.Verbose = &b
		}

		w.WriteHeader(handle(p))
	})
}

func newPetServer() (*Server, *Stub) {
	stub := NewStub("GetPet", reflect.TypeFor[petHandlerFunc](), func([]symbols.Entry) []reflect.Value {
		return []reflect.Value{reflect.ValueOf(http.StatusNoContent)}
	})

	return NewServer(petServer(stub.Func().Interface().(petHandlerFunc)), stub), stub
}

func TestServer(t *testing.T) {
	srv, stub := newPetServer()
	get := func(target string) Request {
		u, _ := url.Parse(target)

		return Request{Method: http.MethodGet, Path: u.Path, Query: u.Query()}
	}

	t.Run("holds", func(t *testing.T) {
		assert.True(t, srv.Serves(t, get("/pets/5"), Response{Status: http.StatusNoContent}))
		assert.True(t, srv.Binds(t, get("/pets/5?verbose=true&tag=a&tag=b"), "GetPet",
			map[string]any{"ID": 5, "Verbose": true, "Tags": []string{"a", "b"}}))
		assert.True(t, srv.Binds(t, get("/pets/5"), "GetPet", map[string]any{"Verbose": nil}), "nil pointer")
		assert.True(t, srv.Refuses(t, get("/pets/x"), http.StatusBadRequest, ErrorContains("602")))
		assert.NotNil(t, srv.Handler())
	})

	t.Run("each exchange holds its own calls", func(t *testing.T) {
		before := len(stub.Calls())
		ex := srv.Serve(t, get("/pets/7"))
		require.Len(t, ex.Calls, 1)
		assert.Equal(t, "GetPet", ex.Calls[0].Name)
		assert.Len(t, stub.Calls(), before+1)
		assert.Empty(t, srv.Serve(t, get("/pets/x")).Calls)
	})

	for _, tc := range []struct {
		name  string
		check func(testing.TB) bool
		want  []string
	}{
		{"response", func(t testing.TB) bool { return srv.Serves(t, get("/pets/5"), Response{Status: 200}) },
			[]string{"GET /pets/5: ", "status of 204", "expected: 200"}},
		{"params", func(t testing.TB) bool {
			return srv.Binds(t, get("/pets/5?verbose=false"), "GetPet",
				map[string]any{"ID": 6, "Verbose": true, "Tags": []string{"a"}, "Nope": 1})
		}, []string{"GET /pets/5?verbose=false: ", "field ID", "expected: 6", "field Verbose", "field Tags", "petParams has no field Nope"}},
		{"nil and not nil", func(t testing.TB) bool {
			return srv.Binds(t, get("/pets/5?verbose=true"), "GetPet", map[string]any{"Verbose": nil}) ||
				srv.Binds(t, get("/pets/5"), "GetPet", map[string]any{"Verbose": true})
		}, []string{"field Verbose: true, want nil", "field Verbose: nil, want true"}},
		{"value does not fit", func(t testing.TB) bool {
			return srv.Binds(t, get("/pets/5"), "GetPet", map[string]any{"ID": "five"})
		}, []string{`field ID: cannot use string "five" as int64`}},
		{"not reached", func(t testing.TB) bool { return srv.Binds(t, get("/pets/x"), "GetPet", nil) },
			[]string{"GET /pets/x did not reach GetPet: response 400 (application/json)"}},
		{"other stub", func(t testing.TB) bool { return srv.Binds(t, get("/pets/5"), "AddPet", nil) },
			[]string{"did not reach AddPet"}},
		{"not refused", func(t testing.TB) bool {
			return srv.Refuses(t, get("/pets/5"), http.StatusBadRequest, ErrorIs(errors.ErrUnsupported))
		}, []string{"GET /pets/5 reached GetPet, want it refused", "status of 204", `want error is "unsupported operation"`}},
	} {
		t.Run(tc.name, func(t *testing.T) { assertFails(t, tc.check, tc.want...) })
	}
}

func TestAssertFields(t *testing.T) {
	assertFails(t, func(t testing.TB) bool { return AssertFields(t, symbols.Entry{}, map[string]any{"ID": 1}) },
		"has no value")

	p := &petParams{ID: 5}
	assert.True(t, AssertFields(t, symbols.ValueEntry(reflect.ValueOf(p)), map[string]any{"ID": int64(5)}), "through a pointer")
}
