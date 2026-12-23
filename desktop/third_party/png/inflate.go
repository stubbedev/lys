// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package png

import (
	"bufio"
	"compress/zlib"
	"io"
	"sync"
)

// inflater is a zlib reader and the buffer it reads through, kept from
// one decode for the next: its window and tables are 40 KiB, more than a
// cached thumbnail's file.
type inflater struct {
	in *bufio.Reader
	zr io.ReadCloser
}

var inflaters sync.Pool

// newInflater inflates the zlib stream r reads. free gives it back.
func newInflater(r io.Reader) (*inflater, error) {
	i, ok := inflaters.Get().(*inflater)
	if !ok {
		in := bufio.NewReader(r)
		zr, err := zlib.NewReader(in)
		if err != nil {
			return nil, err
		}
		return &inflater{in: in, zr: zr}, nil
	}
	i.in.Reset(r)
	if err := i.zr.(zlib.Resetter).Reset(i.in, nil); err != nil {
		i.free()
		return nil, err
	}
	return i, nil
}

func (i *inflater) Read(p []byte) (int, error) { return i.zr.Read(p) }

// free keeps i for a later decode; nothing may read it any more.
func (i *inflater) free() {
	i.in.Reset(nil)
	inflaters.Put(i)
}
