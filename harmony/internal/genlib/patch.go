// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// A hunk is one change of a unified diff: old lines replaced by new ones,
// expected at line start (1-based) of the file.
type hunk struct {
	start    int
	old, new []string
}

// applyPatch applies a unified diff, as git diff writes them, to the
// files under dir, leaving out the first component of their paths (as
// patch -p1 does). Each hunk must match exactly, though it may have moved.
func applyPatch(dir, name string) error {
	b, err := os.ReadFile(name)
	if err != nil {
		return err
	}
	lines := strings.SplitAfter(string(b), "\n")
	for i := 0; i < len(lines); {
		if !strings.HasPrefix(lines[i], "--- ") || i+1 >= len(lines) || !strings.HasPrefix(lines[i+1], "+++ ") {
			i++
			continue
		}
		path := strings.TrimSuffix(strings.TrimPrefix(lines[i+1], "+++ "), "\n")
		_, rel, ok := strings.Cut(path, "/")
		if !ok || !filepath.IsLocal(rel) || strings.HasPrefix(lines[i], "--- /dev/null") {
			return fmt.Errorf("%s: unsupported file %q", name, path)
		}
		i += 2
		var hunks []hunk
		for i < len(lines) && strings.HasPrefix(lines[i], "@@ ") {
			h, next, err := parseHunk(lines, i)
			if err != nil {
				return fmt.Errorf("%s:%d: %w", name, i+1, err)
			}
			hunks = append(hunks, h)
			i = next
		}
		if err := patchFile(filepath.Join(dir, filepath.FromSlash(rel)), hunks); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}

// parseHunk reads the hunk whose header is lines[i], returning it and the
// index of the line after it.
func parseHunk(lines []string, i int) (hunk, int, error) {
	// @@ -start,count +start,count @@
	f := strings.Fields(lines[i])
	if len(f) < 4 || !strings.HasPrefix(f[1], "-") || !strings.HasPrefix(f[2], "+") {
		return hunk{}, 0, fmt.Errorf("bad hunk header %q", lines[i])
	}
	start, oldN, err := hunkRange(f[1][1:])
	if err != nil {
		return hunk{}, 0, err
	}
	_, newN, err := hunkRange(f[2][1:])
	if err != nil {
		return hunk{}, 0, err
	}
	h := hunk{start: start}
	if oldN == 0 {
		h.start++ // the line after which it inserts
	}
	for i++; len(h.old) < oldN || len(h.new) < newN; i++ {
		if i >= len(lines) || lines[i] == "" {
			return hunk{}, 0, fmt.Errorf("hunk ends early")
		}
		l := lines[i]
		switch l[0] {
		case ' ':
			h.old = append(h.old, l[1:])
			h.new = append(h.new, l[1:])
		case '-':
			h.old = append(h.old, l[1:])
		case '+':
			h.new = append(h.new, l[1:])
		case '\n': // an empty context line, as some tools write them
			h.old = append(h.old, l)
			h.new = append(h.new, l)
		default:
			return hunk{}, 0, fmt.Errorf("bad hunk line %q", l)
		}
	}
	// "\ No newline at end of file" applies to the line before it.
	if i < len(lines) && strings.HasPrefix(lines[i], `\`) {
		return hunk{}, 0, fmt.Errorf("files without a final newline are not supported")
	}
	return h, i, nil
}

// hunkRange parses "start,count" or "start".
func hunkRange(s string) (start, count int, err error) {
	a, b, ok := strings.Cut(s, ",")
	if start, err = strconv.Atoi(a); err != nil {
		return 0, 0, fmt.Errorf("bad hunk range %q", s)
	}
	count = 1
	if ok {
		if count, err = strconv.Atoi(b); err != nil {
			return 0, 0, fmt.Errorf("bad hunk range %q", s)
		}
	}
	return start, count, nil
}

// patchFile applies hunks to a file, in order.
func patchFile(name string, hunks []hunk) error {
	info, err := os.Stat(name)
	if err != nil {
		return err
	}
	b, err := os.ReadFile(name)
	if err != nil {
		return err
	}
	lines := strings.SplitAfter(string(b), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	delta := 0 // how far the file's lines have moved
	for _, h := range hunks {
		want := h.start - 1 + delta
		at := find(lines, h.old, want)
		if at < 0 {
			return fmt.Errorf("%s: hunk at line %d does not apply", name, h.start)
		}
		lines = append(lines[:at:at], append(h.new, lines[at+len(h.old):]...)...)
		delta = at - (h.start - 1) + len(h.new) - len(h.old)
	}
	return os.WriteFile(name, []byte(strings.Join(lines, "")), info.Mode().Perm())
}

// find returns the index of the occurrence of old in lines nearest to
// want, or -1.
func find(lines, old []string, want int) int {
	match := func(at int) bool {
		if at < 0 || at+len(old) > len(lines) {
			return false
		}
		for i, l := range old {
			if lines[at+i] != l {
				return false
			}
		}
		return true
	}
	for d := 0; d <= len(lines); d++ {
		if match(want - d) {
			return want - d
		}
		if match(want + d) {
			return want + d
		}
	}
	return -1
}
