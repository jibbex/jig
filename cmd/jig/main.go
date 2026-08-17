// Package main is the entry point for jig.
// main() does nothing but wire cobra and exit.
package main

import (
	"fmt"
	"os"

	"github.com/jibbex/jig/internal/cli"
)

func main() {
	root := cli.NewRootCommand()
	if err := root.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "jig: %v\n", err)
		os.Exit(1)
	}
}
