package tidy

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/DevBehnam/rave/config"
)

func (dec decision) String() string {
	switch dec {
	case move:
		return "move"
	case ignore:
		return "ignore"
	case unknown:
		return "unknown"
	default:
		return fmt.Sprintf("%d", dec)
	}
}

func TestOrganizeMovesFiles(t *testing.T) {
	dir := t.TempDir()
	var cfg = config.TidyConfig{
		Categories: map[string]string{".png": "Pictures", ".mp3": "Music"},
		IgnoreList: map[string]struct{}{".part": {}},
	}

	tempFiles := []string{"pic.png", "music.mp3", "download.part", "something.else"}
	for _, f := range tempFiles {
		touch(t, filepath.Join(dir, f))
	}

	res, err := organize(cfg, dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Ignored != 1 {
		t.Errorf("expected %d ignored files, got %d", 1, res.Ignored)
	}
	if len(res.Moves) != 2 {
		t.Errorf("expected %d moved files, got %d", 2, len(res.Moves))
	}
	if res.Unknown != 1 {
		t.Errorf("expected %d unknown files, got %d", 1, res.Unknown)
	}

	expected := []string{"Music/", "Music/music.mp3", "Pictures/", "Pictures/pic.png", "download.part", "something.else"}
	if after := snapshot(t, dir); !snapshotsEqual(t, expected, after) {
		t.Errorf("organize result %v differs from expected %v", after, expected)
	}
}

func TestOrganizeDryRunDoesNotMakeChanges(t *testing.T) {
	dir := t.TempDir()
	var cfg = config.TidyConfig{
		Categories: map[string]string{".png": "Pictures", ".mp3": "Music"},
		IgnoreList: map[string]struct{}{".part": {}},
	}

	tempFiles := []string{"pic.png", "music.mp3", "download.part", "something.else"}
	for _, f := range tempFiles {
		touch(t, filepath.Join(dir, f))
	}

	before := snapshot(t, dir)

	res, err := organize(cfg, dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if res.Ignored != 1 {
		t.Errorf("expected %d ignored files, got %d", 1, res.Ignored)
	}
	if len(res.Moves) != 2 {
		t.Errorf("expected %d moved files, got %d", 2, len(res.Moves))
	}
	if res.Unknown != 1 {
		t.Errorf("expected %d unknown files, got %d", 1, res.Unknown)
	}

	if after := snapshot(t, dir); !slices.Equal(before, after) {
		t.Errorf("dry run changed the folder\nbefore: %v\nafter:  %v", before, after)
	}
}

func TestOrganizeSkipsSubfolders(t *testing.T) {
	cfg := config.TidyConfig{
		Categories: map[string]string{".png": "Pictures", ".mp3": "Music"},
	}

	dir := t.TempDir()
	touch(t, filepath.Join(dir, "real.png"))
	touch(t, filepath.Join(dir, "stuff.png", "inner.png"))
	touch(t, filepath.Join(dir, "other", "deep.mp3"))

	res, err := organize(cfg, dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Errors) != 0 {
		t.Fatalf("unexpected errors: %+v", res.Errors)
	}

	if len(res.Moves) != 1 || res.Moves[0].Source != filepath.Join(dir, "real.png") {
		t.Errorf("expected only real.png to move, got %+v", res.Moves)
	}
	if res.Ignored != 0 || res.Unknown != 0 {
		t.Errorf("folders shouldn't be counted: ignored=%d, unknown=%d", res.Ignored, res.Unknown)
	}

	want := []string{"Pictures/", "Pictures/real.png", "stuff.png/", "stuff.png/inner.png", "other/", "other/deep.mp3"}
	got := snapshot(t, dir)
	if !snapshotsEqual(t, want, got) {
		t.Errorf("folder contents differ\n got: %v\nwant: %v", got, want)
	}
}

func TestOrganizeDryRunPredictsChangesAccurately(t *testing.T) {
	dir := t.TempDir()
	var cfg = config.TidyConfig{
		Categories: map[string]string{".png": "Pictures", ".mp3": "Music"},
		IgnoreList: map[string]struct{}{".part": {}},
	}

	touch(t, filepath.Join(dir, "pic.png"))
	touch(t, filepath.Join(dir, "pic (1).png"))
	touch(t, filepath.Join(dir, "Pictures", "pic.png"))

	tempFiles := []string{"pic.png", "music.mp3", "download.part", "something.else"}
	for _, f := range tempFiles {
		touch(t, filepath.Join(dir, f))
	}

	dryRes, err := organize(cfg, dir, true)
	if err != nil {
		t.Fatal(err)
	}

	res, err := organize(cfg, dir, false)
	if err != nil {
		t.Fatal(err)
	}

	if l := len(res.Moves); l != 3 {
		t.Fatalf("expected 3 moves, got (): %v", res.Moves)
	}
	if want := filepath.Join(dir, "Pictures", "pic (2).png"); res.Moves[2].Destination != want {
		t.Errorf("expected pic.png to write to '%s', but wrote to '%s'", want, res.Moves[2].Destination)
	}

	if !slices.Equal(dryRes.Moves, res.Moves) {
		t.Errorf("predicted moves %v, actual moves %v", dryRes.Moves, res.Moves)
	}
}

func TestOrganizeCategoryDirectoryError(t *testing.T) {
	dir := t.TempDir()
	var cfg = config.TidyConfig{
		Categories: map[string]string{".png": "Pictures", ".jpg": "Pictures", ".mp3": "Music"},
		IgnoreList: map[string]struct{}{".part": {}},
	}

	tempFiles := []string{"Pictures", "pic.jpg", "pic.png", "music.mp3"}
	for _, f := range tempFiles {
		touch(t, filepath.Join(dir, f))
	}

	res, err := organize(cfg, dir, false)
	if err != nil {
		t.Fatalf("unexpected error running organize: %v", err)
	}

	if l := len(res.Moves); l != 1 {
		t.Errorf("expected 1 moved file, got (%d): %v", l, res.Moves)
	}
	if l := len(res.Errors); l != 2 {
		t.Errorf("expected 2 errors, got (%d): %v", l, res.Errors)
	}
	if res.Unknown != 1 {
		t.Errorf("expected 1 unknown file, got %d", res.Unknown)
	}

	expected := []string{"Music/", "Music/music.mp3", "Pictures", "pic.jpg", "pic.png"}
	if got := snapshot(t, dir); !snapshotsEqual(t, expected, got) {
		t.Errorf("expected organize result %v, got %v", expected, got)
	}
}

func TestOrganizeWithInvalidDirectory(t *testing.T) {
	tempDir := t.TempDir()
	var cfg = config.TidyConfig{
		Categories: map[string]string{".png": "Pictures", ".jpg": "Pictures", ".mp3": "Music"},
		IgnoreList: map[string]struct{}{".part": {}},
	}

	notExists := filepath.Join(tempDir, "Not Created")
	if _, err := organize(cfg, notExists, false); err == nil {
		t.Errorf("expected error when calling organize with none-existing dir")
	}

	file := filepath.Join(tempDir, "pic.png")
	touch(t, file)
	if _, err := organize(cfg, file, false); err == nil {
		t.Errorf("expected error when calling organize with file as dir")
	}
}

func TestOrganizeRanTwice(t *testing.T) {
	dir := t.TempDir()
	var cfg = config.TidyConfig{
		Categories: map[string]string{".png": "Pictures", ".mp3": "Music"},
		IgnoreList: map[string]struct{}{".part": {}},
	}

	tempFiles := []string{"pic.png", "music.mp3", "download.part", "something.else"}
	for _, f := range tempFiles {
		touch(t, filepath.Join(dir, f))
	}

	_, err := organize(cfg, dir, false)
	if err != nil {
		t.Fatal(err)
	}

	res, err := organize(cfg, dir, false)
	if err != nil {
		t.Fatal(err)
	}

	if l := len(res.Moves); l != 0 {
		t.Errorf("expected no moves on the second run, but got %d", l)
	}
}

func TestDecide(t *testing.T) {
	cfg := config.TidyConfig{
		Categories: map[string]string{".exe": "Program", ".gz": "Archive", ".png": "Pictures"},
		IgnoreList: map[string]struct{}{"": {}, ".part": {}, ".png": {}},
	}

	tests := []struct {
		name string
		file string
		cat  string
		dec  decision
	}{
		{"matches category", "app.exe", "Program", move},
		{"uppercase extension", "APP.EXE", "Program", move},
		{"multi-dot uses the last part", "a.tar.gz", "Archive", move},
		{"ignored extension", "download.part", "", ignore},
		{"ignore wins over category", "pic.png", "", ignore},
		{"unknown extension", "something.else", "", unknown},
		{"ignored no extension", "log", "", ignore},
	}

	for _, tc := range tests {
		cat, dec := decide(tc.file, cfg)
		if cat != tc.cat {
			t.Errorf("%s: expected category %q, got %q", tc.name, tc.cat, cat)
		}
		if dec != tc.dec {
			t.Errorf("%s: expected decision %q, got %q", tc.name, tc.dec, dec)
		}
	}
}

func TestGetCatDir(t *testing.T) {
	temp := t.TempDir()
	newCat := "Program"
	existingCat := "Archive"
	fileName := "Log"

	newDir := filepath.Join(temp, newCat)
	existingDir := filepath.Join(temp, existingCat)
	fileNameAsDir := filepath.Join(temp, fileName)

	if err := os.Mkdir(existingDir, 0o755); err != nil {
		t.Fatalf("couldn't make dir %q", existingDir)
	}

	touch(t, fileNameAsDir)

	res, err := getCatDir(temp, newCat, true)
	if err != nil {
		t.Errorf("unexpected error %v", err)
	}
	if res != newDir {
		t.Errorf("expected %q, got %q", newDir, res)
	}
	_, err = os.Stat(res)
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("running getCatDir with dry flag shouldn't create the folder!")
	}

	res, err = getCatDir(temp, newCat, false)
	if err != nil {
		t.Errorf("unexpected error %v", err)
	}
	if res != newDir {
		t.Errorf("expected %q, got %q", newDir, res)
	}

	_, err = os.Stat(res)
	if err != nil {
		t.Errorf("running getCatDir should create the folder!")
	}

	res, err = getCatDir(temp, existingCat, false)
	if err != nil {
		t.Errorf("unexpected error %v", err)
	}
	if res != existingDir {
		t.Errorf("expected %q, got %q", existingDir, res)
	}

	_, err = getCatDir(temp, fileName, false)
	if err == nil {
		t.Errorf("expected error while creating a directory with the same name of an existing file.")
	}
}

func TestGetNewFilePath(t *testing.T) {
	tests := []struct {
		name     string
		onDisk   []string
		reserved []string
		input    string
		want     string
	}{
		{"free name", nil, nil, "a.png", "a.png"},
		{"exists on disk", []string{"a.png"}, nil, "a.png", "a (1).png"},
		{"skips taken numbers", []string{"a.png", "a (1).png"}, nil, "a.png", "a (2).png"},
		{"fills a gap", []string{"a.png", "a (2).png"}, nil, "a.png", "a (1).png"},
		{"reserved only", nil, []string{"a.png"}, "a.png", "a (1).png"},
		{"disk and reserved mixed", []string{"a.png"}, []string{"a (1).png"}, "a.png", "a (2).png"},
		{"no extension", []string{"log"}, nil, "log", "log (1)"},
		{"uppercase extension kept", []string{"PHOTO.JPG"}, nil, "PHOTO.JPG", "PHOTO (1).JPG"},
		{"multi-dot name", []string{"a.tar.gz"}, nil, "a.tar.gz", "a.tar (1).gz"},
		{"extension-only name", []string{".env"}, nil, ".env", "(1).env"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()

			for _, file := range tc.onDisk {
				touch(t, filepath.Join(dir, file))
			}

			reserved := make(map[string]struct{})
			for _, file := range tc.reserved {
				reserved[filepath.Join(dir, file)] = struct{}{}
			}

			res, err := getNewFilePath(dir, tc.input, reserved)
			if err != nil {
				t.Fatal(err)
			}
			if expected := filepath.Join(dir, tc.want); res != expected {
				t.Errorf("expected %s, got %s", expected, res)
			}
		})
	}
}

func touch(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

// ai func
func snapshot(t *testing.T, dir string) []string {
	t.Helper()
	var output []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == dir {
			return nil
		}
		rel, _ := filepath.Rel(dir, path)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			rel += "/"
		}
		output = append(output, rel)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return output
}

func snapshotsEqual(t *testing.T, want, got []string) bool {
	t.Helper()
	w, g := slices.Clone(want), slices.Clone(got)
	slices.Sort(w)
	slices.Sort(g)
	return slices.Equal(w, g)
}
