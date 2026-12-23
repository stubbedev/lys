package wire

import "sync"

// A connection rests on small buffers of its own and borrows a full one
// while a burst does not fit, so what a burst needed is not kept by every
// connection that ever had one, and a client that bursts often does not
// allocate for it.
var (
	byteBursts = sync.Pool{New: func() any { return new([bufferSize]byte) }}
	fdBursts   = sync.Pool{New: func() any { return new([maxFDsIn]int) }}
)

func borrowBytes() []byte {
	b, _ := byteBursts.Get().(*[bufferSize]byte)
	return b[:]
}

func returnBytes(b []byte) {
	if cap(b) == bufferSize {
		byteBursts.Put((*[bufferSize]byte)(b[:bufferSize]))
	}
}

func borrowFDs() []int {
	fds, _ := fdBursts.Get().(*[maxFDsIn]int)
	return fds[:]
}

func returnFDs(fds []int) {
	if len(fds) == maxFDsIn {
		fdBursts.Put((*[maxFDsIn]int)(fds))
	}
}
