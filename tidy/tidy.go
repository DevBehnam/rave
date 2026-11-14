package tidy

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/DevBehnam/rave/config"
)

type decision byte

const (
	move decision = iota
	ignore
	unknown
)

type FileMove struct {
	Source, Destination string
}

type FileError struct {
	FileName string
	Err      error
}

type Result struct {
	Moves   []FileMove
	Ignored uint
	Unknown uint
	Errors  []FileError
}

func Run(cfg config.TidyConfig, args []string) {

	fs := flag.NewFlagSet("tidy", flag.ExitOnError)

	var isDry bool
	var directory string

	fs.BoolVar(&isDry, "dry", false, "preview the result without actually moving files.")
	fs.StringVar(&directory, "dir", "", "the directory to tidy.")

	fs.Parse(args)

	if directory == "" {
		fmt.Fprintln(os.Stderr, "missing required flag: -dir")
		fs.Usage()
		return
	}

	if len(cfg.Categories) < 1 {
		fmt.Fprintln(os.Stderr, "your config doesn't map any file extension to any category.")
		return
	}

	result, err := organize(cfg, directory, isDry)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	if len(result.Errors) > 0 {

		errTable := tabwriter.NewWriter(os.Stdout, 6, 4, 6, ' ', 0)

		fmt.Fprint(errTable, "File Name\t\tError\n")
		for _, fileError := range result.Errors {
			fmt.Fprintf(errTable, "%s\t-->\t%v\n", fileError.FileName, fileError.Err)
		}

		fmt.Println("Errors:")
		errTable.Flush()

		fmt.Println()
	}

	if len(result.Moves) > 0 {

		resTable := tabwriter.NewWriter(os.Stdout, 6, 4, 6, ' ', 0)

		fmt.Fprint(resTable, "From\t\tTo\n")
		for _, item := range result.Moves {
			fmt.Fprintf(resTable, "%s\t-->\t%s\n", item.Source, item.Destination)
		}

		fmt.Println("Moves:")
		resTable.Flush()

		fmt.Println()
	}

	fmt.Println("Summary:")
	if isDry {
		fmt.Printf("%d files will be moved.\n", len(result.Moves))
		fmt.Printf("%d files will be ignored.\n", result.Ignored)
		fmt.Printf("%d unknown files will be ignored.\n", result.Unknown)
		fmt.Printf("%d files might have errors.\n", len(result.Errors))
	} else {
		fmt.Printf("moved %d files.\n", len(result.Moves))
		fmt.Printf("ignored %d files.\n", result.Ignored)
		fmt.Printf("skipped %d unknown files.\n", result.Unknown)
		fmt.Printf("encountered errors for %d files.\n", len(result.Errors))
	}
}

// read the files in the directory and organize them by the given config
func organize(cfg config.TidyConfig, directory string, isDry bool) (Result, error) {
	var result Result

	info, err := os.Stat(directory)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return result, fmt.Errorf("directory %s doesn't exist", directory)
	case err != nil:
		return result, fmt.Errorf("can't access the directory: %w", err)
	case !info.IsDir():
		return result, fmt.Errorf("%s is a file, not a directory", directory)
	}

	entries, err := os.ReadDir(directory)
	if err != nil {
		return result, fmt.Errorf("reading directory: %w", err)
	}

	var ignored, unknowns uint
	var moves []FileMove
	var errs []FileError
	reserved := make(map[string]struct{})

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		fileName := entry.Name()
		category, dec := decide(fileName, cfg)

		if dec == ignore {
			ignored++
			continue
		}
		if dec == unknown {
			unknowns++
			continue
		}

		catDirectory, err := getCatDir(directory, category, isDry)
		if err != nil {
			errs = append(errs, FileError{FileName: fileName, Err: fmt.Errorf("preparing category folder: %w", err)})
			continue
		}

		source := filepath.Join(directory, fileName)
		destination, err := getNewFilePath(catDirectory, fileName, reserved)
		if err != nil {
			errs = append(errs, FileError{FileName: fileName, Err: fmt.Errorf("choosing destination name: %w", err)})
			continue
		}

		reserved[destination] = struct{}{}

		if !isDry {
			err = os.Rename(source, destination)
			if err != nil {
				if linkErr, ok := errors.AsType[*os.LinkError](err); ok {
					err = linkErr.Err
				}
				errs = append(errs, FileError{FileName: fileName, Err: fmt.Errorf("moving file: %w", err)})
			} else {
				moves = append(moves, FileMove{Source: source, Destination: destination})
			}
		} else {
			moves = append(moves, FileMove{Source: source, Destination: destination})
		}
	}

	return Result{Moves: moves, Ignored: ignored, Unknown: unknowns, Errors: errs}, nil
}

// decides what should happen to a file
func decide(fileName string, cfg config.TidyConfig) (category string, d decision) {
	fileExtension := strings.ToLower(filepath.Ext(fileName))

	if _, ok := cfg.IgnoreList[fileExtension]; ok {
		return "", ignore
	}

	category, ok := cfg.Categories[fileExtension]
	if !ok {
		return "", unknown
	}
	return category, move
}

// creates the given category's sub-directory in the parent if not exists.
// returns the full path to the sub-directory.
func getCatDir(parentDir, category string, isDry bool) (catPath string, e error) {
	dir := filepath.Join(parentDir, category)
	info, err := os.Stat(dir)

	if err == nil {
		if !info.IsDir() {
			return "", fmt.Errorf("can't create folder %q: a file with that name already exists", category)
		}
		return dir, nil

	} else if errors.Is(err, os.ErrNotExist) {
		if !isDry {
			err := os.Mkdir(dir, 0o755)
			if err != nil {
				return "", fmt.Errorf("creating category folder: %w", err)
			}
		}
		return dir, nil

	} else {
		return "", err
	}
}

// get the full path to the new none-existing file
func getNewFilePath(dir, name string, reserved map[string]struct{}) (newFilePath string, err error) {
	extension := filepath.Ext(name)
	base := strings.TrimSuffix(name, extension)

	for i := 0; ; i++ {
		canditate := name

		if i > 0 {
			if base != "" {
				canditate = fmt.Sprintf("%s (%d)%s", base, i, extension)
			} else {
				canditate = fmt.Sprintf("(%d)%s", i, extension)
			}
		}

		newPath := filepath.Join(dir, canditate)

		if _, ok := reserved[newPath]; ok {
			continue
		}

		_, err := os.Stat(newPath)
		if errors.Is(err, os.ErrNotExist) {
			return newPath, nil // file doesn't exit (valid new name)
		}
		if err != nil {
			return "", err // unexpected error
		}
	}
}
