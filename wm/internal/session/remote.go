package session

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/stubbedev/lys/lib/logind"

	"github.com/stubbedev/lys/wm/internal/fdmsg"
	"github.com/stubbedev/lys/wm/internal/loop"
)

const (
	HolderProtocol = 4
	maxHolderMsg   = 64 << 10
	maxHolderFDs   = 4
	holderTimeout  = 15 * time.Second
)

type HolderOp string

const (
	OpHello     HolderOp = "hello"
	OpOpen      HolderOp = "open"
	OpTake      HolderOp = "take"
	OpRelease   HolderOp = "release"
	OpInhibit   HolderOp = "inhibit"
	OpLid       HolderOp = "lid"
	OpPower     HolderOp = "power"
	OpSwitchTo  HolderOp = "switch"
	OpSpawn     HolderOp = "spawn"
	OpCommit    HolderOp = "commit"
	OpPauseDone HolderOp = "pausedone"
	OpPaused    HolderOp = "paused"
	OpResumed   HolderOp = "resumed"
	OpActive    HolderOp = "active"
	OpSleep     HolderOp = "sleep"
	OpReply     HolderOp = "reply"
	OpExited    HolderOp = "exited"
)

type HolderMsg struct {
	Op       HolderOp           `json:"op"`
	ID       uint64             `json:"id,omitempty"`
	Path     string             `json:"path,omitempty"`
	Binary   string             `json:"binary,omitempty"`
	Args     []string           `json:"args,omitempty"`
	Major    uint32             `json:"major,omitempty"`
	Minor    uint32             `json:"minor,omitempty"`
	VT       uint32             `json:"vt,omitempty"`
	Seat     string             `json:"seat,omitempty"`
	On       bool               `json:"on,omitempty"`
	PID      int                `json:"pid,omitempty"`
	Protocol int                `json:"protocol,omitempty"`
	Power    logind.PowerAction `json:"power,omitempty"`
	Inactive bool               `json:"inactive,omitempty"`
	Err      string             `json:"err,omitempty"`
}

func SendHolder(fd int, m HolderMsg, fds ...int) error {
	return fdmsg.Send(fd, m, fds...)
}

func RecvHolder(fd int) (HolderMsg, []int, error) {
	return fdmsg.Recv[HolderMsg](fdmsg.NewReceiver(fd, maxHolderMsg, maxHolderFDs))
}

type holderReply struct {
	m   HolderMsg
	fds []int
}

type holderCall struct {
	reply  chan holderReply
	exited func()
}

type Holder struct {
	fd       int
	loop     *loop.Loop
	next     atomic.Uint64
	mu       sync.Mutex
	pending  map[uint64]holderCall
	listener Listener
	seat     string
	active   atomic.Bool
	exits    map[int]func()
}

func DialHolder(fd int, l *loop.Loop) (*Holder, error) {
	h := &Holder{fd: fd, loop: l, pending: map[uint64]holderCall{}, exits: map[int]func(){}}
	go h.read()
	reply, _, err := h.call(HolderMsg{Op: OpHello, Protocol: HolderProtocol})
	if err != nil {
		return nil, err
	}
	if reply.Protocol != HolderProtocol {
		return nil, fmt.Errorf("session: the holder speaks protocol %d, this lys-wm %d; log out to move between them", reply.Protocol, HolderProtocol)
	}
	return h, nil
}

func (h *Holder) read() {
	for {
		m, fds, err := RecvHolder(h.fd)
		if err != nil {
			h.loop.Hand("the lost holder connection", func() error {
				h.loop.Stop()
				return fmt.Errorf("session: lost the holder: %w", err)
			})
			return
		}
		if m.Op == OpReply {
			h.mu.Lock()
			c, ok := h.pending[m.ID]
			delete(h.pending, m.ID)
			if ok && c.exited != nil && m.Err == "" {
				h.exits[m.PID] = c.exited
			}
			h.mu.Unlock()
			if ok {
				c.reply <- holderReply{m, fds}
			}
			continue
		}
		h.loop.Hand("a holder event", func() error { return h.event(m, fds) })
	}
}

func (h *Holder) event(m HolderMsg, fds []int) error {
	if m.Op == OpExited {
		h.mu.Lock()
		f := h.exits[m.PID]
		delete(h.exits, m.PID)
		h.mu.Unlock()
		if f != nil {
			f()
		}
		return nil
	}
	if h.listener == nil {
		return fdmsg.CloseAll(fds)
	}
	d := Device{Major: m.Major, Minor: m.Minor}
	switch m.Op {
	case OpPaused:
		err := h.listener.DevicePaused(d)
		return errors.Join(err, SendHolder(h.fd, HolderMsg{Op: OpPauseDone, Major: m.Major, Minor: m.Minor}))
	case OpResumed:
		if len(fds) != 1 {
			return fmt.Errorf("session: the holder resumed %d:%d with %d fds", m.Major, m.Minor, len(fds))
		}
		return h.listener.DeviceResumed(d, fds[0])
	case OpActive:
		h.active.Store(m.On)
		return h.listener.ActiveChanged(m.On)
	case OpSleep:
		return h.listener.PrepareForSleep(m.On)
	}
	return fdmsg.CloseAll(fds)
}

func (h *Holder) call(m HolderMsg) (HolderMsg, []int, error) {
	return h.request(m, nil)
}

func (h *Holder) request(m HolderMsg, exited func(), fds ...int) (HolderMsg, []int, error) {
	m.ID = h.next.Add(1)
	ch := make(chan holderReply, 1)
	h.mu.Lock()
	h.pending[m.ID] = holderCall{reply: ch, exited: exited}
	h.mu.Unlock()
	if err := SendHolder(h.fd, m, fds...); err != nil {
		return HolderMsg{}, nil, err
	}
	select {
	case r := <-ch:
		if r.m.Err != "" {
			return r.m, r.fds, fmt.Errorf("session: the holder: %s", r.m.Err)
		}
		return r.m, r.fds, nil
	case <-time.After(holderTimeout):
		return HolderMsg{}, nil, fmt.Errorf("session: the holder did not answer %s in %v", m.Op, holderTimeout)
	}
}

func (h *Holder) Open(listener Listener) error {
	h.listener = listener
	reply, _, err := h.call(HolderMsg{Op: OpOpen})
	if err != nil {
		return err
	}
	h.seat = reply.Seat
	h.active.Store(reply.On)
	return nil
}

func (h *Holder) Seat() string { return h.seat }

func (h *Holder) Active() bool { return h.active.Load() }

func (h *Holder) TakeDevice(path string) (TakenDevice, error) {
	reply, fds, err := h.call(HolderMsg{Op: OpTake, Path: path})
	if err != nil {
		return TakenDevice{}, err
	}
	if len(fds) != 1 {
		return TakenDevice{}, fmt.Errorf("session: the holder took %s with %d fds", path, len(fds))
	}
	return TakenDevice{FD: fds[0], Device: Device{Major: reply.Major, Minor: reply.Minor}, Inactive: reply.Inactive}, nil
}

func (h *Holder) ReleaseDevice(d Device) error {
	_, _, err := h.call(HolderMsg{Op: OpRelease, Major: d.Major, Minor: d.Minor})
	return err
}

func (h *Holder) InhibitLidSwitch() (*os.File, error) {
	_, fds, err := h.call(HolderMsg{Op: OpInhibit})
	if err != nil {
		return nil, err
	}
	if len(fds) != 1 {
		return nil, fmt.Errorf("session: the holder took the inhibitor with %d fds", len(fds))
	}
	return os.NewFile(uintptr(fds[0]), "logind-lid-inhibitor"), nil
}

func (h *Holder) LidClosed() (bool, error) {
	reply, _, err := h.call(HolderMsg{Op: OpLid})
	return reply.On, err
}

func (h *Holder) Sleep(action logind.PowerAction) error {
	_, _, err := h.call(HolderMsg{Op: OpPower, Power: action})
	return err
}

func (h *Holder) SwitchTo(vt uint32) error {
	_, _, err := h.call(HolderMsg{Op: OpSwitchTo, VT: vt})
	return err
}

func (h *Holder) Close() error {
	return nil
}

type Successor struct {
	Binary           string
	Args             []string
	Handover, Stderr int
}

func (h *Holder) Spawn(s Successor, exited func()) (int, error) {
	reply, _, err := h.request(HolderMsg{Op: OpSpawn, Binary: s.Binary, Args: s.Args}, exited, s.Handover, s.Stderr)
	return reply.PID, err
}

func (h *Holder) Commit() error {
	_, _, err := h.call(HolderMsg{Op: OpCommit, PID: os.Getpid()})
	return err
}
