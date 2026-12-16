// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package contracts

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// Recorder is an HTTP server that records the requests it receives and replies with a canned [Response].
// Point a generated client at [Recorder.URL] to check the requests it sends.
//
// A Recorder is safe for concurrent use. Give each subtest its own when they set different replies.
type Recorder struct {
	srv *httptest.Server

	mu       sync.Mutex
	reply    Response
	requests []Recorded
}

// NewRecorder starts a recorder that replies with an empty 200 response. The test closes it when it ends.
func NewRecorder(t testing.TB) *Recorder {
	t.Helper()

	r := &Recorder{reply: Response{Status: http.StatusOK}}
	r.srv = httptest.NewServer(http.HandlerFunc(r.serve))
	t.Cleanup(r.srv.Close)

	return r
}

// URL returns the base URL of the recorder, such as "http://127.0.0.1:41235".
func (r *Recorder) URL() string { return r.srv.URL }

// Host returns the host and port of the recorder, such as "127.0.0.1:41235".
func (r *Recorder) Host() string { return r.srv.Listener.Addr().String() }

// Reply sets the response to every request from now on.
func (r *Recorder) Reply(resp Response) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.reply = resp
}

// Requests returns the requests received so far, in order.
func (r *Recorder) Requests() []Recorded {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]Recorded(nil), r.requests...)
}

// Sent checks that the last request the recorder received matches want, and fails t otherwise.
func (r *Recorder) Sent(t testing.TB, want Request) bool {
	t.Helper()

	requests := r.Requests()
	if len(requests) == 0 {
		t.Errorf("gentesting: no request received, want %s %s", want.Method, want.Path)

		return false
	}

	got := requests[len(requests)-1]
	if diffs := want.Match(got); len(diffs) > 0 {
		t.Errorf("gentesting: request %s:\n%s", got, formatDiffs(diffs))

		return false
	}

	return true
}

func (r *Recorder) serve(w http.ResponseWriter, req *http.Request) {
	got, err := recordRequest(req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)

		return
	}

	r.mu.Lock()
	r.requests = append(r.requests, got)
	reply := r.reply
	r.mu.Unlock()

	reply.write(w)
}
