package main

import (
	"errors"
	"io"
	"log/slog"
	"testing"
)

func TestABadPolicyFailsOnlyTheCommandsThatManageDevices(t *testing.T) {
	getenv := func(key string) string {
		if key == "LYS_POWER_DEVICE_POLICY" {
			return "sometimes"
		}
		return ""
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	for _, command := range []string{"version", "--version", "help", "--help", "-h"} {
		if err := dispatch([]string{command}, getenv, log); err != nil {
			t.Errorf("lys-power %s under a bad LYS_POWER_DEVICE_POLICY = %v, want it to run", command, err)
		}
	}
	for _, command := range []string{"run", "once"} {
		if err := dispatch([]string{command}, getenv, log); !errors.Is(err, errConfiguration) {
			t.Errorf("lys-power %s under a bad LYS_POWER_DEVICE_POLICY = %v, want errConfiguration", command, err)
		}
	}
}

func TestAnUnknownCommandIsAUsageError(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	for _, command := range []string{"status", "predict", "full", "energy", "unexpected"} {
		if err := dispatch([]string{command}, func(string) string { return "" }, log); !errors.Is(err, errUnknownCommand) {
			t.Errorf("lys-power %s = %v, want errUnknownCommand", command, err)
		}
	}
}
