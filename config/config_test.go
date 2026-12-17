package config

import (
	"bytes"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultConfigIsValid(t *testing.T) {
	cfg, err := parse(defaultConfig)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if _, err := cfg.toRaveConfig(); err != nil {
		t.Fatalf("toRaveConfig: %v", err)
	}
}

func TestParseRejectsUnknownKeys(t *testing.T) {
	_, err := parse([]byte(`{"tidy": {"catagories": {}}}`)) //intentional misspell
	if err == nil {
		t.Error("expected an error for the misspelled key, got none")
	}
}

func TestParseRejectsInvalidJSON(t *testing.T) {
	_, err := parse([]byte(`{"tidy": `))
	if err == nil {
		t.Error("expected an error for invalid JSON, got none")
	}
}

func TestToRaveConfig(t *testing.T) {
	cases := []struct {
		name       string
		input      fileConfig
		want       RaveConfig
		wantErr    bool
		errContain string
	}{
		{
			name:       "accepts empty config",
			input:      fileConfig{},
			want:       RaveConfig{},
			wantErr:    false,
			errContain: "",
		},
		{
			name: "accepts valid config",

			input: fileConfig{
				fileTidy{
					Categories: map[string][]string{
						"Program": {".exe", ".msi", ".exe"},
						"Archive": {".rar", ".zip", ".7z", ".gz"},
					},
					IgnoreList: []string{".gz"},
				},
				fileDedupe{
					IgnoreDirectories: []string{".git"},
					IgnoreExtensions:  []string{""},
				},
			},

			want: RaveConfig{
				TidyConfig{
					Categories: map[string]string{
						".exe": "Program",
						".msi": "Program",
						".rar": "Archive",
						".zip": "Archive",
						".7z":  "Archive",
					},
					IgnoreList: map[string]struct{}{
						".gz": {},
					},
				},
				DedupeConfig{
					IgnoreDirectories: map[string]struct{}{".git": struct{}{}},
					IgnoreExtensions:  map[string]struct{}{"": struct{}{}},
				},
			},

			wantErr:    false,
			errContain: "",
		},

		{
			name: "rejects same extension in two categories in tidy",
			input: fileConfig{
				fileTidy{
					Categories: map[string][]string{
						"Program": {".exe", ".msi"},
						"Archive": {".rar", ".zip", ".7z", ".gz"},
						"Game":    {".rar"},
					},
				},
				fileDedupe{},
			},
			want:       RaveConfig{},
			wantErr:    true,
			errContain: ".rar",
		},

		{
			name: "rejects invalid category name in tidy",
			input: fileConfig{
				fileTidy{
					Categories: map[string][]string{
						"Program?": {},
					},
				},
				fileDedupe{},
			},
			want:       RaveConfig{},
			wantErr:    true,
			errContain: "Program?",
		},

		{
			name: "rejects invalid extension in tidy category",
			input: fileConfig{
				fileTidy{
					Categories: map[string][]string{
						"Program": {".some:thing"},
					},
				},
				fileDedupe{},
			},
			want:       RaveConfig{},
			wantErr:    true,
			errContain: ".some:thing",
		},

		{
			name: "rejects invalid extension in tidy ignore",
			input: fileConfig{
				fileTidy{
					IgnoreList: []string{".some:thing"},
				},
				fileDedupe{},
			},
			want:       RaveConfig{},
			wantErr:    true,
			errContain: ".some:thing",
		},

		{
			name: "rejects invalid extension in dedupe",
			input: fileConfig{
				fileTidy{},
				fileDedupe{
					IgnoreExtensions: []string{".some:thing"},
				},
			},
			want:       RaveConfig{},
			wantErr:    true,
			errContain: ".some:thing",
		},
	}

	for _, tc := range cases {
		res, err := tc.input.toRaveConfig()

		if err == nil && tc.wantErr {
			// no error, wanted error
			t.Errorf("%s: expected error on toRaveConfig(%v) = %v, got none", tc.name, tc.input, res)
		} else if err == nil &&
			!(maps.Equal(res.Tidy.Categories, tc.want.Tidy.Categories) && maps.Equal(res.Tidy.IgnoreList, tc.want.Tidy.IgnoreList)) {
			// no error, didn't want one, but result different
			t.Errorf("%s: toRaveConfig(%+v) = %+v, want %+v", tc.name, tc.input, res, tc.want)
		}

		if err != nil && !tc.wantErr {
			// got error, didn't want one
			t.Errorf("%s: toRaveConfig(%+v) error: %v", tc.name, tc.input, err)
		}

		if err != nil && !strings.Contains(err.Error(), tc.errContain) {
			t.Errorf("%s: error %q doesn't mention %q", tc.name, err, tc.errContain)
		}
	}

}

func TestNormalizeExtension(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{"accepts empty", "", "", false},
		{"rejects whitespace", "\t", "", true},
		{"handles dot missing", "png", ".png", false},
		{"handles alt. casing", ".PNG", ".png", false},
		{"handles missing dot, alt. case and whitespace", "\tPnG ", ".png", false},
		{"rejects dot only", ".", "", true},
		{"rejects dot only (two dots)", "..", "", true},
		{"rejects two part", ".tar.gz", "", true},
		{"rejects two part missing dot", "tar.gz", "", true},
		{"rejects forbidden characters", ".some:thing", "", true},
		{"rejects forbidden characters", ".something/else", "", true},
		{"rejects control characters", ".like\x00b", "", true},
		{"accepts non ascii", ".💻", ".💻", false},
		{"accepts non ascii combined", "💻\t", ".💻", false},
	}

	for _, tc := range cases {
		res, err := normalizeExtension(tc.input)

		if err == nil && tc.wantErr {
			// no error, wanted error
			t.Errorf("%s: expected error on normalizeExtension(%q) = %q, got none", tc.name, tc.input, res)
		} else if err == nil && res != tc.want {
			// no error, didn't want one, but result different
			t.Errorf("%s: normalizeExtension(%q) = %q, want %q", tc.name, tc.input, res, tc.want)
		}

		if err != nil && !tc.wantErr {
			// got error, didn't want one
			t.Errorf("%s: normalizeExtension(%q) error: %v", tc.name, tc.input, err)
		}
	}
}

func TestCheckCategoryName(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{"accepts valid input", "Pictures", false},
		{"accepts valid input", "My Music", false},
		{"accepts valid input", "New Folder 2", false},
		{"accepts valid non ascii", "résumé", false},
		{"accepts max", strings.Repeat("a", 255), false},
		{"rejects more than max", strings.Repeat("a", 256), true},
		{"rejects empty", "", true},
		{"rejects dot", ".", true},
		{"rejects dots", "..", true},
		{"rejects dots", "...", true},
		{"rejects trailing dot", "something.", true},
		{"rejects leading whitespace", "\tsomething", true},
		{"rejects trailing whitespace", "something\t", true},
		{"rejects invalid UTF-8", ".some\xffthing", true},
		{"rejects windows reserved name", "NUL", true},
		{"rejects windows reserved name", "COM1", true},
		{"rejects windows reserved name", "aux", true},
		{"accept this name", "console", false},
		{"accept this name", "auxiliary", false},
		{"accept this name", "com10", false},
	}

	for _, tc := range cases {
		err := checkCategoryName(tc.input)

		if err == nil && tc.wantErr {
			// no error, wanted error
			t.Errorf("%s: expected error on checkCategoryName(%q), got none", tc.name, tc.input)
		}
		if err != nil && !tc.wantErr {
			// got error, didn't want one
			t.Errorf("%s: unexpected error on checkCategoryName(%q): %v", tc.name, tc.input, err)
		}
	}
}

func TestCheckCategoryNameForbiddenCharacters(t *testing.T) {
	for _, c := range `\/:*?"<>|` {
		name := "a" + string(c) + "b"
		if err := checkCategoryName(name); err == nil {
			t.Errorf("checkCategoryName(%q) accepted the character %q", name, c)
		}
	}
}

func TestCreateConfigCreatesParent(t *testing.T) {
	temp := t.TempDir()
	tempFile := filepath.Join(temp, "sub-dir", configFileName)

	err := createConfig(tempFile, false)
	if err != nil {
		t.Error(err)
	}
}

func TestCreateConfigCreateCommand(t *testing.T) {
	temp := t.TempDir()
	tempFile := filepath.Join(temp, configFileName)

	err := createConfig(tempFile, false)

	if err != nil {
		t.Fatalf("couldn't create the config file at %q. %v", tempFile, err)
	}

	err = createConfig(tempFile, false)
	if err == nil {
		t.Errorf("expected error when attempting to create config with file existing and without replace flag.")
	}

	readFile, err := os.ReadFile(tempFile)

	if err != nil {
		t.Fatalf("couldn't read the config file %q. %v", tempFile, err)
	}

	if !bytes.Equal(readFile, defaultConfig) {
		t.Errorf("the read file is not the same as the default config")
	}
}

func TestCreateConfigReplaceCommand(t *testing.T) {
	temp := t.TempDir()
	tempFile := filepath.Join(temp, configFileName)

	trash := bytes.Repeat([]byte("xX"), len(defaultConfig)*2)
	err := os.WriteFile(tempFile, trash, 0o644)
	if err != nil {
		t.Fatalf("couldn't write to config. %v", err)
	}

	err = createConfig(tempFile, true)
	if err != nil {
		t.Fatalf("couldn't replace the default config. %v", err)
	}

	readFile, err := os.ReadFile(tempFile)

	if err != nil {
		t.Fatalf("couldn't read the config file %q. %v", tempFile, err)
	}

	if !bytes.Equal(readFile, defaultConfig) {
		t.Errorf("the read file is not the same as the default config")
	}
}
