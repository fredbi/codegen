// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package contracts

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"mime"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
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

// Match returns the differences between the request r expects and got, or nil.
func (r Request) Match(got Recorded) []string {
	var diffs []string
	if r.Method != "" && r.Method != got.Method {
		diffs = append(diffs, fmt.Sprintf("method %s, want %s", got.Method, r.Method))
	}

	if r.Path != "" && r.Path != got.Path {
		diffs = append(diffs, fmt.Sprintf("path %q, want %q", got.Path, r.Path))
	}

	switch {
	case r.RawQuery != "":
		if r.RawQuery != got.RawQuery {
			diffs = append(diffs, fmt.Sprintf("query %q, want %q", got.RawQuery, r.RawQuery))
		}
	case r.Query != nil:
		gotQuery, err := url.ParseQuery(got.RawQuery)
		if err != nil {
			diffs = append(diffs, fmt.Sprintf("query %q: %v", got.RawQuery, err))
		} else if !equalQuery(r.Query, gotQuery) {
			diffs = append(diffs, fmt.Sprintf("query %v, want %v", sortedQuery(gotQuery), sortedQuery(r.Query)))
		}
	}

	diffs = append(diffs, matchHeader(r.Header, got.Header)...)

	return append(diffs, matchBody(r.Body, got)...)
}

// Match returns the differences between the response r expects and got, or nil.
func (r Response) Match(got Recorded) []string {
	var diffs []string
	if r.Status != 0 && r.Status != got.Status {
		diffs = append(diffs, fmt.Sprintf("status %d, want %d", got.Status, r.Status))
	}

	diffs = append(diffs, matchHeader(r.Header, got.Header)...)

	return append(diffs, matchBody(r.Body, got)...)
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

func matchHeader(want map[string]string, got http.Header) []string {
	var diffs []string
	for _, k := range slices.Sorted(maps.Keys(want)) {
		values, ok := got[http.CanonicalHeaderKey(k)]
		switch {
		case !ok:
			diffs = append(diffs, fmt.Sprintf("no header %s, want %q", k, want[k]))
		case !slices.Contains(values, want[k]):
			diffs = append(diffs, fmt.Sprintf("header %s %q, want %q", k, strings.Join(values, ", "), want[k]))
		}
	}

	return diffs
}

func matchBody(want string, got Recorded) []string {
	if want == "" {
		return nil
	}

	if isJSON(got.Header.Get("Content-Type")) {
		var w, g any
		if err := json.Unmarshal([]byte(want), &w); err != nil {
			return []string{fmt.Sprintf("the expected body is not JSON: %v", err)}
		}

		if err := json.Unmarshal(got.Body, &g); err != nil || !reflect.DeepEqual(w, g) {
			return []string{fmt.Sprintf("body %s, want %s", got.Body, want)}
		}

		return nil
	}

	if !bytes.Equal([]byte(want), got.Body) {
		return []string{fmt.Sprintf("body %q, want %q", got.Body, want)}
	}

	return nil
}

func isJSON(contentType string) bool {
	media, _, err := mime.ParseMediaType(contentType)

	return err == nil && (media == "application/json" || strings.HasSuffix(media, "+json"))
}

func equalQuery(want, got url.Values) bool {
	if len(want) != len(got) {
		return false
	}

	for k, w := range want {
		if !slices.Equal(w, got[k]) {
			return false
		}
	}

	return true
}

// sortedQuery writes a query with its keys sorted, for failure messages.
func sortedQuery(q url.Values) string {
	parts := make([]string, 0, len(q))
	for _, k := range slices.Sorted(maps.Keys(q)) {
		parts = append(parts, fmt.Sprintf("%s=%q", k, q[k]))
	}

	return "{" + strings.Join(parts, " ") + "}"
}

// statusOrOK returns status, or 200 when status is 0.
func statusOrOK(status int) int {
	if status == 0 {
		return http.StatusOK
	}

	return status
}
