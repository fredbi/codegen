// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package contracts

import (
	"context"
	"fmt"
	"io"
	"maps"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/go-openapi/testify/v2/assert"
)

// Request is an HTTP request as plain data: what a test sends to a server, or expects a client to send.
//
// An empty field is not checked: a Request with only Method and Path matches any query, header and body.
type Request struct {
	Method string
	Path   string // the path with the base path: "/api/pets/5"

	// Query holds the query parameters, compared as parsed values: the order of the keys does not matter,
	// the order of the values of one key does. A non-nil empty Query requires no query at all.
	Query url.Values

	// RawQuery is the query as written on the wire, compared as is. Use it when the encoding matters.
	RawQuery string

	// Header lists headers the request must carry, with these values. Other headers are ignored.
	Header map[string]string

	// Body is compared as JSON when the content type is JSON, as bytes otherwise.
	// When a test sends a Body and sets no Content-Type header, the request carries "application/json".
	Body string
}

// Response is an HTTP response as plain data: what a test expects from a server, or replies to a client.
//
// Status 0 and an empty Body are not checked.
type Response struct {
	Status int
	Header map[string]string // headers the response must carry; others are ignored
	Body   string            // compared as JSON when the content type is JSON, as bytes otherwise
}

// Recorded is an HTTP request or response as it went on the wire.
type Recorded struct {
	Method   string
	Path     string
	RawQuery string
	Status   int
	Header   http.Header
	Body     []byte
}

// String writes the request or the response for a failure message.
func (r Recorded) String() string {
	var b strings.Builder
	if r.Method != "" {
		fmt.Fprintf(&b, "%s %s", r.Method, r.Path)
		if r.RawQuery != "" {
			b.WriteString("?" + r.RawQuery)
		}
	} else {
		fmt.Fprintf(&b, "%d", r.Status)
	}

	if ct := r.Header.Get("Content-Type"); ct != "" {
		b.WriteString(" (" + ct + ")")
	}

	if len(r.Body) > 0 {
		b.WriteString(" " + string(r.Body))
	}

	return b.String()
}

// HTTPRequest returns the request to send to base, a URL with no path, such as an httptest server URL.
func (r Request) HTTPRequest(ctx context.Context, base string) (*http.Request, error) {
	u, err := url.Parse(base)
	if err != nil {
		return nil, err
	}

	u.Path = r.Path
	u.RawQuery = r.RawQuery
	if r.RawQuery == "" && r.Query != nil {
		u.RawQuery = r.Query.Encode()
	}

	var body io.Reader
	if r.Body != "" {
		body = strings.NewReader(r.Body)
	}

	req, err := http.NewRequestWithContext(ctx, r.Method, u.String(), body)
	if err != nil {
		return nil, err
	}

	for k, v := range r.Header {
		req.Header.Set(k, v)
	}

	if r.Body != "" && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/json")
	}

	return req, nil
}

// Assert checks that got matches the request r expects, and fails t once for each difference.
func (r Request) Assert(t assert.T, got Recorded) bool {
	if h, ok := t.(interface{ Helper() }); ok {
		h.Helper()
	}

	ok := true
	if r.Method != "" {
		ok = assert.Equal(t, r.Method, got.Method, "method of %s", got) && ok
	}

	if r.Path != "" {
		ok = assert.Equal(t, r.Path, got.Path, "path of %s", got) && ok
	}

	switch {
	case r.RawQuery != "":
		ok = assert.Equal(t, r.RawQuery, got.RawQuery, "query of %s", got) && ok
	case r.Query != nil:
		query, err := url.ParseQuery(got.RawQuery)
		ok = assert.NoError(t, err, "query of %s", got) && assert.Equal(t, r.Query, query, "query of %s", got) && ok
	}

	ok = assertHeader(t, r.Header, got) && ok

	return assertBody(t, r.Body, got) && ok
}

// Assert checks that got matches the response r expects, and fails t once for each difference.
func (r Response) Assert(t assert.T, got Recorded) bool {
	if h, ok := t.(interface{ Helper() }); ok {
		h.Helper()
	}

	ok := true
	if r.Status != 0 {
		ok = assert.Equal(t, r.Status, got.Status, "status of %s", got) && ok
	}

	ok = assertHeader(t, r.Header, got) && ok

	return assertBody(t, r.Body, got) && ok
}

// write writes the response to w, with "application/json" when it has a body and no Content-Type header.
func (r Response) write(w http.ResponseWriter) {
	for k, v := range r.Header {
		w.Header().Set(k, v)
	}

	if r.Body != "" && w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", "application/json")
	}

	w.WriteHeader(statusOrOK(r.Status))
	_, _ = io.WriteString(w, r.Body)
}

// recordRequest reads req, its body included.
func recordRequest(req *http.Request) (Recorded, error) {
	var body []byte
	if req.Body != nil {
		var err error
		if body, err = io.ReadAll(req.Body); err != nil {
			return Recorded{}, err
		}
	}

	return Recorded{
		Method:   req.Method,
		Path:     req.URL.Path,
		RawQuery: req.URL.RawQuery,
		Header:   req.Header.Clone(),
		Body:     body,
	}, nil
}

func assertHeader(t assert.T, want map[string]string, got Recorded) bool {
	if h, ok := t.(interface{ Helper() }); ok {
		h.Helper()
	}

	ok := true
	for _, k := range slices.Sorted(maps.Keys(want)) {
		ok = assert.Contains(t, got.Header.Values(k), want[k], "header %s of %s", k, got) && ok
	}

	return ok
}

// assertBody compares the bodies as JSON when got has a JSON content type, as text otherwise.
func assertBody(t assert.T, want string, got Recorded) bool {
	if h, ok := t.(interface{ Helper() }); ok {
		h.Helper()
	}

	if want == "" {
		return true
	}

	if isJSON(got.Header.Get("Content-Type")) {
		return assert.JSONEq(t, want, string(got.Body), "body of %s", got)
	}

	return assert.Equal(t, want, string(got.Body), "body of %s", got)
}

func isJSON(contentType string) bool {
	media, _, err := mime.ParseMediaType(contentType)

	return err == nil && (media == "application/json" || strings.HasSuffix(media, "+json"))
}

// statusOrOK returns status, or 200 when status is 0.
func statusOrOK(status int) int {
	if status == 0 {
		return http.StatusOK
	}

	return status
}
