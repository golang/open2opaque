// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package ignore implements checking if a certain file (typically .proto or
// .go) should be ignored by the open2opaque pipeline.
package ignore

import (
	"os"
	"path/filepath"
	"strings"

	log "github.com/golang/glog"
)

// List allows checking if a certain file (typically .proto or .go files) should
// be ignored by the open2opaque pipeline.
//
// Entries ending in "/" match directory prefixes; all other entries match exact
// file paths. Entries prefixed with "!" negate a broader directory exclusion.
//
// Matching is order-independent and the most specific rule wins:
//   - Exact file rules beat directory prefixes.
//   - Longer directory prefixes beat shorter ones, so deeper subdirectories or
//     files can nest arbitrarily (e.g., "vendor/", "!vendor/abc/", and
//     "vendor/abc/xyz/" ignores vendor/ and vendor/abc/xyz/ while keeping
//     vendor/abc/ included).
//   - Ties (identical ignored and negated entries) fail safe to ignored.
type List struct {
	IgnoredFiles map[string]bool
	IgnoredDirs  []string
	NegatedFiles map[string]bool
	NegatedDirs  []string
}

// Add adds the depot path (or "!"-prefixed negation) to the ignore list.
func (l *List) Add(path string) {
	if negated, ok := strings.CutPrefix(path, "!"); ok {
		if negated == "" {
			return
		}
		if strings.HasSuffix(negated, "/") {
			l.NegatedDirs = append(l.NegatedDirs, negated)
			return
		}
		if l.NegatedFiles == nil {
			l.NegatedFiles = make(map[string]bool)
		}
		l.NegatedFiles[negated] = true
		return
	}
	if strings.HasSuffix(path, "/") {
		l.IgnoredDirs = append(l.IgnoredDirs, path)
		return
	}
	if l.IgnoredFiles == nil {
		l.IgnoredFiles = make(map[string]bool)
	}
	l.IgnoredFiles[path] = true
}

// Contains returns true if the loaded ignorelist contains path.
func (l *List) Contains(path string) bool {
	if l == nil {
		return false
	}
	if l.IgnoredFiles[path] {
		return true
	}
	if l.NegatedFiles[path] {
		return false
	}
	// Among matching directory prefixes, the longest (most specific) prefix wins;
	// equal length means both "dir/" and "!dir/" were added and fails safe to true.
	ignoredLen := longestPrefixLen(l.IgnoredDirs, path)
	if ignoredLen == 0 {
		return false
	}
	negatedLen := longestPrefixLen(l.NegatedDirs, path)
	return ignoredLen >= negatedLen
}

func longestPrefixLen(dirs []string, path string) int {
	maxLen := 0
	for _, dir := range dirs {
		if len(dir) > maxLen && strings.HasPrefix(path, dir) {
			maxLen = len(dir)
		}
	}
	return maxLen
}

// LoadList loads an ignore list from files matching the provided glob pattern
// (see http://godoc/3/file/base/go/file#Match for the syntax definition).
func LoadList(pattern string) (*List, error) {
	matches, err := glob(pattern)
	if err != nil {
		return nil, err
	}
	var lines []string
	for _, f := range matches {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		lines = append(lines, strings.Split(strings.TrimSpace(string(b)), "\n")...)
	}
	l := &List{
		IgnoredFiles: make(map[string]bool, len(lines)),
		NegatedFiles: make(map[string]bool),
	}
	for _, line := range lines {
		if strings.HasPrefix(line, "#") {
			continue // skip comments
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue // skip empty lines
		}
		l.Add(line)
	}
	log.Infof("Loaded ignore list from pattern %q: %d ignored files, %d ignored directories, %d negated files, and %d negated directories.",
		pattern, len(l.IgnoredFiles), len(l.IgnoredDirs), len(l.NegatedFiles), len(l.NegatedDirs))
	return l, nil
}

var glob = func(pattern string) ([]string, error) {
	return filepath.Glob(pattern)
}
