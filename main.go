// Command herdrctl is the entry point of the herdrctl CLI.
//
// Create, delete, start, stop and list herdr machines on UpCloud.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/specsnl/herdrctl/internal/cmd"
)

// main is the only place in herdrctl that calls os.Exit. It skips
// deferred cleanup, so called from inside a command it would leave writers
// unflushed. Commands return an error; it is printed once, here.
func main() {
	if err := cmd.Execute(); err != nil {
		report(os.Stderr, err)

		os.Exit(1)
	}
}

// report prints err on stderr, which keeps stdout for the command's output.
func report(w io.Writer, err error) {
	fmt.Fprintln(w, "herdrctl:", err)
}
