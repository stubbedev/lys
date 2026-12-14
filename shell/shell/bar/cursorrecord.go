package bar

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// lysLoginCommand is lys-login's CLI, which speaks to its display
// manager.
const lysLoginCommand = "lys-login"

// lysLoginTimeout bounds a lys-login command: one exchange on the
// display manager's socket.
const lysLoginTimeout = 10 * time.Second

// lysLogin runs `lys-login subcommand` with the shell's environment. The
// error carries the command's stderr; without lys-login's display
// manager (greetd, or no lys-login at all) that is the normal outcome.
func lysLogin(ctx context.Context, subcommand string) error {
	ctx, cancel := context.WithTimeout(ctx, lysLoginTimeout)
	defer cancel()
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, lysLoginCommand, subcommand) //nolint:gosec // one of lys-login's subcommands this file names
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return fmt.Errorf("%s %s: %w: %s", lysLoginCommand, subcommand, err, msg)
		}
		return fmt.Errorf("%s %s: %w", lysLoginCommand, subcommand, err)
	}
	return nil
}

// recordCursor hands the session's cursor to lys-login's display
// manager for the next greeter: `lys-login record-cursor` reads
// XCURSOR_THEME and XCURSOR_SIZE (else HYPRCURSOR_SIZE) from the
// environment it inherits from the shell.
func recordCursor(ctx context.Context) error {
	if err := lysLogin(ctx, "record-cursor"); err != nil {
		return fmt.Errorf("cursor record: %w", err)
	}
	return nil
}

// switchUser asks lys-login's display manager to start a greeter on a
// free VT, keeping this session running, locked: `lys-login
// switch-user`. Nil while lys-login is not on the path lookPath reads.
func switchUser(lookPath func(string) (string, error)) func(ctx context.Context) error {
	if _, err := lookPath(lysLoginCommand); err != nil {
		return nil
	}
	return func(ctx context.Context) error { return lysLogin(ctx, "switch-user") }
}
