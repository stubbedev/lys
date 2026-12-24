package op

import "context"

type clientKey struct{}

// ForClient runs operations for a program and not for the person at a
// terminal. client is the name to show for it.
func ForClient(ctx context.Context, client string) context.Context {
	return context.WithValue(ctx, clientKey{}, client)
}

// ClientOf is the program that operations run for, and false for the person
// at a terminal.
func ClientOf(ctx context.Context) (client string, ok bool) {
	client, ok = ctx.Value(clientKey{}).(string)
	return client, ok
}
