// Command lysctl controls the lys desktop from a terminal and from
// scripts, over the services the desktop runs.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/stubbedev/lys/ctl/cli"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/identity"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops"
	"github.com/stubbedev/lys/lib/buildinfo"
)

func main() { os.Exit(run()) }

func run() int {
	connections := dial.New()
	status := cli.RunAs(context.Background(), program(ops.Nouns(connections)),
		cli.Standard(os.Stdin, os.Stdout, os.Stderr, os.Getenv), os.Args)
	if err := connections.Close(); err != nil {
		fmt.Fprintln(os.Stderr, identity.Name+":", locale.Because(locale.Key("ctl-error-close-bus"), err).In(locale.Desktop()))
	}
	return status
}

func program(nouns []op.Noun) cli.Program {
	return cli.Program{Name: identity.Name, Summary: identity.Summary, Version: buildinfo.Version(), Nouns: nouns, Words: locale.Desktop()}
}
