package script

import (
	"fmt"
	"strings"
	"sync"

	"github.com/JorgeIba/Hurion/app/dispatcher"
	"github.com/sirupsen/logrus"
)

// collector is a list that is safe for concurrent use.
type collector[T any] struct {
	mu    sync.Mutex
	items []T
}

func (c *collector[T]) add(item T) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.items = append(c.items, item)
}

// Drain returns everything added since the previous Drain and empties the collector.
func (c *collector[T]) Drain() []T {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := c.items
	c.items = nil
	return out
}

// EventRecorder collects the events the bot emitted.
type EventRecorder struct {
	collector[dispatcher.OutputEvent]
}

func NewEventRecorder() *EventRecorder { return &EventRecorder{} }

func (r *EventRecorder) Record(ev dispatcher.OutputEvent) { r.add(ev) }

// PanicCollector collects recovered panics. Report matches bot.PanicReporter.
type PanicCollector struct{ collector[string] }

func NewPanicCollector() *PanicCollector { return &PanicCollector{} }

func (p *PanicCollector) Report(source string, recovered any) {
	p.add(fmt.Sprintf("panic in %s: %v", source, recovered))
}

// LogCapture is a logrus hook that keeps Error, Fatal and Panic entries.
type LogCapture struct{ collector[string] }

func NewLogCapture() *LogCapture { return &LogCapture{} }

func (l *LogCapture) Levels() []logrus.Level {
	return []logrus.Level{logrus.ErrorLevel, logrus.FatalLevel, logrus.PanicLevel}
}

func (l *LogCapture) Fire(entry *logrus.Entry) error {
	// Several call sites end their log messages with a newline.
	msg := strings.TrimRight(entry.Message, "\r\n")
	if err, ok := entry.Data[logrus.ErrorKey]; ok {
		msg = fmt.Sprintf("%s (error: %v)", msg, err)
	}
	l.add(msg)
	return nil
}
