package files

import (
	"errors"
	"fmt"

	"github.com/stubbedev/lys/desktop/argpaths"
	"github.com/stubbedev/lys/desktop/vfs"
)

func ParsePaths(args []string, cwd string) ([]string, error) {
	paths := make([]string, 0, len(args))
	for _, arg := range args {
		switch {
		case arg == "":
			return nil, errors.New("an empty argument names no file")
		case isTrashArg(arg):
			paths = append(paths, "trash:///")
		case isMTPArg(arg):
			loc, ok := vfs.FromURI(arg)
			if !ok {
				return nil, fmt.Errorf("%q is not an mtp location", arg)
			}
			l, err := vfs.Parse(loc)
			if err != nil {
				return nil, err
			}
			if l.Server.Scheme != vfs.MTP {
				return nil, fmt.Errorf("%q is not an mtp location", arg)
			}
			paths = append(paths, l.String())
		default:
			parsed, err := argpaths.Parse([]string{arg}, cwd)
			if err != nil {
				return nil, err
			}
			paths = append(paths, parsed[0])
		}
	}
	return paths, nil
}
