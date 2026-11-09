package config

import (
	"bytes"
	"maps"
	"os"
	"path/filepath"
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

func TestToRaveConfig(t *testing.T) {
	cases := []struct {
		name    string
		input   fileConfig
		want    RaveConfig
		wantErr bool
	}{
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
			},

			wantErr: false,
		},

		{
			name: "rejects same extension in two categories",
			input: fileConfig{
				fileTidy{
					Categories: map[string][]string{
						"Program": {".exe", ".msi"},
						"Archive": {".rar", ".zip", ".7z", ".gz"},
						"Game":    {".rar"},
					},
				},
			},
			want:    RaveConfig{},
			wantErr: true,
		},

		{
			name: "rejects invalid category name",
			input: fileConfig{
				fileTidy{
					Categories: map[string][]string{
						"Program?": {},
					},
				},
			},
			want:    RaveConfig{},
			wantErr: true,
		},

		{
			name: "rejects invalid extension",
			input: fileConfig{
				fileTidy{
					Categories: map[string][]string{
						"Program": {".some:thing"},
					},
				},
			},
			want:    RaveConfig{},
			wantErr: true,
		},
	}

	for _, tc := range cases {
		res, err := tc.input.toRaveConfig()

		if err == nil && tc.wantErr {
			// no error, wanted error
			t.Errorf("expected error on toRaveConfig(%v) = %v, got none", tc.input, res)
		} else if err == nil &&
			!(maps.Equal(res.Tidy.Categories, tc.want.Tidy.Categories) && maps.Equal(res.Tidy.IgnoreList, tc.want.Tidy.IgnoreList)) {
			// no error, didn't want one, but result different
			t.Errorf("toRaveConfig(%q) = %q, want %q", tc.input, res, tc.want)
		}

		if err != nil && !tc.wantErr {
			// got error, didn't want one
			t.Errorf("toRaveConfig(%q) error: %v", tc.input, err)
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
			t.Errorf("expected error on normalizeExtension(%q) = %q, got none", tc.input, res)
		} else if err == nil && res != tc.want {
			// no error, didn't want one, but result different
			t.Errorf("normalizeExtension(%q) = %q, want %q", tc.input, res, tc.want)
		}

		if err != nil && !tc.wantErr {
			// got error, didn't want one
			t.Errorf("normalizeExtension(%q) error: %v", tc.input, err)
		}
	}
}

func TestCheckCategoryName(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{"rejects empty", "", "", true},
		{"rejects dot", ".", "", true},
		{"rejects dots", "..", "", true},
		{"rejects dots", "...", "", true},
		{"rejects trailing dot", "something.", "", true},
		{"rejects leading whitespace", "\tsomething", "", true},
		{"rejects trailing whitespace", "something\t", "", true},
		{"rejects forbidden characters", ".some:thing", "", true},
		{"rejects forbidden characters", ".something/else", "", true},
		{"rejects windows reserved name", "NUL", "", true},
		{"rejects windows reserved name", "COM1", "", true},
		{"rejects windows reserved name", "aux", "", true},
	}

	for _, tc := range cases {
		err := checkCategoryName(tc.input)

		if err == nil && tc.wantErr {
			// no error, wanted error
			t.Errorf("expected error on checkCategoryName(%q), got none", tc.input)
		}
		if err != nil && !tc.wantErr {
			// got error, didn't want one
			t.Errorf("unexpected error on checkCategoryName(%q): %v", tc.input, err)
		}
	}
}

func TestCreateConfig(t *testing.T) {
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

	os.Remove(tempFile)
	trash := bytes.Clone(defaultConfig)
	trash = append(trash, defaultConfig...)
	os.WriteFile(tempFile, trash, 0o644)

	createConfig(tempFile, true)

	readFile, err := os.ReadFile(tempFile)

	if err != nil {
		t.Fatalf("couldn't read the config file %q. %v", tempFile, err)
	}

	if !bytes.Equal(readFile, defaultConfig) {
		t.Errorf("the read file is not the same as the default config")
	}
}
