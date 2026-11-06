package tidy

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// temporal category mapping
const archive string = "Archives"
const document string = "Documets"
const music string = "Musics"
const picture string = "Pictures"
const program string = "Programs"
const video string = "Videos"

var categories map[string]string = map[string]string{
	".png":  picture,
	".jpg":  picture,
	".pdf":  document,
	".md":   document,
	".flac": music,
	".wave": music,
	".mkv":  video,
	".mp4":  video,
	".exe":  program,
	".msi":  program,
	".zip":  archive,
	".7z":   archive,
	".rare": archive,
}

var tempFiles map[string]byte = map[string]byte{
	".tmp":        0,
	".part":       0,
	".crdownload": 0,
}

func counter() func(add uint) uint {
	var total uint = 0
	return func(add uint) uint {
		total += add
		return total
	}
}

// creates the given category's sub-directory in the parent if not exists
// returns the full path to the sub-directory and whether it was newly created or not.
func getCatDir(parentDir, category string) (catPath string, isNew bool, e error) {
	dir := filepath.Join(parentDir, category)
	info, err := os.Stat(dir)

	if err == nil {
		if !info.IsDir() {
			return "", false, fmt.Errorf("A file exists with the same name as the `%s` catergory directory, can't create the dirctory.", category)
		}
		return dir, false, nil

	} else if errors.Is(err, os.ErrNotExist) {
		if !isDry {
			os.Mkdir(dir, 0o755)
		}
		return dir, true, nil

	} else {
		return "", false, err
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

	fileExtension := strings.ToLower(filepath.Ext(name))
	nameOnly := strings.TrimSuffix(name, fileExtension)

	for i := 1; ; i++ {
		newName := fmt.Sprintf("%s (%d)%s", nameOnly, i, fileExtension)
		result := filepath.Join(dir, newName)

		if _, err := os.Stat(result); errors.Is(err, os.ErrNotExist) {
			return result, nil
		} else {
			return "", err
		}
	}
}

var isDry bool
var directory string

func Tidy(args []string) {
	current, err := os.Getwd()
	if err != nil {
		fmt.Println("couldn't get the current working directory")
		fmt.Println("please provide a path.")
		return
	}

	fs := flag.NewFlagSet("tidy", flag.ExitOnError)
	fs.BoolVar(&isDry, "dry", false, "preview the result without acutally moving files.")
	fs.StringVar(&directory, "dir", current, "the directory to tidy.")
	fs.Parse(args)

	if info, err := os.Stat(directory); err != nil || !info.IsDir() {
		fmt.Printf("%#v is not a valid directory.\n", directory)
		return
	}

	entries, err := os.ReadDir(directory)
	tempSkipped, unknownSkipped, errSkipped, moved := counter(), counter(), counter(), counter()

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		fileName := entry.Name()
		fileExtension := filepath.Ext(fileName)

		if _, ok := tempFiles[fileExtension]; ok {
			tempSkipped(1)
			continue
		}

		category, ok := categories[fileExtension]
		if !ok {
			unknownSkipped(1)
			continue
		}

		catDirectory, isNew, err := getCatDir(directory, category)
		if err != nil {
			fmt.Printf("encountered error getting %#v sub-directory, skipping. error:\n`%v`\n\n", category, err)
			errSkipped(1)
			continue
		}

		source := filepath.Join(directory, fileName)
		var destination string

		if isNew {
			destination = filepath.Join(catDirectory, fileName)
		} else {
			destination, err = getNewFilePath(catDirectory, fileName)

			if err != nil {
				fmt.Printf("encountered error moving %s file, skipping. error:\n`%v`\n\n", source, err)
				errSkipped(1)
				continue
			}
		}

		if !isDry {
			os.Rename(source, destination)
		}

		moved(1)
	}

	fmt.Printf("moved %d files.\n", moved(0))
	fmt.Printf("skipped %d temp files.\n", tempSkipped(0))
	fmt.Printf("skipped %d unknown files.\n", unknownSkipped(0))
	fmt.Printf("encountered errors for %d files.\n", errSkipped(0))
}
