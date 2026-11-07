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

func counter() func(add uint) uint {
	var total uint = 0
	return func(add uint) uint {
		total += add
		return total
	}
}

// creates the given category's sub-directory in the parent if not exists.
// returns the full path to the sub-directory.
func getCatDir(parentDir, category string, isDry bool) (catPath string, e error) {
	dir := filepath.Join(parentDir, category)
	info, err := os.Stat(dir)

	if err == nil {
		if !info.IsDir() {
			return "", fmt.Errorf("A file exists with the same name as the `%s` category directory, can't create the directory.", category)
		}
		return dir, nil

	} else if errors.Is(err, os.ErrNotExist) {
		if !isDry {
			err := os.Mkdir(dir, 0o755)
			if err != nil {
				return "", fmt.Errorf("could not create the '%s' directory. error:\n%w\n", dir, err)
			}
		}
		return dir, nil

	} else {
		return "", err
	}
}

// returns the given file path joined if not exist.
// otherwise adds a number to the end of the file name
// and returns the path to the new none-existing file name
func getNewFilePath(dir, name string) (newFilePath string, err error) {

	fullPath := filepath.Join(dir, name)

	if _, err := os.Stat(fullPath); errors.Is(err, os.ErrNotExist) {
		return fullPath, nil
	}

	fileExtension := filepath.Ext(name)
	nameOnly := strings.TrimSuffix(name, fileExtension)

	for i := 1; ; i++ {
		newName := fmt.Sprintf("%s (%d)%s", nameOnly, i, fileExtension)
		result := filepath.Join(dir, newName)

		if _, err := os.Stat(result); err == nil {
			continue // file exist
		} else if errors.Is(err, os.ErrNotExist) {
			return result, nil // file doesn't exit (valid new name)
		} else {
			return "", err // unexpected error
		}
	}
}

func Tidy(cfg config.TidyConfig, args []string) {
	if len(cfg.Categories) < 1 {
		fmt.Println("your config doesn't map any file extension to any category.")
		return
	}

	fs := flag.NewFlagSet("tidy", flag.ExitOnError)

	var isDry bool
	var directory string

	fs.BoolVar(&isDry, "dry", false, "preview the result without actually moving files.")
	fs.StringVar(&directory, "dir", "", "the directory to tidy.")

	fs.Parse(args)

	if directory == "" {
		fmt.Println("missing required flag: -dir")
		fs.Usage() // prints the usage with all flags
		return
	}

	if info, err := os.Stat(directory); err != nil || !info.IsDir() {
		fmt.Printf("'%s' is not a valid directory.\n", directory)
		return
	}

	entries, err := os.ReadDir(directory)

	if err != nil {
		fmt.Printf("encountered an error while reading '%s' directory. error: `%v`", directory, err)
		return
	}

	ignored, unknownSkipped, errSkipped, moved := counter(), counter(), counter(), counter()

	table := tabwriter.NewWriter(os.Stdout, 0, 4, 6, ' ', 0)

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		fileName := entry.Name()
		fileExtension := strings.ToLower(filepath.Ext(fileName))

		if _, ok := cfg.IgnoreList[fileExtension]; ok {
			ignored(1)
			continue
		}

		category, ok := cfg.Categories[fileExtension]
		if !ok {
			unknownSkipped(1)
			continue
		}

		catDirectory, err := getCatDir(directory, category, isDry)
		if err != nil {
			fmt.Printf("encountered error getting '%s' sub-directory, skipping. error:\n`%v`\n\n", category, err)
			errSkipped(1)
			continue
		}

		source := filepath.Join(directory, fileName)

		destination, err := getNewFilePath(catDirectory, fileName)
		if err != nil {
			fmt.Printf("encountered error moving %s file, skipping. error:\n`%v`\n\n", source, err)
			errSkipped(1)
			continue
		}

		if !isDry {
			err = os.Rename(source, destination)
			if err != nil {
				errSkipped(1)
				fmt.Printf("encountered error moving '%s' to '%s', skipping. error:\n`%v`\n\n", source, destination, err)
			} else {
				moved(1)
			}
		} else {
			relative, err := filepath.Rel(directory, destination)
			if err != nil {
				relative = destination
			}
			fmt.Fprintf(table, "%s\t-->\t%s\n", fileName, relative)
			moved(1)
		}

	}

	table.Flush()

	fmt.Println()

	fmt.Println("Summary:")
	if isDry {
		fmt.Printf("%d files will be moved.\n", moved(0))
		fmt.Printf("%d files will be ignored.\n", ignored(0))
		fmt.Printf("%d unknown files will be ignored.\n", unknownSkipped(0))
		fmt.Printf("%d files might have errors.\n", errSkipped(0))
	} else {
		fmt.Printf("moved %d files.\n", moved(0))
		fmt.Printf("ignored %d files.\n", ignored(0))
		fmt.Printf("skipped %d unknown files.\n", unknownSkipped(0))
		fmt.Printf("encountered errors for %d files.\n", errSkipped(0))
	}
}
