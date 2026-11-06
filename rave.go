package main

import (
	"fmt"
	"os"

	"github.com/DevBehnam/rave/tidy"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("command name needed")
		fmt.Println("usage: rave <command>")
		return
	}
	switch os.Args[1] {
	case "tidy":
		tidy.Tidy(os.Args[2:])
	default:
		fmt.Println("command not found:", os.Args[1])
	}
}
