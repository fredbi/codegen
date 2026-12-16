// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package sourcecheck

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// maxFindings caps the findings listed in one failure message.
const maxFindings = 20

// finding is one diagnostic of a source check, at a position in a file of the target.
type finding struct {
	file    string // relative to the target directory, with forward slashes
	line    int
	col     int
	message string
}

func (f finding) String() string {
	return f.file + ":" + strconv.Itoa(f.line) + ":" + strconv.Itoa(f.col) + ": " + f.message
}

// positionLine matches "file.go:line:col: message", with the "vet: " prefix go vet puts on type errors.
var positionLine = regexp.MustCompile(`^(?:vet: )?(.+\.go):(\d+):(\d+): (.+)$`)

// parseFindings reads the findings in the output of a go command.
//
// Lines of the form "file.go:line:col: message" become findings. Package headers ("# path") are dropped.
// Any other line is returned in other, so a failure with no position still shows.
func parseFindings(output string) (found []finding, other []string) {
	for line := range strings.Lines(output) {
		line = strings.TrimRight(line, "\r\n")
		if line == "" || strings.HasPrefix(line, "# ") {
			continue
		}

		m := positionLine.FindStringSubmatch(line)
		if m == nil {
			other = append(other, line)

			continue
		}

		lineNo, _ := strconv.Atoi(m[2])
		col, _ := strconv.Atoi(m[3])
		found = append(found, finding{
			file:    strings.ReplaceAll(strings.TrimPrefix(m[1], "./"), `\`, "/"),
			line:    lineNo,
			col:     col,
			message: m[4],
		})
	}

	return found, other
}

// formatFindings lists findings sorted by file and position, then the other lines, at most maxFindings of each.
func formatFindings(found []finding, other []string) string {
	slices.SortFunc(found, func(a, b finding) int {
		return cmp.Or(cmp.Compare(a.file, b.file), cmp.Compare(a.line, b.line), cmp.Compare(a.col, b.col))
	})

	var b strings.Builder
	for i, f := range found {
		if i == maxFindings {
			fmt.Fprintf(&b, "\n... and %d more", len(found)-maxFindings)

			break
		}

		b.WriteString("\n" + f.String())
	}

	for i, line := range other {
		if i == maxFindings {
			fmt.Fprintf(&b, "\n... and %d more lines", len(other)-maxFindings)

			break
		}

		b.WriteString("\n" + line)
	}

	return b.String()
}
