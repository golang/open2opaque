// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ignore_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"google.golang.org/open2opaque/internal/ignore"
)

func TestIgnoreList(t *testing.T) {
	dir := t.TempDir()

	if err := os.WriteFile(filepath.Join(dir, "file1.txt"), []byte(`
a/b/

	`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "file2.txt"), []byte(`
c/d/e/some.proto
	`), 0644); err != nil {
		t.Fatal(err)
	}

	testCases := []struct {
		loadPattern string
		path        string
		want        bool
	}{
		{
			loadPattern: filepath.Join(dir, "file*.txt"),
			path:        "a/b/some.proto",
			want:        true,
		},
		{
			loadPattern: filepath.Join(dir, "file1*.txt"),
			path:        "a/b/some.proto",
			want:        true,
		},
		{
			loadPattern: filepath.Join(dir, "file2*.txt"),
			path:        "a/b/some.proto",
			want:        false,
		},
		{
			loadPattern: filepath.Join(dir, "file*.txt"),
			path:        "a/b/x/some.proto",
			want:        true,
		},
		{
			loadPattern: filepath.Join(dir, "file*.txt"),
			path:        "a/x/some.proto",
			want:        false,
		},
		{
			loadPattern: filepath.Join(dir, "file*.txt"),
			path:        "c/d/e/some.proto",
			want:        true,
		},
		{
			loadPattern: filepath.Join(dir, "file1*.txt"),
			path:        "c/d/e/some.proto",
			want:        false,
		},
	}

	for _, tc := range testCases {
		ignoreList, err := ignore.LoadList(tc.loadPattern)
		if err != nil {
			t.Fatal(err)
		}
		if got := ignoreList.Contains(tc.path); got != tc.want {
			t.Errorf("Using pattern %q, Contains(%s) = %v, want %v", tc.loadPattern, tc.path, got, tc.want)
		}
	}
}

func TestIgnoreListNegation(t *testing.T) {
	dir := t.TempDir()

	// Put the deeper re-ignore in a file that sorts before the broader ignore
	// and negation to verify multi-file glob evaluation is order-independent.
	if err := os.WriteFile(filepath.Join(dir, "01_overrides.txt"), []byte(`
vendor/allowed/broken/
vendor/allowed/bad.go
!vendor/allowed/broken/ok.go
tie_dir/
tie_file.go
`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "02_base.txt"), []byte(`
vendor/
!vendor/allowed/
!vendor/allowed/broken/reallowed/
!tie_dir/
!tie_file.go
!only_negated/
!
`), 0644); err != nil {
		t.Fatal(err)
	}

	ignoreList, err := ignore.LoadList(filepath.Join(dir, "*.txt"))
	if err != nil {
		t.Fatal(err)
	}

	testCases := []struct {
		name string
		path string
		want bool
	}{
		{
			name: "ignored_dir",
			path: "vendor/other/a.go",
			want: true,
		},
		{
			name: "negated_subdir",
			path: "vendor/allowed/a.go",
			want: false,
		},
		{
			name: "negated_subdir_nested",
			path: "vendor/allowed/sub/a.go",
			want: false,
		},
		{
			name: "negated_dir_prefix_boundary",
			path: "vendor/allowed_extra/a.go",
			want: true,
		},
		{
			name: "reignored_deeper_subdir",
			path: "vendor/allowed/broken/a.go",
			want: true,
		},
		{
			name: "renegated_even_deeper_subdir",
			path: "vendor/allowed/broken/reallowed/a.go",
			want: false,
		},
		{
			name: "exact_file_negation_beats_dir_ignore",
			path: "vendor/allowed/broken/ok.go",
			want: false,
		},
		{
			name: "exact_file_ignore_beats_dir_negation",
			path: "vendor/allowed/bad.go",
			want: true,
		},
		{
			name: "dir_tie_fails_safe_to_ignored",
			path: "tie_dir/a.go",
			want: true,
		},
		{
			name: "file_tie_fails_safe_to_ignored",
			path: "tie_file.go",
			want: true,
		},
		{
			name: "negation_without_ignore",
			path: "only_negated/a.go",
			want: false,
		},
		{
			name: "unrelated_path",
			path: "other/a.go",
			want: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ignoreList.Contains(tc.path); got != tc.want {
				t.Errorf("Contains(%q) = %v, want %v", tc.path, got, tc.want)
			}
		})
	}
}

func TestIgnoreListZeroAndNil(t *testing.T) {
	var nilList *ignore.List
	if nilList.Contains("a/b.go") {
		t.Errorf("nil.Contains(%q) = true, want false", "a/b.go")
	}

	var l ignore.List
	l.Add("a/")
	l.Add("!a/ok/")
	l.Add("a/ok/bad.go")
	l.Add("!a/only_file.go")

	for path, want := range map[string]bool{
		"a/x.go":         true,
		"a/ok/x.go":      false,
		"a/ok/bad.go":    true,
		"a/only_file.go": false,
	} {
		if got := l.Contains(path); got != want {
			t.Errorf("Contains(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestIgnoreListJSONRoundTrip(t *testing.T) {
	var orig ignore.List
	orig.Add("vendor/")
	orig.Add("!vendor/allowed/")
	orig.Add("vendor/allowed/broken/")
	orig.Add("!vendor/allowed/broken/ok.go")
	orig.Add("vendor/allowed/bad.go")

	data, err := json.Marshal(&orig)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}

	var roundTripped ignore.List
	if err := json.Unmarshal(data, &roundTripped); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}

	for path, want := range map[string]bool{
		"vendor/other/a.go":           true,
		"vendor/allowed/a.go":         false,
		"vendor/allowed/broken/a.go":  true,
		"vendor/allowed/broken/ok.go": false,
		"vendor/allowed/bad.go":       true,
	} {
		if got := roundTripped.Contains(path); got != want {
			t.Errorf("roundTripped.Contains(%q) = %v, want %v", path, got, want)
		}
	}
}
