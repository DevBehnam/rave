package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const configFileName = "rave.json"

// tidy command config
type TidyConfig struct {
	// maps file extensions to category
	Categories map[string]string

	// faster lookup for ignored file extensions
	IgnoreList map[string]struct{}
}

// rave app config file
type RaveConfig struct {
	Tidy TidyConfig
}

type fileTidy struct {
	// maps category to list of extensions
	Categories map[string][]string `json:"categories"`

	// list of extensions to ignore
	IgnoreList []string `json:"ignore"`
}

type fileConfig struct {
	Tidy fileTidy `json:"tidy"`
}

// reads the app config file and returns it parsed
func Load() (config RaveConfig, err error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return config, err
	}

	confFile := filepath.Join(homeDir, ".config", configFileName)

	confData, err := os.ReadFile(confFile)
	if errors.Is(err, os.ErrNotExist) {
		return config, fmt.Errorf("couldn't find config file at '%s'. error: %w", confFile, err)
	}
	if err != nil {
		return config, fmt.Errorf("could not read the '%s' config file. error: %w", confFile, err)
	}

	var cfg fileConfig

	decoder := json.NewDecoder(bytes.NewReader(confData))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&cfg); err != nil {
		return config, fmt.Errorf("invalid config file '%s'. error: %w", confFile, err)
	}

	config, err = cfg.toRaveConfig()
	if err != nil {
		return config, fmt.Errorf("couldn't parse config. error: %w", err)
	}

	return config, nil
}

// converts a fileConfig to a RaveConfig type
func (cfg *fileConfig) toRaveConfig() (config RaveConfig, e error) {

	ignoreList := make(map[string]struct{})
	for _, extension := range cfg.Tidy.IgnoreList {
		extension = normalizeExtension(extension)
		ignoreList[extension] = struct{}{}
	}

	categories := make(map[string]string)
	for category, extensionList := range cfg.Tidy.Categories {

		err := checkCategoryName(category)
		if err != nil {
			return config, fmt.Errorf("category name '%s' %w", category, err)
		}

		for _, extension := range extensionList {
			extension = normalizeExtension(extension)
			if _, isIgnored := ignoreList[extension]; isIgnored {
				continue
			}
			if prevoius, exists := categories[extension]; exists && prevoius != category {
				return config, fmt.Errorf("extension '%s' is listed under both '%s' and '%s'", extension, prevoius, category)
			}
			categories[extension] = category
		}
	}

	tidy := TidyConfig{
		Categories: categories,
		IgnoreList: ignoreList,
	}

	config = RaveConfig{
		Tidy: tidy,
	}

	return config, nil
}

// turns the ext to lowercase
// adds a `.` prefix if ext doesn't start with one
func normalizeExtension(extension string) (ext string) {
	ext = strings.ToLower(strings.TrimSpace(extension))

	if ext != "" && !strings.HasPrefix(ext, ".") {
		ext = fmt.Sprintf(".%s", ext)
	}

	return ext
}

// checks if the category name is a valid directory name
func checkCategoryName(name string) error {
	switch {
	case name == "" || name == "." || name == "..":
		return errors.New("can't be empty, '.' or '..'")
	case !utf8.ValidString(name):
		return errors.New("is not valid UTF-8")
	case len(name) > 255:
		return errors.New("is longer than 255 characters")
	case name != strings.TrimSpace(name):
		return errors.New("has leading or trailing whitespace")
	case strings.HasSuffix(name, "."):
		return errors.New("can't end with a dot")
	}

	// ai code
	for _, r := range name {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(`\/:*?"<>|`, r) {
			return fmt.Errorf("can't contain the character %q", r)
		}
	}

	if isReservedName(name) {
		return errors.New("is a reserved device name on Windows.")
	}

	return nil
}

func isReservedName(name string) bool {
	// ai code
	base := name
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base = base[:i] // "nul.txt" is reserved too
	}
	base = strings.ToLower(base)

	switch base {
	case "con", "prn", "aux", "nul":
		return true
	}
	if len(base) == 4 && (strings.HasPrefix(base, "com") || strings.HasPrefix(base, "lpt")) {
		return base[3] >= '1' && base[3] <= '9'
	}
	return false
}
