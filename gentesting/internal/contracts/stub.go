// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package contracts

import (
	"reflect"
	"sync"

	"github.com/go-openapi/codegen/gentesting/internal/symbols"
)

// Stub is a function of a generated func type, built with [reflect.MakeFunc], that records its calls.
//
// Use it to stand in for the code a test does not run, such as the handler of a generated server operation:
// set [Stub.Func] where the generated code expects the function, and read the arguments it got from [Stub.Calls].
type Stub struct {
	name string
	fn   reflect.Value

	mu    sync.Mutex
	calls [][]symbols.Entry
}

// NewStub returns a stub named name of the func type funcType. reply returns the results of each call,
// one per result of funcType, from the arguments.
func NewStub(name string, funcType reflect.Type, reply func(args []symbols.Entry) []reflect.Value) *Stub {
	s := &Stub{name: name}
	s.fn = reflect.MakeFunc(funcType, func(in []reflect.Value) []reflect.Value {
		args := make([]symbols.Entry, len(in))
		for i, v := range in {
			args[i] = symbols.ValueEntry(v)
		}

		s.mu.Lock()
		s.calls = append(s.calls, args)
		s.mu.Unlock()

		return reply(args)
	})

	return s
}

// Name returns the name of the stub, such as the operation it stands for.
func (s *Stub) Name() string { return s.name }

// Func returns the function, a value of the func type of the stub.
func (s *Stub) Func() reflect.Value { return s.fn }

// Calls returns the arguments of every call so far, in order.
func (s *Stub) Calls() [][]symbols.Entry {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([][]symbols.Entry(nil), s.calls...)
}

func (s *Stub) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return len(s.calls)
}
