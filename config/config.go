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
		return config, fmt.Errorf("couldn't find config file at '%s'. %w", confFile, err)
	}
	if err != nil {
		return config, fmt.Errorf("could not read the '%s' config file. %w", confFile, err)
	}

	var cfg fileConfig

	decoder := json.NewDecoder(bytes.NewReader(confData))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&cfg); err != nil {
		return config, fmt.Errorf("invalid config file '%s'. %w", confFile, err)
	}

	config, err = cfg.toRaveConfig()
	if err != nil {
		return config, fmt.Errorf("couldn't parse config. %w", err)
	}

	return config, nil
}

// converts a fileConfig to a RaveConfig type
func (cfg *fileConfig) toRaveConfig() (RaveConfig, error) {

	var config RaveConfig
	var errs []error

	ignoreList := make(map[string]struct{})
	for _, extension := range cfg.Tidy.IgnoreList {
		extension, err := normalizeExtension(extension)
		if err != nil {
			errs = append(errs, fmt.Errorf("extension '%s' %w", extension, err))
			continue
		}
		ignoreList[extension] = struct{}{}
	}

	categories := make(map[string]string)
	for category, extensionList := range cfg.Tidy.Categories {

		err := checkCategoryName(category)
		if err != nil {
			errs = append(errs, fmt.Errorf("category name '%s' %w", category, err))
			// not continuing to catch possible extension errors of extensions under the category
		}

		for _, extension := range extensionList {
			extension, err = normalizeExtension(extension)
			if err != nil {
				errs = append(errs, fmt.Errorf("extension '%s' %w", extension, err))
				continue
			}
			if _, isIgnored := ignoreList[extension]; isIgnored {
				continue
			}
			if previous, exists := categories[extension]; exists && previous != category {
				errs = append(errs, fmt.Errorf("extension '%s' is listed under both '%s' and '%s'",
					extension, min(previous, category), max(previous, category)))
				continue
			}
			categories[extension] = category
		}
	}

	// is null if errs is empty(no errors happened)
	if err := errors.Join(errs...); err != nil {
		return config, err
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

// normalizes the extension, returns the extension and the error if invalid
func normalizeExtension(extension string) (ext string, err error) {
	ext = strings.ToLower(strings.TrimSpace(extension))

	if ext == "." {
		return ext, errors.New(`is not valid, use "" for files without an extension`)
	}

	if err = checkCharacters(ext); err != nil {
		return ext, err
	}

	if ext != "" && strings.Contains(ext[1:], ".") {
		return ext, errors.New("has more than one dot, only the last part is needed")
	}

	if extension != "" && strings.TrimSpace(extension) == "" {
		return extension, errors.New(`is blank, use "" for files without an extension`)
	}

	if ext != "" && !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}

	return ext, nil
}

// checks if the category name is a valid directory name
func checkCategoryName(name string) error {
	switch {
	case name == "" || name == "." || name == "..":
		return errors.New("can't be empty, '.' or '..'")
	case !utf8.ValidString(name):
		return errors.New("is not valid UTF-8")
	case len(name) > 255:
		return errors.New("is longer than 255 bytes")
	case name != strings.TrimSpace(name):
		return errors.New("has leading or trailing whitespace")
	case strings.HasSuffix(name, "."):
		return errors.New("can't end with a dot")
	}

	if err := checkCharacters(name); err != nil {
		return err
	}

	if isReservedName(name) {
		return errors.New("is a reserved device name on Windows")
	}

	return nil
}

func checkCharacters(name string) error {
	for _, r := range name {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(`\/:*?"<>|`, r) {
			return fmt.Errorf("can't contain the character %q", r)
		}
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
