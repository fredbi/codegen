// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

// Package target runs the steps of one test on the code it generates: prepare the module, check the source,
// build and load it.
//
// It ties together [modules], [sourcecheck] and the [plugin] backend.
package target
