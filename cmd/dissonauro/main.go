// Command dissonauro is the overlay that the Lua launcher opens in a float.
package main

import (
	"fmt"
	"os"
)

// version is set at build time with -ldflags "-X main.version=…".
var version = "dev"

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: dissonauro version")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "version":
		fmt.Println(version)
	default:
		fmt.Fprintf(os.Stderr, "dissonauro: unknown subcommand %q\n", os.Args[1])
		os.Exit(2)
	}
}
