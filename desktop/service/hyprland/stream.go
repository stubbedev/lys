package hyprland

import (
	"bufio"
	"context"
	"fmt"
	"log"

	"github.com/stubbedev/lys/desktop/ipcsock"
)

// Events subscribes to the event socket and returns a stream of parsed
// events. The returned channel closes when the context is canceled or
// the compositor closes the socket. Lines that fail to parse are
// logged and dropped.
func (c *Connection) Events(ctx context.Context) (<-chan Event, error) {
	conn, err := ipcsock.Dial(c.eventPath)
	if err != nil {
		return nil, fmt.Errorf("hyprland: connect the event socket: %w", err)
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	out := make(chan Event, 64)
	go func() {
		defer stop()
		defer func() { _ = conn.Close() }()
		defer close(out)
		scanner := bufio.NewScanner(conn)
		scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		notify := ctx.Done()
		for {
			select {
			case <-notify:
				return
			default:
			}
			if !scanner.Scan() {
				if err := scanner.Err(); err != nil && ctx.Err() == nil {
					log.Printf("hyprland: read the event socket: %v", err)
				}
				return
			}
			ev, err := ParseEvent(scanner.Text())
			if err != nil {
				log.Print(err)
				continue
			}
			select {
			case out <- ev:
			case <-notify:
				return
			}
		}
	}()
	return out, nil
}
