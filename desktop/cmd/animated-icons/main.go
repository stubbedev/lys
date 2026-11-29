// Command animated-icons writes lys's animated icons, generated from the
// bundled Lucide icons, into a directory: `just desktop::generate` runs
// it over the bundled icons directory.
package main

import (
	"fmt"
	"os"

	"github.com/stubbedev/lys/desktop/icons/animated"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: animated-icons <dir>")
		os.Exit(2)
	}
	if err := animated.Write(os.Args[1], animated.BundledSources()); err != nil {
		fmt.Fprintln(os.Stderr, "animated-icons:", err)
		os.Exit(1)
	}
}
