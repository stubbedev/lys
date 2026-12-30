// Command schema prints the JSON Schema of the accounts file.
package main

import (
	"fmt"
	"os"

	"github.com/stubbedev/lys/accounts/accountsfile"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "schema:", err)
		os.Exit(1)
	}
}

func run() error {
	schema, err := accountsfile.Schema()
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(schema)
	return err
}
