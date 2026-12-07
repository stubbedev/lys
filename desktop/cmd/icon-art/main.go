// Command icon-art exports lys's icon art through Inkscape: `just
// desktop::icon-art` runs it over the art directory, before `just
// desktop::generate` builds the animated icons from the exports.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/stubbedev/lys/desktop/icons/animated"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: icon-art <art dir> <inkscape>")
		os.Exit(2)
	}
	if err := animated.ExportArt(context.Background(), os.Args[1], os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, "icon-art:", err)
		os.Exit(1)
	}
}
