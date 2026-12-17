package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/DevBehnam/rave/config"
	"github.com/DevBehnam/rave/dedupes"
	"github.com/DevBehnam/rave/tidy"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("command name needed")
		fmt.Println("usage: rave <command>")
		return
	}

	command := strings.ToLower(os.Args[1])

	if command == "config" {
		if err := config.Run(os.Args[2:]); err != nil {
			fmt.Println(err)
		}
		return
	}

	conf, err := config.Load()
	if err != nil {
		fmt.Println(err)
		return
	}

	switch command {
	case "tidy":
		tidy.Run(conf.Tidy, os.Args[2:])
	case "dedupe":
		dedupes.Run(conf.Dedupe, os.Args[2:])
	default:
		fmt.Println("command not found:", command)
	}
}
