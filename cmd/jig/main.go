// Package main is the entry point for jig.
// main() does nothing but wire cobra and exit.
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/jibbex/jig/internal/cli"
)

func main() {
	root := cli.NewRootCommand()
	err := root.Execute()
	if err == nil {
		return
	}

	// A command that already reported its own findings asks for an
	// exit status and nothing more.
	var exitErr *cli.ExitError
	if errors.As(err, &exitErr) {
		os.Exit(exitErr.Code)
	}

	fmt.Fprintf(os.Stderr, "jig: %v\n", err)
	os.Exit(1)
}
