package main

import (
	"fmt"
	"os"

	"github.com/DevBehnam/rave/config"
	"github.com/DevBehnam/rave/tidy"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("command name needed")
		fmt.Println("usage: rave <command>")
		return
	}

	conf, err := config.Load()
	if err != nil {
		fmt.Println(err)
		return
	}

	switch os.Args[1] {
	case "tidy":
		tidy.Tidy(conf.Tidy, os.Args[2:])
	default:
		fmt.Println("command not found:", os.Args[1])
	}
}
