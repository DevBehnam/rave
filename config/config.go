package config

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"
)

//go:embed default.json
var defaultConfig []byte

const configFileName = "rave.json"

// tidy command config
type TidyConfig struct {
	// maps file extensions to category
	Categories map[string]string

	// faster lookup for ignored file extensions
	IgnoreList map[string]struct{}
}

type DedupeConfig struct {
	IgnoreDirectories map[string]struct{}
	IgnoreExtensions  map[string]struct{}
	MinSize           int64
}

// rave app config file
type RaveConfig struct {
	Tidy   TidyConfig
	Dedupe DedupeConfig
}

type fileTidy struct {
	// maps category to list of extensions
	Categories map[string][]string `json:"categories"`

	// list of extensions to ignore
	IgnoreList []string `json:"ignore"`
}

type fileDedupe struct {
	IgnoreDirectories []string `json:"ignore_directories"`
	IgnoreExtensions  []string `json:"ignore_extensions"`
	MinSize           int64    `json:"min_size"`
}

type fileConfig struct {
	Tidy   fileTidy   `json:"tidy"`
	Dedupe fileDedupe `json:"dedupe"`
}

func Run(args []string) error {
	var create bool
	var replace bool
	var open bool
	var reveal bool

	fs := flag.NewFlagSet("config", flag.ExitOnError)

	fs.BoolVar(&create, "create", false, "create the app config file.")
	fs.BoolVar(&replace, "replace", false, "replace the existing config file with the default.")
	fs.BoolVar(&open, "open", false, "open the config file.")
	fs.BoolVar(&reveal, "reveal", false, "reveal the config file in file explorer.")

	fs.Parse(args)

	if !(create || replace || open || reveal) {
		fs.Usage()
		return nil
	}

	confPath, err := getConfigFilePath()
	if err != nil {
		return fmt.Errorf("problem getting the config path: %w", err)
	}

	if create || replace {
		err := createConfig(confPath, replace)
		if err != nil {
			return fmt.Errorf("couldn't create the config. %w", err)
		}
	}
	if reveal {
		err := revealConfig(confPath)
		if err != nil {
			return fmt.Errorf("couldn't reveal the config '%s'. %w", confPath, err)
		}
	}
	if open {
		err := openConfig(confPath)
		if err != nil {
			return fmt.Errorf("couldn't open the config '%s'. %w", confPath, err)
		}
	}

	return nil
}

// reads the app config file and returns it parsed
func Load() (config RaveConfig, err error) {
	confFile, err := getConfigFilePath()
	if err != nil {
		return config, err
	}

	confData, err := os.ReadFile(confFile)
	if errors.Is(err, os.ErrNotExist) {
		return config, fmt.Errorf("couldn't find config file at '%s': %w\nuse `rave config -create` to create the default config", confFile, err)
	}
	if err != nil {
		return config, fmt.Errorf("could not read the '%s' config file. %w", confFile, err)
	}

	cfg, err := parse(confData)
	if err != nil {
		return config, fmt.Errorf("invalid config file '%s'. %w", confFile, err)
	}

	config, err = cfg.toRaveConfig()
	if err != nil {
		return config, fmt.Errorf("couldn't parse config. %w", err)
	}

	return config, nil
}

// get the path of the config file
func getConfigFilePath() (string, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(homeDir, ".config", configFileName), nil
}

// parse the json data
func parse(data []byte) (fileConfig, error) {
	var cfg fileConfig

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&cfg)

	if err != nil {
		return cfg, fmt.Errorf("invalid json: %w", err)
	}

	return cfg, nil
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

	ignoreDirectories := make(map[string]struct{})
	for _, dir := range cfg.Dedupe.IgnoreDirectories {
		ignoreDirectories[dir] = struct{}{}
	}

	ignoreExtensions := make(map[string]struct{})
	for _, extension := range cfg.Dedupe.IgnoreExtensions {
		ex, err := normalizeExtension(extension)

		if err != nil {
			errs = append(errs, fmt.Errorf("extension '%s' %w", extension, err))
			continue
		}

		ignoreExtensions[ex] = struct{}{}
	}

	// is null if errs is empty(no errors happened)
	if err := errors.Join(errs...); err != nil {
		return config, err
	}

	config = RaveConfig{
		Tidy: TidyConfig{
			Categories: categories,
			IgnoreList: ignoreList,
		},

		Dedupe: DedupeConfig{
			IgnoreDirectories: ignoreDirectories,
			IgnoreExtensions:  ignoreExtensions,
			MinSize:           cfg.Dedupe.MinSize,
		},
	}

	return config, nil
}

// normalizes the extension, returns the extension and the error if invalid
func normalizeExtension(extension string) (ext string, err error) {
	ext = strings.ToLower(strings.TrimSpace(extension))

	if ext != "" && !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}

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

	return ext, nil
}

// checks if the category name is a valid directory name
func checkCategoryName(name string) error {
	switch {
	case name == "" || strings.Trim(name, ".") == "":
		return errors.New("can't be empty, or contain dot only")
	case strings.HasSuffix(name, "."):
		return errors.New("can't end with a dot")
	case !utf8.ValidString(name):
		return errors.New("is not valid UTF-8")
	case len(name) > 255:
		return errors.New("is longer than 255 bytes")
	case name != strings.TrimSpace(name):
		return errors.New("has leading or trailing whitespace")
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

// creates the default config file
func createConfig(path string, replace bool) error {
	cfg, err := parse(defaultConfig)
	if err != nil {
		return fmt.Errorf("something is wrong with the default config: %w", err)
	}

	if _, err := cfg.toRaveConfig(); err != nil {
		return fmt.Errorf("couldn't parse default config: %w", err)
	}

	// make sure the .conf dir exists
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("couldn't create the config directory: %w", err)
	}

	// write only, create, error if exists
	flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	if replace {
		// write only, create
		flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	}

	file, err := os.OpenFile(path, flags, 0o644)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("'%s' config file already exists. use -replace to override", path)
		}

		return err
	}

	_, err = file.Write(defaultConfig)

	if cerr := file.Close(); cerr != nil {
		err = errors.Join(err, cerr)
	}

	return err
}

// reveals the config file in file explorer
func revealConfig(path string) error {
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("config file not found: %w", err)
	}

	var cmd *exec.Cmd

	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer.exe", "/select,", path)
	case "darwin":
		cmd = exec.Command("open", "-R", path)
	default:
		cmd = exec.Command("xdg-open", filepath.Dir(path))
	}

	return cmd.Start()
}

// opens the config file in os
func openConfig(path string) error {
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("config file not found: %w", err)
	}

	var cmd *exec.Cmd

	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", path)
	case "darwin":
		cmd = exec.Command("open", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}

	return cmd.Start()
}
