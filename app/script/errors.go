package script

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/JorgeIba/Hurion/app/dispatcher"
)

// Process exit codes of a script run. Environment setup failures (bad config, DB errors) exit 1 as well.
const (
	ExitOK            = 0
	ExitStepFailed    = 1
	ExitInvalidScript = 2
)

// InvalidScriptError means the script is unreadable or malformed. Nothing was executed. Exit code 2.
type InvalidScriptError struct {
	Path string
	Line int // 0 when the problem is not tied to a line (e.g. unreadable file)
	Msg  string
}

func (e *InvalidScriptError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("invalid script %s: line %d: %s", e.Path, e.Line, e.Msg)
	}
	return fmt.Sprintf("invalid script %s: %s", e.Path, e.Msg)
}

// StepFailedError means a step of a valid script did not hold. Exit code 1.
type StepFailedError struct {
	Path      string
	Line      int
	Step      string // the raw JSON line
	Expected  string
	Actual    string
	Events    []dispatcher.OutputEvent
	ErrorLogs []string
	Panics    []string
}

func (e *StepFailedError) Error() string {
	return fmt.Sprintf("step failed at %s:%d: expected %s, got %s", e.Path, e.Line, e.Expected, e.Actual)
}

// Report renders everything needed to understand the failure without rerunning the script.
func (e *StepFailedError) Report() string {
	var b strings.Builder
	fmt.Fprintf(&b, "FAILED %s:%d\n", e.Path, e.Line)
	fmt.Fprintf(&b, "  step:     %s\n", e.Step)
	fmt.Fprintf(&b, "  expected: %s\n", e.Expected)
	fmt.Fprintf(&b, "  actual:   %s\n", e.Actual)
	if len(e.Events) == 0 {
		b.WriteString("  events:   (none)\n")
	} else {
		b.WriteString("  events:\n")
		for _, ev := range e.Events {
			fmt.Fprintf(&b, "    %s\n", marshalEvent(ev))
		}
	}
	if len(e.ErrorLogs) > 0 {
		b.WriteString("  error logs:\n")
		for _, l := range e.ErrorLogs {
			fmt.Fprintf(&b, "    %s\n", l)
		}
	}
	if len(e.Panics) > 0 {
		b.WriteString("  panics:\n")
		for _, p := range e.Panics {
			fmt.Fprintf(&b, "    %s\n", p)
		}
	}
	return b.String()
}

// ExitCode maps a RunScript result to the process exit code: 0 pass, 1 step failed, 2 invalid script.
func ExitCode(err error) int {
	if err == nil {
		return ExitOK
	}
	if _, ok := errors.AsType[*InvalidScriptError](err); ok {
		return ExitInvalidScript
	}
	return ExitStepFailed
}

// marshalEvent renders an event as one compact JSON line without HTML escaping,
// so mentions such as <@3000> print exactly as the matchers see them.
func marshalEvent(ev dispatcher.OutputEvent) string {
	return marshalCompact(ev)
}

func marshalCompact(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return fmt.Sprintf("<unmarshalable: %v>", err)
	}
	return strings.TrimSuffix(buf.String(), "\n")
}
