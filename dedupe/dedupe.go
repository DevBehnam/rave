package dedupe

import (
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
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

func (e fileError) Error() string {
	return fmt.Sprintf("%s: %s", e.fileName, e.err)
}

const partialHashLimit int64 = 16 * 1024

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

	info, err := os.Stat(directory)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	if !info.IsDir() {
		fmt.Fprintf(os.Stderr, "%q is not a directory.\n", directory)
		return
	}
	if _, ignored := conf.IgnoreDirectories[info.Name()]; ignored {
		fmt.Fprintf(os.Stderr, "directory %q is ignored in config.\n", info.Name())
		return
	}

	conf.MinSize = minSize

	duplicates, errs := scan(directory, conf)

	for _, err := range errs {
		fmt.Fprintln(os.Stderr, err)
	}

	if len(duplicates) < 1 {
		fmt.Println("No duplicates found.")
		return
	}

	choose(duplicates, directory)
}

func choose(duplicates map[string][]file, root string) {
	if len(duplicates) < 1 {
		return
	}

	fields := make([]huh.Field, len(duplicates)+1)
	selected := make([][]file, len(duplicates))
	groups := make([]*huh.Group, len(fields))
	confirm := false

	index := 0
	for _, files := range duplicates {
		options := make([]huh.Option[file], len(files))

		for i, file := range files {
			rel, err := filepath.Rel(root, file.path)
			if err != nil {
				rel = file.path
			}

			options[i] = huh.NewOption(filepath.ToSlash(rel), file)
		}

		field := huh.NewMultiSelect[file]().Options(options...).Title(fmt.Sprintf("%v each", formatFileSize(files[0].size))).Value(&selected[index]).Height(min(len(options)+1, 20))
		fields[index] = field
		index += 1
	}

	fields[len(fields)-1] = huh.NewConfirm().Title("Are you sure you want to delete these files?").Affirmative("Yes").Negative("No").Value(&confirm).
		DescriptionFunc(
			func() string {
				count := 0
				size := int64(0)

				for _, list := range selected {
					for _, file := range list {
						count += 1
						size += file.size
					}
				}

				return fmt.Sprintf("%d files(%s total) are selected, deletion cannot be undone!", count, formatFileSize(size))
			},
			selected)

	for i := 0; i < len(groups)-1; i++ {
		groups[i] = huh.NewGroup(fields[i]).Title("Select files to delete")
	}
	groups[len(groups)-1] = huh.NewGroup(fields[len(fields)-1]).Title("Deleting selected files")

	form := huh.NewForm(groups...).WithTheme(huh.ThemeFunc(huh.ThemeCatppuccin))

	err := form.Run()
	if err != nil {
		if !errors.Is(err, huh.ErrUserAborted) {
			fmt.Fprintf(os.Stderr, "unexpected error(%T): %v\n", err, err)
		}

		return
	}

	if !confirm {
		return
	}

	count := 0
	size := int64(0)

	for _, list := range selected {
		for _, file := range list {
			if os.Remove(file.path) == nil {
				count += 1
				size += file.size
			}
		}
	}

	fmt.Printf("%d files(%s total) were deleted.\n", count, formatFileSize(size))
}

// scan returns duplicate files from directory and its subdirectories, grouped by hash.
func scan(directory string, conf config.DedupeConfig) (duplicates map[string][]file, errors []fileError) {
	filesBySize := make(map[int64][]file)
	duplicates = make(map[string][]file)

	files, errs := walkDirectory(directory, conf)
	errors = errs

	for _, file := range files {
		filesBySize[file.size] = append(filesBySize[file.size], file)
	}

	addDupe := func(groups map[string][]file) {
		for hash, group := range groups {
			if len(group) > 1 {
				duplicates[hash] = group
			}
		}
	}

	for size, files := range filesBySize {
		if len(files) < 2 {
			continue
		}

		if size <= partialHashLimit {
			dupes, errs := groupByHash(files, 0)
			errors = append(errors, errs...)
			addDupe(dupes)
			continue
		}

		partialHash, errs := groupByHash(files, partialHashLimit)
		errors = append(errors, errs...)

		for _, files := range partialHash {
			if len(files) < 2 {
				continue
			}

			dupes, errs := groupByHash(files, 0)
			errors = append(errors, errs...)
			addDupe(dupes)
		}
	}

	return duplicates, errors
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

// groupByHash returns the files grouped by hash
func groupByHash(files []file, limit int64) (result map[string][]file, errs []fileError) {
	result = make(map[string][]file)

	for _, file := range files {
		hash, err := hashFile(file, limit)
		if err != nil {
			errs = append(errs, fileError{fileName: file.path, err: err})
			continue
		}

		result[hash] = append(result[hash], file)
	}

	return result, errs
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
