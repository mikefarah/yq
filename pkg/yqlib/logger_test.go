package yqlib

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestDebugfEscapesNewlines(t *testing.T) {
	var output bytes.Buffer
	logger := newLogger()
	logger.SetLevel(slog.LevelDebug)
	logger.SetSlogger(slog.New(slog.NewTextHandler(&output, &slog.HandlerOptions{Level: slog.LevelDebug})))

	logger.Debugf("value: %s", "first\nforged log entry")

	if got := output.String(); strings.Count(got, "\n") != 1 || !strings.Contains(got, `first\nforged log entry`) {
		t.Fatalf("expected one log record with an escaped newline, got %q", got)
	}
}
