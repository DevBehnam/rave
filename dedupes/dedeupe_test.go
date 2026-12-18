package dedupes

import (
	"bytes"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/DevBehnam/rave/config"
)

type testFile struct {
	fileName  string
	character byte
	repeat    int
}

func TestScan(t *testing.T) {
	dir := t.TempDir()
	conf := config.DedupeConfig{
		IgnoreDirectories: map[string]struct{}{"ignore": {}},
		IgnoreExtensions:  map[string]struct{}{},
	}

	want := map[string][]file{
		"e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855": {
			{path: filepath.Join(dir, "log"), size: 0},
			{path: filepath.Join(dir, "empty.txt"), size: 0},
			{path: filepath.Join(dir, "sub-dir/empty.md"), size: 0},
		},

		"c6db02d024772e942ac6fb2a26e4cb6bba426c123f2ce22bda1bb8a362db1f14": {
			{path: filepath.Join(dir, "file.md"), size: 1100},
			{path: filepath.Join(dir, "sub-dir/something.txt"), size: 1100},
		},

		"7a00ed91f395312bcdce29081f1186e9bd3cf512ce6dbe38f13900f25e94a96a": {
			{path: filepath.Join(dir, "sub-dir/log"), size: 1100},
			{path: filepath.Join(dir, "sub-dir/file 2.md"), size: 1100},
		},
	}

	createTempFiles(t, dir)

	if result := scan(dir, conf); !maps.EqualFunc(result, want, equals) {
		t.Errorf("scan(conf: %+v):\ngot:%+v\nwant:%+v", conf, result, want)
	}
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
			conf: config.DedupeConfig{
				IgnoreDirectories: map[string]struct{}{},
				IgnoreExtensions:  map[string]struct{}{},
			},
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
			conf: config.DedupeConfig{
				IgnoreDirectories: map[string]struct{}{"ignore": {}},
				IgnoreExtensions:  map[string]struct{}{"": {}},
			},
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
			conf: config.DedupeConfig{
				IgnoreExtensions: map[string]struct{}{".md": {}},
			},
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

func TestHashFileError(t *testing.T) {
	notExists := file{path: "somewhere, I guess"}

	_, err := hashFile(notExists)

	if err == nil {
		t.Fatalf("hashFile(%+v) returned no error for a missing file", notExists)
	}
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("hashFile(%+v) returned %v, expected a fs.ErrNotExist error", notExists, err)
	}
}

func TestHashFile(t *testing.T) {
	testCases := []struct {
		name string
		tf   testFile
		want string
	}{
		{
			name: "can hash empty file",
			tf:   testFile{fileName: "log", repeat: 0},
			want: "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
		},
		{
			tf:   testFile{fileName: "file", character: 'A', repeat: 32},
			want: "22a48051594c1949deed7040850c1f0f8764537f5191be56732d16a54c1d8153",
		},
		{
			tf:   testFile{fileName: "file.md", character: 'B', repeat: 1024},
			want: "9b6ce55f379e9771551de6939556a7e6b949814ae27c2f5cfd5dbeb378ce7c2a",
		},
	}

	dir := t.TempDir()

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(dir, tc.tf.fileName)
			create(t, path, bytes.Repeat([]byte{tc.tf.character}, tc.tf.repeat))

			file := file{path: path}

			hash, err := hashFile(file)
			if err != nil {
				t.Errorf("hashFile(%+v) unexpected error: %v", file, err)
			}

			if hash != tc.want {
				t.Errorf("hashFile(%+v): gotHash:%q, want:%q", file, hash, tc.want)
			}
		})
	}
}

func createTempFiles(t *testing.T, dir string) {
	t.Helper()

	testFiles := []testFile{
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

func equals(a, b []file) bool {
	if len(a) != len(b) {
		return false
	}

	a = slices.Clone(a)
	b = slices.Clone(b)

	byPath := func(x, y file) int {
		return strings.Compare(x.path, y.path)
	}

	slices.SortFunc(a, byPath)
	slices.SortFunc(b, byPath)

	return slices.Equal(a, b)
}
