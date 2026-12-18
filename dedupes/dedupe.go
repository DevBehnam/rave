package dedupes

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

	fmt.Printf("dedupe ran with flags: %v", args)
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
