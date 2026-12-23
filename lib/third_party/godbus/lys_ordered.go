package dbus

import "sync"

// orderedLaneDepth bounds a lane's queue: past it the read loop waits
// for the lane, holding back the connection's input instead of growing.
const orderedLaneDepth = 256

// orderedKey names one method of one interface.
type orderedKey struct{ iface, member string }

// orderedLanes are the methods whose calls run in arrival order.
type orderedLanes struct {
	mu    sync.RWMutex
	lanes map[orderedKey]*Lane
}

// Lane runs the calls to the methods it was made for one at a time, each
// reply sent before the next call runs, and between two calls what Run is
// given.
type Lane struct {
	conn  *Conn
	calls chan *Message
	wake  chan struct{}

	mu    sync.Mutex
	tasks []func()
	ended bool
}

// DispatchInOrder runs the calls to iface's members one at a time, in
// the order they arrive, on one goroutine for the set; every other call
// still runs on a goroutine of its own. A caller that does not wait for
// each reply (xdg-desktop-portal forwarding input) relies on it: calls
// dispatched each on its own goroutine race, so a later one can take
// effect first. Naming a member that already has a lane joins that
// lane, so exporting an interface again starts no second one. The lane
// ends with the connection.
func (conn *Conn) DispatchInOrder(iface string, members ...string) *Lane {
	conn.ordered.mu.Lock()
	defer conn.ordered.mu.Unlock()
	if conn.ordered.lanes == nil {
		conn.ordered.lanes = map[orderedKey]*Lane{}
	}
	var lane *Lane
	for _, m := range members {
		if l, ok := conn.ordered.lanes[orderedKey{iface, m}]; ok {
			lane = l
		}
	}
	fresh := lane == nil
	if fresh {
		lane = &Lane{conn: conn, calls: make(chan *Message, orderedLaneDepth), wake: make(chan struct{}, 1)}
	}
	for _, m := range members {
		conn.ordered.lanes[orderedKey{iface, m}] = lane
	}
	if fresh {
		conn.own.start(lane.run)
	}
	return lane
}

// Run has the lane run task once, after the call and the tasks it has
// begun or been given and before any call it has not begun: what task
// sends reaches a peer after the replies to the calls before it and ahead
// of those to the calls after it. Run waits for none of that. A task must
// not wait for a call to the lane. Tasks a connection that closes had
// left still run, so that what they send fails with ErrClosed; Run
// returns ErrClosed, and does not run task, after that.
func (l *Lane) Run(task func()) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.ended {
		return ErrClosed
	}
	l.tasks = append(l.tasks, task)
	if len(l.tasks) == 1 {
		select {
		case l.wake <- struct{}{}:
		default:
		}
	}
	return nil
}

func (l *Lane) run() {
	for {
		select {
		case <-l.conn.ctx.Done():
			for !l.end() {
				l.runTasks()
			}
			return
		case <-l.wake:
			l.runTasks()
		case msg := <-l.calls:
			l.runTasks()
			l.conn.handleCall(msg)
		}
	}
}

// end has Run refuse tasks from now on, unless some are left.
func (l *Lane) end() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.ended = len(l.tasks) == 0
	return l.ended
}

func (l *Lane) runTasks() {
	l.mu.Lock()
	tasks := l.tasks
	l.tasks = nil
	l.mu.Unlock()
	for _, task := range tasks {
		l.conn.own.outside(task)
	}
}

// dispatchCall hands a method call to its ordered lane, or to a
// goroutine of its own when it has none.
func (conn *Conn) dispatchCall(msg *Message) {
	iface, _ := msg.Headers[FieldInterface].value.(string)
	member, _ := msg.Headers[FieldMember].value.(string)
	conn.ordered.mu.RLock()
	lane := conn.ordered.lanes[orderedKey{iface, member}]
	conn.ordered.mu.RUnlock()
	if lane == nil {
		conn.own.start(func() { conn.handleCall(msg) })
		return
	}
	select {
	case lane.calls <- msg:
	case <-conn.ctx.Done():
	}
}
