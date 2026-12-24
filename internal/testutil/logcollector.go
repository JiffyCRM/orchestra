// Package testutil holds shared test support for Orchestra packages.
// It is imported only by _test.go files.
package testutil

import (
	"context"
	"log/slog"
	"sync"
)

// LogCollector is an slog.Handler capturing records for assertions.
// constructed via NewLogCollector; reads go through Records/Find/Attr.
type LogCollector struct {
	mu      sync.Mutex
	records []slog.Record
}

// NewLogCollector creates an empty capturing handler.
// Input: none. Output: a collector capturing every level.
func NewLogCollector() *LogCollector {
	return &LogCollector{}
}

// Enabled always reports true so trace records are captured too.
// Input: any level. Output: always true.
func (c *LogCollector) Enabled(context.Context, slog.Level) bool { return true }

// Handle appends a clone of the record.
// Inputs: ctx and the record. Output: nil error.
func (c *LogCollector) Handle(_ context.Context, r slog.Record) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.records = append(c.records, r.Clone())
	return nil
}

// WithAttrs returns the collector unchanged (attrs are not used in tests).
// Inputs: attrs. Output: the collector itself.
func (c *LogCollector) WithAttrs([]slog.Attr) slog.Handler { return c }

// WithGroup returns the collector unchanged (groups are not used in tests).
// Inputs: name. Output: the collector itself.
func (c *LogCollector) WithGroup(string) slog.Handler { return c }

// Records returns a copy of the captured records in emission order.
// Input: none. Output: the records.
func (c *LogCollector) Records() []slog.Record {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]slog.Record, len(c.records))
	copy(out, c.records)
	return out
}

// Find returns records whose message matches exactly.
// Inputs: records and the slog message. Output: matching records.
func Find(records []slog.Record, message string) []slog.Record {
	var matched []slog.Record
	for _, r := range records {
		if r.Message == message {
			matched = append(matched, r)
		}
	}
	return matched
}

// FindByAttr returns records matching message and attr key/value.
// Inputs: records, message, attr key, and expected attr value (as string).
// Output: matching records.
func FindByAttr(records []slog.Record, message, key, value string) []slog.Record {
	var matched []slog.Record
	for _, r := range Find(records, message) {
		if Attr(r, key) == value {
			matched = append(matched, r)
		}
	}
	return matched
}

// Attr returns the string form of a record attr, or "" when absent.
// Inputs: the record and attr key. Output: the attr value as a string.
func Attr(r slog.Record, key string) string {
	value := ""
	r.Attrs(func(a slog.Attr) bool {
		if a.Key == key {
			value = a.Value.String()
			return false
		}
		return true
	})
	return value
}
