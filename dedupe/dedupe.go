package dedupe

import (
	"crypto/sha256"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"charm.land/huh/v2"
	"github.com/DevBehnam/rave/config"
)

type file struct {
	path string
	size int64
}

type fileError struct {
	fileName string
	err      error
}

func Run(conf config.DedupeConfig, args []string) {
	fs := flag.NewFlagSet("dedupe", flag.ExitOnError)

	var directory string
	var minSize int64

	fs.StringVar(&directory, "dir", "", "directory to scan for duplicate files")
	fs.Int64Var(&minSize, "min", conf.MinSize, "minimum file size to include, in bytes (overrides minSize in config)")

	fs.Parse(args)

	if directory == "" {
		fmt.Fprintln(os.Stderr, "missing required flag: -dir")
		fs.Usage()
		return
	}

	conf.MinSize = minSize

	duplicates := scan(directory, conf)

	if len(duplicates) < 1 {
		fmt.Println("No duplicates found")
		return
	}

	choose(duplicates, directory)
}

func choose(duplicates map[string][]file, root string) {
	if len(duplicates) < 1 {
		return
	}

	fields := make([]huh.Field, len(duplicates)+1)
	selected := make([][]string, len(duplicates))
	confirm := false

	index := 0
	for _, files := range duplicates {
		options := make([]huh.Option[string], len(files))

		for i, file := range files {
			rel, err := filepath.Rel(root, file.path)
			if err != nil {
				rel = file.path
			}

			options[i] = huh.NewOption(filepath.ToSlash(rel), file.path)
		}

		field := huh.NewMultiSelect[string]().Options(options...).Title(fmt.Sprintf("%v each", formatFileSize(files[0].size))).Value(&selected[index]).Height(min(len(options)+1, 20))
		fields[index] = field
		index += 1
	}

	fields[len(fields)-1] = huh.NewConfirm().Title("Delete all the selected files?").Affirmative("Yes!").Negative("No.").Value(&confirm)

	form := huh.NewForm(huh.NewGroup(fields...).Title("Select files to delete")).WithTheme(huh.ThemeFunc(huh.ThemeCatppuccin))

	err := form.Run()
	if err != nil {
		fmt.Fprintf(os.Stderr, "unexpected error: %v", err)
	}

	if !confirm {
		return
	}

	for _, list := range selected {
		for _, path := range list {
			os.Remove(path)
		}
	}
}

// scan returns duplicate files from directory and its subdirectories, grouped by hash.
func scan(directory string, conf config.DedupeConfig) map[string][]file {
	filesBySize := make(map[int64][]file)

	files, _ := walkDirectory(directory, conf)
	for _, file := range files {
		filesBySize[file.size] = append(filesBySize[file.size], file)
	}

	duplicates := make(map[string][]file)

	for _, files := range filesBySize {
		if len(files) < 2 {
			continue
		}

		filesByHash := byHash(filesBySize, 16384)

		if len(filesByHash) > 0 {
			filesByHash = byHash(filesByHash, 0)
		}

		maps.Copy(duplicates, filesByHash)
	}

	return duplicates
}

// walkDirectory returns regular files and errors found while walking the given directory.
func walkDirectory(directory string, conf config.DedupeConfig) (files []file, errs []fileError) {
	filepath.WalkDir(directory, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			errs = append(errs, fileError{path, err})
			return nil
		}

		if d.IsDir() {
			if _, ignored := conf.IgnoreDirectories[d.Name()]; ignored {
				return filepath.SkipDir
			}

			return nil
		}

		if !d.Type().IsRegular() {
			return nil
		}

		extension := strings.ToLower(filepath.Ext(d.Name()))
		if _, ignored := conf.IgnoreExtensions[extension]; ignored {
			return nil
		}

		info, err := d.Info()
		if err != nil {
			errs = append(errs, fileError{path, err})
			return nil
		}

		if info.Size() >= conf.MinSize {
			files = append(files, file{size: info.Size(), path: path})
		}

		return nil
	})

	return files, errs
}

// byHash returns the files grouped by hash
func byHash[T comparable](fileGroups map[T][]file, limit int64) map[string][]file {
	result := make(map[string][]file)

	for _, files := range fileGroups {
		if len(files) < 2 {
			continue
		}

		for _, f := range files {
			hash, err := hashFile(f, limit)
			if err != nil {
				continue
			}

			result[hash] = append(result[hash], f)
		}
	}

	return result
}

// hashFile returns hash of the file's contents.
// If limit > 0, it hashes at most the first limit bytes;
// otherwise, it hashes the entire file.
func hashFile(f file, limit int64) (string, error) {
	fileReader, err := os.Open(f.path)
	if err != nil {
		return "", err
	}

	defer fileReader.Close()

	var reader io.Reader = fileReader

	if limit > 0 {
		reader = io.LimitReader(fileReader, limit)
	}

	hash := sha256.New()
	if _, err := io.Copy(hash, reader); err != nil {
		return "", err
	}

	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}

func formatFileSize(fileSize int64) string {
	units := [...]string{"B", "KiB", "MiB", "GiB", "TiB", "PiB", "EiB"}

	unit := 0
	sign := ""
	size := float64(fileSize)

	if size < 0 {
		sign = "-"
		size = -size
	}

	for size >= 1024 && unit < len(units)-1 {
		size /= 1024
		unit += 1
	}

	if unit == 0 {
		return fmt.Sprintf("%s%.0f %s", sign, size, units[unit])
	}

	value := strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", size), "0"), ".")

	return fmt.Sprintf("%s%s %s", sign, value, units[unit])
}
