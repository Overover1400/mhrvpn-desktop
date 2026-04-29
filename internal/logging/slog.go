// Package logging wires up structured logging with a ring-buffer sink
// the UI can subscribe to.
package logging

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"
)

// New builds an slog.Logger that writes colored output to stderr AND
// pushes records into the global ring buffer.
func New(level string) *slog.Logger {
	lvl := parseLevel(level)
	h := &uiHandler{
		level: lvl,
		out:   os.Stderr,
		ring:  Ring,
		mu:    &sync.Mutex{},
	}
	return slog.New(h)
}

// uiHandler is a custom slog.Handler that does two things:
//   1. Pretty-prints to stderr with optional ANSI color.
//   2. Pushes a copy of every record into a ring buffer for the UI.
//
// mu is a *Mutex (not a value) because slog.Handler implementations are
// copied via WithAttrs / WithGroup and a sync.Mutex must not be copied
// after first use.
type uiHandler struct {
	level slog.Level
	out   io.Writer
	ring  *RingBuffer
	attrs []slog.Attr
	group string
	mu    *sync.Mutex
}

func (h *uiHandler) Enabled(_ context.Context, lvl slog.Level) bool {
	return lvl >= h.level
}

func (h *uiHandler) Handle(_ context.Context, r slog.Record) error {
	ts := r.Time.Format("15:04:05.000")
	lvl := levelLabel(r.Level)

	var sb strings.Builder
	sb.Grow(128)

	color, reset := levelColors(r.Level)
	if isTerminal(h.out) {
		sb.WriteString(color)
	}
	sb.WriteString("[" + ts + "] " + lvl + " ")
	if isTerminal(h.out) {
		sb.WriteString(reset)
	}
	sb.WriteString(r.Message)

	// Append attributes.
	r.Attrs(func(a slog.Attr) bool {
		sb.WriteString(" ")
		sb.WriteString(a.Key)
		sb.WriteString("=")
		sb.WriteString(formatValue(a.Value))
		return true
	})
	for _, a := range h.attrs {
		sb.WriteString(" ")
		sb.WriteString(a.Key)
		sb.WriteString("=")
		sb.WriteString(formatValue(a.Value))
	}

	line := sb.String()

	h.mu.Lock()
	fmt.Fprintln(h.out, line)
	h.mu.Unlock()

	// Push to ring (without ANSI color).
	plain := stripANSI(line)
	h.ring.Push(Entry{
		Time:    r.Time,
		Level:   lvl,
		Message: plain,
	})
	return nil
}

func (h *uiHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	nh := *h
	nh.attrs = append(append([]slog.Attr{}, h.attrs...), attrs...)
	return &nh
}

func (h *uiHandler) WithGroup(name string) slog.Handler {
	nh := *h
	nh.group = name
	return &nh
}

func parseLevel(s string) slog.Level {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "DEBUG":
		return slog.LevelDebug
	case "WARN", "WARNING":
		return slog.LevelWarn
	case "ERROR":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func levelLabel(l slog.Level) string {
	switch {
	case l <= slog.LevelDebug:
		return "DEBUG"
	case l < slog.LevelWarn:
		return "INFO "
	case l < slog.LevelError:
		return "WARN "
	default:
		return "ERROR"
	}
}

func levelColors(l slog.Level) (color, reset string) {
	reset = "\x1b[0m"
	switch {
	case l <= slog.LevelDebug:
		return "\x1b[90m", reset // gray
	case l < slog.LevelWarn:
		return "\x1b[36m", reset // cyan
	case l < slog.LevelError:
		return "\x1b[33m", reset // yellow
	default:
		return "\x1b[31m", reset // red
	}
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

func formatValue(v slog.Value) string {
	if v.Kind() == slog.KindTime {
		return v.Time().Format(time.RFC3339)
	}
	return v.String()
}

// stripANSI removes ESC[...m sequences from s.
func stripANSI(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	i := 0
	for i < len(s) {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && s[j] != 'm' {
				j++
			}
			if j < len(s) {
				i = j + 1
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}
