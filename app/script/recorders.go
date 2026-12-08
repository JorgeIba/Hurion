package script

import (
	"fmt"
	"sync"

	"github.com/JorgeIba/Hurion/app/dispatcher"
	"github.com/sirupsen/logrus"
)

// EventRecorder collects the events the bot emitted. Safe for concurrent use.
type EventRecorder struct {
	mu     sync.Mutex
	events []dispatcher.OutputEvent
}

func NewEventRecorder() *EventRecorder { return &EventRecorder{} }

func (r *EventRecorder) Record(ev dispatcher.OutputEvent) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, ev)
}

// Drain returns everything recorded since the previous Drain and empties the recorder.
func (r *EventRecorder) Drain() []dispatcher.OutputEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.events
	r.events = nil
	return out
}

// PanicCollector collects recovered panics. Report matches dispatcher.PanicReporter.
type PanicCollector struct {
	mu     sync.Mutex
	panics []string
}

func NewPanicCollector() *PanicCollector { return &PanicCollector{} }

func (p *PanicCollector) Report(source string, recovered any) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.panics = append(p.panics, fmt.Sprintf("panic in %s: %v", source, recovered))
}

func (p *PanicCollector) Drain() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := p.panics
	p.panics = nil
	return out
}

// LogCapture is a logrus hook that keeps Error, Fatal and Panic entries.
type LogCapture struct {
	mu      sync.Mutex
	entries []string
}

func NewLogCapture() *LogCapture { return &LogCapture{} }

func (l *LogCapture) Levels() []logrus.Level {
	return []logrus.Level{logrus.ErrorLevel, logrus.FatalLevel, logrus.PanicLevel}
}

func (l *LogCapture) Fire(entry *logrus.Entry) error {
	msg := trimLine(entry.Message)
	if err, ok := entry.Data[logrus.ErrorKey]; ok {
		msg = fmt.Sprintf("%s (error: %v)", msg, err)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = append(l.entries, msg)
	return nil
}

func (l *LogCapture) Drain() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := l.entries
	l.entries = nil
	return out
}

// trimLine drops trailing newlines that several call sites put at the end of log messages.
func trimLine(s string) string {
	for len(s) > 0 && (s[len(s)-1] == '\n' || s[len(s)-1] == '\r') {
		s = s[:len(s)-1]
	}
	return s
}
