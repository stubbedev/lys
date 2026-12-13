package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/stubbedev/lys/mail/body"
)

func run(args []string, stdin io.Reader, stdout io.Writer) error {
	fs := flag.NewFlagSet(body.Program, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	memory := fs.Int64("memory", 0, "")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if err := body.LimitMemory(*memory); err != nil {
		return err
	}
	return body.Serve(stdin, stdout)
}

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", body.Program, err)
		os.Exit(body.ExitCode(err))
	}
}
