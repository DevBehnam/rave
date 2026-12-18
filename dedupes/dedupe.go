package dedupes

import (
	"crypto/sha256"
	"flag"
	"fmt"
	"io"
	"io/fs"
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
	filesByHash := make(map[string][]file)

	files, _ := walkDirectory(directory, conf)
	for _, file := range files {
		filesBySize[file.size] = append(filesBySize[file.size], file)
	}

	for _, files := range filesBySize {
		if len(files) < 2 {
			continue
		}

		for _, f := range files {
			hash, err := hashFile(f)
			if err != nil {
				continue
			}

			filesByHash[hash] = append(filesByHash[hash], f)
		}
	}

	for hash, files := range filesByHash {
		if len(files) < 2 {
			delete(filesByHash, hash)
		}
	}

	return filesByHash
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

// hashFile returns the hash of the given file
func hashFile(file file) (string, error) {
	f, err := os.Open(file.path)
	if err != nil {
		return "", err
	}

	defer f.Close()

	hash := sha256.New()
	if _, err := io.Copy(hash, f); err != nil {
		return "", err
	}

	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}
