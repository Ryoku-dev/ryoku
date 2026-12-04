package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/Ryoku-dev/ryomarket/internal/launch"
	"github.com/Ryoku-dev/ryomarket/internal/ui"
)

var version = "development"

func main() {
	showVersion := flag.Bool("version", false, "print the RyoMarket version")
	section := flag.String("open", "", "open a store section")
	flag.Parse()
	if *showVersion {
		fmt.Println("RyoMarket " + version)
		return
	}
	instance, primary, err := launch.Acquire(*section)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if !primary {
		return
	}
	defer instance.Close()
	if err := ui.Run(instance.Sections()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
