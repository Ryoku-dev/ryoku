package main

import (
	"fmt"
	"os"

	"ryoku-cli/internal/browserext"
	"ryoku-cli/internal/host"
	"ryoku-cli/internal/ryokuapps"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "apps" {
		os.Exit(ryokuapps.HelperMain(os.Args[2:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "browser" {
		if err := browserext.OnSystemBrowser(os.Args[2:], os.Stdout, true); err != nil {
			fmt.Fprintln(os.Stderr, "ryoku-host:", err)
			os.Exit(1)
		}
		return
	}
	os.Exit(host.Default().Execute(os.Args[1:]))
}
