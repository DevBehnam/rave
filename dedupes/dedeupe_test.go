package dedupes

import (
	"bytes"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/DevBehnam/rave/config"
)

type testFile struct {
	fileName  string
	character byte
	repeat    int
}

var testFiles = []testFile{
	{fileName: "log", repeat: 0},
	{fileName: "empty.txt", repeat: 0},
	{fileName: "file.md", character: 'A', repeat: 1100},

	{fileName: "sub-dir/log", character: 'B', repeat: 1100},
	{fileName: "sub-dir/empty.md", repeat: 0},
	{fileName: "sub-dir/something.txt", character: 'A', repeat: 1100},
	{fileName: "sub-dir/file 2.md", character: 'B', repeat: 1100},

	{fileName: "ignore/log", character: 'B', repeat: 1100},
	{fileName: "ignore/empty.txt", repeat: 0},
	{fileName: "ignore/file.md", character: 'A', repeat: 1100},
}

var noIgnore = config.DedupeConfig{
	IgnoreDirectories: map[string]struct{}{},
	IgnoreExtensions:  map[string]struct{}{},
}
var ignoreDirAndEmptyExt = config.DedupeConfig{
	IgnoreDirectories: map[string]struct{}{"ignore": {}},
	IgnoreExtensions:  map[string]struct{}{"": {}},
}
var ignoreMdFiles = config.DedupeConfig{
	IgnoreExtensions: map[string]struct{}{".md": {}},
}

func TestWalkDirectory(t *testing.T) {
	dir := t.TempDir()
	createTempFiles(t, dir)

	tests := []struct {
		name string
		conf config.DedupeConfig
		want map[string]int64
	}{
		{
			name: "no ignores",
			conf: noIgnore,
			want: map[string]int64{
				"log":                   0,
				"empty.txt":             0,
				"file.md":               1100,
				"sub-dir/log":           1100,
				"sub-dir/empty.md":      0,
				"sub-dir/something.txt": 1100,
				"sub-dir/file 2.md":     1100,
				"ignore/log":            1100,
				"ignore/empty.txt":      0,
				"ignore/file.md":        1100,
			},
		},
		{
			name: "ignores directory and extensionless files",
			conf: ignoreDirAndEmptyExt,
			want: map[string]int64{
				"empty.txt":             0,
				"file.md":               1100,
				"sub-dir/empty.md":      0,
				"sub-dir/something.txt": 1100,
				"sub-dir/file 2.md":     1100,
			},
		},
		{
			name: "ignores markdown files",
			conf: ignoreMdFiles,
			want: map[string]int64{
				"log":                   0,
				"empty.txt":             0,
				"sub-dir/log":           1100,
				"sub-dir/something.txt": 1100,
				"ignore/log":            1100,
				"ignore/empty.txt":      0,
			},
		},
		{
			name: "ignores files smaller than min size",
			conf: config.DedupeConfig{MinSize: 1101},
			want: map[string]int64{},
		},
		{
			name: "includes files with the same size as MinSize",
			conf: config.DedupeConfig{MinSize: 1100},
			want: map[string]int64{
				"file.md":               1100,
				"sub-dir/log":           1100,
				"sub-dir/something.txt": 1100,
				"sub-dir/file 2.md":     1100,
				"ignore/log":            1100,
				"ignore/file.md":        1100,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			files, errs := walkDirectory(dir, tc.conf)
			if len(errs) != 0 {
				t.Fatalf("walkDirectory returned errors: %v", errs)
			}

			result := make(map[string]int64, len(files))

			for _, file := range files {
				rel, err := filepath.Rel(dir, file.path)
				if err != nil {
					t.Fatalf("filepath.Rel(%q): %v", file.path, err)
				}

				result[filepath.ToSlash(rel)] = file.size
			}

			if !maps.Equal(result, tc.want) {
				t.Errorf("files mismatch:\n got:  %#v\n want: %#v", result, tc.want)
			}
		})
	}
}

func createTempFiles(t *testing.T, dir string) {
	t.Helper()

	for _, tf := range testFiles {
		create(t, filepath.Join(dir, tf.fileName), bytes.Repeat([]byte{tf.character}, tf.repeat))
	}
}

func create(t *testing.T, path string, data []byte) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}
