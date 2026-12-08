package script

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JorgeIba/Hurion/app/authorization"
	"github.com/JorgeIba/Hurion/app/bootstrap"
	"github.com/JorgeIba/Hurion/app/bot"
	"github.com/JorgeIba/Hurion/app/data"
	"github.com/JorgeIba/Hurion/app/dispatcher"
	"github.com/JorgeIba/Hurion/app/logger"
	"github.com/JorgeIba/Hurion/app/services"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Every test below that calls NewMockEnv is a top-level test WITHOUT t.Parallel() (and so are its
// subtests): the error-log capture is a hook on the process-global logger.Log. Go runs all
// non-parallel top-level tests before resuming the parallel ones, so they never overlap.

const scriptPreamble = `{"type": "setup_alias", "user_id": "2000", "alias": "mentor_pedro"}
{"type": "setup_alias", "user_id": "3000", "alias": "student_luis"}
{"type": "setup_alias", "user_id": "4000", "alias": "student_maria"}
{"type": "setup_roles", "user_id": "mentor_pedro", "roles": ["mentor_role"]}
{"type": "setup_roles", "user_id": "student_luis", "roles": ["student_role"]}
{"type": "setup_roles", "user_id": "student_maria", "roles": ["student_role"]}
{"type": "setup_channel", "alias": "basicos", "channel_id": "123456"}
{"type": "command", "command": "!add_problem basics http://leetcode.com/p1 Easy Arrays - Two Sum", "executor_id": "mentor_pedro", "channel_id": "#basicos"}
`

func testConfig() bootstrap.Config {
	return bootstrap.Config{
		GuildID:      "guild_1",
		AdminRoleID:  "admin_role",
		MentorRoleID: "mentor_role",
		Classes: []bootstrap.ClassConfig{{
			Code: "basics", Name: "Basics", RoomIDs: []string{"123456"}, RoleIDs: []string{"student_role"},
		}},
	}
}

func newTestEnv(t *testing.T) (*MockEnv, *bytes.Buffer) {
	t.Helper()
	var out bytes.Buffer
	env, err := NewMockEnv(MockEnvConfig{Config: testConfig(), Seed: true, Out: &out})
	require.NoError(t, err)
	t.Cleanup(env.Close)
	return env, &out
}

func writeScript(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "script.jsonl")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	return path
}

func TestMockRunner_HappyPath(t *testing.T) {
	env, out := newTestEnv(t)

	path := writeScript(t, scriptPreamble+`{"type": "expect", "kind": "message", "contains": ["Problem ID: `+"`1`"+`"], "not_contains": "Unexpected error", "count": 1}
{"type": "check", "problem_exists": {"id": 1}}
{"type": "command", "command": "!ac 1", "executor_id": "student_luis", "channel_id": "#basicos", "ref": "p1"}
{"type": "expect", "kind": "reaction", "target": "p1", "reactions": ["✅", "❌"]}
{"type": "check", "pending_proposal": {"target": "last_command", "user": "student_luis", "problem": 1}}
{"type": "reaction", "emoji": "✅", "target": "p1", "executor_id": "mentor_pedro"}
{"type": "expect", "kind": "reaction", "target": "mock_msg_2", "reactions": ["🎈"], "removed": ["✅", "❌"]}
{"type": "check", "solved": {"user": "student_luis", "problem": 1}}
{"type": "check", "not_solved": {"user": "student_maria", "problem": 1}}
{"type": "check", "no_pending_proposal": {"target": "p1"}}
{"type": "reaction", "emoji": "✅", "target": "p1", "executor_id": "mentor_pedro"}
{"type": "expect", "none": true}
`)
	require.NoError(t, env.Runner.RunScript(path))
	assert.Contains(t, out.String(), "PASS "+path)
	assert.Contains(t, out.String(), `  event: {"kind":"reaction","channel_id":"123456","target":"mock_msg_2","reactions":["🎈"],"removed":["✅","❌"]}`)
}

func TestMockRunner_StepFailures(t *testing.T) {
	tests := []struct {
		name         string
		steps        string
		wantExpected string
		wantActual   string
	}{
		{
			name:         "expect contains mismatch",
			steps:        `{"type": "expect", "kind": "message", "contains": "no such text"}`,
			wantExpected: `contains=["no such text"]`,
			wantActual:   "none satisfying",
		},
		{
			name:         "expect none with output",
			steps:        `{"type": "expect", "none": true}`,
			wantExpected: "none",
			wantActual:   "1 matching event(s)",
		},
		{
			name:         "expect kind with no match",
			steps:        `{"type": "expect", "kind": "reaction"}`,
			wantExpected: "kind=reaction",
			wantActual:   "no matching event (the step produced 1 event(s))",
		},
		{
			name:         "expect count mismatch",
			steps:        `{"type": "expect", "kind": "message", "count": 2}`,
			wantExpected: "count=2",
			wantActual:   "1 matching event(s)",
		},
		{
			name:         "expect not_contains violated",
			steps:        `{"type": "expect", "not_contains": "was added correctly"}`,
			wantExpected: `not_contains=["was added correctly"]`,
			wantActual:   `contains "was added correctly"`,
		},
		{
			name:         "check solved is false",
			steps:        `{"type": "check", "solved": {"user": "student_luis", "problem": 1}}`,
			wantExpected: "solved user=student_luis problem=1",
			wantActual:   "solved problem 1: false",
		},
		{
			name:         "check pending proposal missing",
			steps:        `{"type": "check", "pending_proposal": {"target": "last_command"}}`,
			wantExpected: "pending_proposal",
			wantActual:   "no pending proposal for message mock_msg_1",
		},
		{
			name:         "check problem missing",
			steps:        `{"type": "check", "problem_exists": {"id": 77}}`,
			wantExpected: "problem_exists id=77",
			wantActual:   "problem 77 exists: false",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env, out := newTestEnv(t)
			path := writeScript(t, scriptPreamble+tt.steps+"\n"+
				`{"type": "command", "command": "!never_reached", "executor_id": "mentor_pedro", "channel_id": "#basicos"}`+"\n")

			err := env.Runner.RunScript(path)

			var failed *StepFailedError
			require.True(t, errors.As(err, &failed), "got %v", err)
			assert.Equal(t, 1, ExitCode(err))
			assert.Equal(t, 9, failed.Line)
			assert.Equal(t, strings.TrimSpace(tt.steps), failed.Step)
			assert.Contains(t, failed.Expected, tt.wantExpected)
			assert.Contains(t, failed.Actual, tt.wantActual)

			report := out.String()
			assert.Contains(t, report, "FAILED "+path+":9")
			assert.Contains(t, report, "expected: "+failed.Expected)
			assert.Contains(t, report, `"content":"Problem `+"`Two Sum`")
			assert.Contains(t, report, "FAIL "+path)
			assert.NotContains(t, report, "never_reached", "the script must stop at the first failure")
		})
	}
}

func TestMockRunner_InvalidScripts(t *testing.T) {
	tests := []struct {
		name    string
		line    string // appended after eight valid lines (the last one is a command); the error is on its last line
		wantMsg string
	}{
		{"bad json", `{"type": "command"`, "failed to parse JSON"},
		{"unknown type", `{"type": "teleport"}`, `unknown instruction type "teleport"`},
		{"unknown field", `{"type": "expect", "none": true, "nonee": true}`, "unknown field"},
		{"trailing content", `{"type": "expect", "none": true} {"type": "expect"}`, "unexpected content after the JSON object"},
		{"unknown executor alias", `{"type": "command", "command": "!help", "executor_id": "ghost", "channel_id": "#basicos"}`, "executor ID 'ghost' is not registered as an alias"},
		{"unknown reaction executor alias", `{"type": "reaction", "emoji": "✅", "target": "last_command", "executor_id": "ghost"}`, "executor ID 'ghost' is not registered"},
		{"unregistered channel alias", `{"type": "command", "command": "!help", "executor_id": "mentor_pedro", "channel_id": "#nowhere"}`, `channel alias "#nowhere" is not registered`},
		{"empty command", `{"type": "command", "command": "  ", "executor_id": "mentor_pedro"}`, "requires a non-empty 'command'"},
		{"undefined ref target", `{"type": "reaction", "emoji": "✅", "target": "typo", "executor_id": "mentor_pedro"}`, `unknown target "typo"`},
		{"raw message not issued yet", `{"type": "expect", "target": "mock_msg_9"}`, "has not been issued yet"},
		{"last_bot_message", `{"type": "expect", "target": "last_bot_message"}`, "not supported yet"},
		{"last_modal", `{"type": "reaction", "emoji": "✅", "target": "last_modal", "executor_id": "mentor_pedro"}`, "not supported yet"},
		{"duplicate ref", `{"type": "command", "command": "!help", "executor_id": "mentor_pedro", "channel_id": "#basicos", "ref": "a"}` + "\n" +
			`{"type": "command", "command": "!help", "executor_id": "mentor_pedro", "channel_id": "#basicos", "ref": "a"}`, `duplicate ref "a"`},
		{"reserved ref", `{"type": "command", "command": "!help", "executor_id": "mentor_pedro", "channel_id": "#basicos", "ref": "last_command"}`, "reserved"},
		{"raw-looking ref", `{"type": "command", "command": "!help", "executor_id": "mentor_pedro", "channel_id": "#basicos", "ref": "mock_msg_3"}`, "looks like a raw message ID"},
		{"badly spelled ref", `{"type": "command", "command": "!help", "executor_id": "mentor_pedro", "channel_id": "#basicos", "ref": "has space"}`, "invalid ref"},
		{"ref on non-command", `{"type": "expect", "none": true, "ref": "x"}`, "'ref' is only valid on command steps"},
		{"invalid kind", `{"type": "expect", "kind": "toast"}`, `unknown kind "toast"`},
		{"none with contains", `{"type": "expect", "none": true, "contains": "x"}`, "cannot be combined"},
		{"count below one", `{"type": "expect", "count": 0}`, "'count' must be at least 1"},
		{"empty contains string", `{"type": "expect", "contains": [""]}`, "must not contain empty strings"},
		{"empty expect", `{"type": "expect"}`, "expect needs at least one of"},
		{"check without block", `{"type": "check"}`, "exactly one of"},
		{"check with two blocks", `{"type": "check", "solved": {"user": "student_luis", "problem": 1}, "problem_exists": {"id": 1}}`, "exactly one of"},
		{"check unknown user", `{"type": "check", "solved": {"user": "ghost", "problem": 1}}`, `check user "ghost" is not a registered alias`},
		{"check bad problem id", `{"type": "check", "problem_exists": {"id": 0}}`, "positive problem ID"},
		{"reaction without emoji", `{"type": "reaction", "target": "last_command", "executor_id": "mentor_pedro"}`, "requires a non-empty 'emoji'"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env, out := newTestEnv(t)
			// The first command is valid: if validation were not up front it would run before the error is found.
			path := writeScript(t, scriptPreamble+tt.line+"\n")

			err := env.Runner.RunScript(path)

			var invalid *InvalidScriptError
			require.True(t, errors.As(err, &invalid), "got %v", err)
			assert.Equal(t, 2, ExitCode(err))
			wantLine := 9 + strings.Count(tt.line, "\n")
			assert.Equal(t, wantLine, invalid.Line)
			assert.Contains(t, invalid.Msg, tt.wantMsg)
			assert.Contains(t, out.String(), fmt.Sprintf("INVALID %s:%d:", path, wantLine))
			assert.NotContains(t, out.String(), "[BOT", "nothing may execute when the script is invalid")
			assert.NotContains(t, out.String(), "[line", "nothing may execute when the script is invalid")
			assert.Empty(t, env.Events.Drain())
		})
	}
}

func TestMockRunner_ExpectBeforeAnyAction(t *testing.T) {
	env, _ := newTestEnv(t)
	path := writeScript(t, `{"type": "expect", "none": true}`+"\n")

	err := env.Runner.RunScript(path)

	var invalid *InvalidScriptError
	require.True(t, errors.As(err, &invalid))
	assert.Contains(t, invalid.Msg, "needs an earlier command or reaction")
}

func TestMockRunner_UnreadableScript(t *testing.T) {
	env, _ := newTestEnv(t)
	err := env.Runner.RunScript(filepath.Join(t.TempDir(), "missing.jsonl"))

	var invalid *InvalidScriptError
	require.True(t, errors.As(err, &invalid))
	assert.Equal(t, 2, ExitCode(err))
	assert.Equal(t, 0, invalid.Line)
	assert.Contains(t, invalid.Msg, "failed to open script file")
}

func TestMockRunner_OverlongLineIsInvalid(t *testing.T) {
	env, _ := newTestEnv(t)
	path := writeScript(t, `{"type": "command", "command": "`+strings.Repeat("a", maxScriptLineBytes+10)+`"}`+"\n")

	err := env.Runner.RunScript(path)

	var invalid *InvalidScriptError
	require.True(t, errors.As(err, &invalid))
	assert.Equal(t, 2, ExitCode(err))
	assert.Contains(t, invalid.Msg, "error reading script file")
}

func TestMockRunner_ErrorLogsAreReportedAndNeverFailAStep(t *testing.T) {
	env, out := newTestEnv(t)

	// A student granting an AC is denied: the bot logs an error but the scenario expects the denial.
	path := writeScript(t, scriptPreamble+`{"type": "command", "command": "!ac @student_maria 1", "executor_id": "student_luis", "channel_id": "#basicos"}
{"type": "expect", "kind": "message", "contains": "mentor or admin role is required"}
{"type": "expect", "kind": "message", "contains": "this text is not there"}
`)
	err := env.Runner.RunScript(path)

	var failed *StepFailedError
	require.True(t, errors.As(err, &failed))
	assert.Equal(t, 11, failed.Line)
	require.NotEmpty(t, failed.ErrorLogs)
	assert.Contains(t, failed.ErrorLogs[0], "permission denied")
	assert.Contains(t, out.String(), "  error log: Service Error: (code 403) permission denied")
	assert.Contains(t, out.String(), "error logs:")
	assert.Contains(t, out.String(), "[line 10] expect kind=message contains=[\"mentor or admin role is required\"] PASS")
}

func TestMockRunner_OutputIsDeterministic(t *testing.T) {
	script := scriptPreamble + `{"type": "command", "command": "!ac 1", "executor_id": "student_luis", "channel_id": "#basicos", "ref": "p1"}
{"type": "reaction", "emoji": "✅", "target": "p1", "executor_id": "mentor_pedro"}
{"type": "command", "command": "!list", "executor_id": "student_luis", "channel_id": "#basicos"}
{"type": "check", "solved": {"user": "student_luis", "problem": 1}}
`
	path := writeScript(t, script) // same path for both runs: it appears in the PASS line
	runOnce := func(t *testing.T) string {
		env, out := newTestEnv(t)
		require.NoError(t, env.Runner.RunScript(path))
		return out.String()
	}

	first := runOnce(t)
	second := runOnce(t)
	assert.Equal(t, first, second)
	assert.NotContains(t, first, "time=", "no timestamps in the step output")
}

func TestMockEnv_CloseRestoresLoggerHooks(t *testing.T) {
	logger.Init()
	count := func() map[logrus.Level]int {
		counts := map[logrus.Level]int{}
		for level, hooks := range logger.Log.Hooks {
			counts[level] = len(hooks)
		}
		return counts
	}
	before := count()

	env, err := NewMockEnv(MockEnvConfig{Config: testConfig(), Out: &bytes.Buffer{}})
	require.NoError(t, err)
	during := count()
	assert.Equal(t, before[logrus.ErrorLevel]+1, during[logrus.ErrorLevel])
	assert.Equal(t, before[logrus.InfoLevel], during[logrus.InfoLevel])

	env.Close()
	assert.Equal(t, before, count())

	env.Close() // idempotent
	assert.Equal(t, before, count())
}

func TestMockEnv_UsesAnIsolatedInMemoryDatabase(t *testing.T) {
	first, _ := newTestEnv(t)
	require.NoError(t, first.Runner.RunScript(writeScript(t, scriptPreamble)))
	_, err := first.DB.GetProblemByID(1)
	require.NoError(t, err)

	second, _ := newTestEnv(t)
	_, err = second.DB.GetProblemByID(1)
	assert.Error(t, err, "a second environment must start empty")
}

// panickingSender stands in for a bot dependency that blows up while handling an event.
type panickingSender struct{}

func (panickingSender) Send(dispatcher.MessageResponse) { panic("boom from sender") }

// This test builds its own bot and installs no log hook, so it may run in parallel.
func TestMockRunner_HandlerPanicFailsTheStep(t *testing.T) {
	t.Parallel()

	db, err := data.NewDB(&data.DBConfig{DBPath: ":memory:", DBType: data.Test})
	require.NoError(t, err)
	defer db.CloseDB()

	provider := NewFakeDiscordProvider()
	svcs := services.NewServices(db, authorization.New(authorization.NewDiscordRoleSource(provider, "guild_1"), "admin_role", "mentor_role", nil))
	events, panics := NewEventRecorder(), NewPanicCollector()
	appBot := bot.NewBot(svcs, provider, panickingSender{}, nil, bot.BotConfig{GuildID: "guild_1", PanicReporter: panics.Report})
	var out bytes.Buffer
	runner := NewRunner(RunnerConfig{Bot: appBot, Provider: provider, GuildID: "guild_1", Mock: true, Events: events, Store: db, Panics: panics, Out: &out})

	path := writeScript(t, `{"type": "setup_alias", "user_id": "1000", "alias": "admin"}
{"type": "command", "command": "!help", "executor_id": "admin", "channel_id": "c1"}
{"type": "expect", "none": true}
`)
	err = runner.RunScript(path)

	var failed *StepFailedError
	require.True(t, errors.As(err, &failed), "got %v", err)
	assert.Equal(t, 1, ExitCode(err))
	assert.Equal(t, 2, failed.Line)
	assert.Equal(t, "no panic", failed.Expected)
	require.Len(t, failed.Panics, 1)
	assert.Contains(t, failed.Panics[0], "boom from sender")
	assert.Contains(t, out.String(), "panics:")
}

// Rejected before anything runs, so no bot, hook or database is involved: safe in parallel.
func TestRunner_MockOnlyStepsAreRejectedInOnlineMode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		line string
	}{
		{"reaction", `{"type": "reaction", "emoji": "✅", "target": "last_command", "executor_id": "a"}`},
		{"expect", `{"type": "expect", "none": true}`},
		{"check", `{"type": "check", "problem_exists": {"id": 1}}`},
		{"ref", `{"type": "command", "command": "!help", "executor_id": "a", "ref": "x"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			runner := NewRunner(RunnerConfig{Provider: NewFakeDiscordProvider(), GuildID: "guild_1", Out: &bytes.Buffer{}})
			path := writeScript(t, `{"type": "setup_alias", "user_id": "1", "alias": "a"}`+"\n"+tt.line+"\n")

			err := runner.RunScript(path)

			var invalid *InvalidScriptError
			require.True(t, errors.As(err, &invalid), "got %v", err)
			assert.Equal(t, 2, ExitCode(err))
			assert.Contains(t, invalid.Msg, "only supported in Mock Script Mode")
		})
	}
}

func TestRunner_OnlineModeDecodingStaysLenient(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	sender := &mockMessageSender{}
	db, err := data.NewDB(&data.DBConfig{DBPath: ":memory:", DBType: data.Test})
	require.NoError(t, err)
	defer db.CloseDB()
	provider := NewFakeDiscordProvider()
	svcs := services.NewServices(db, authorization.New(authorization.NewDiscordRoleSource(provider, "guild_1"), "admin_role", "mentor_role", nil))
	appBot := bot.NewBot(svcs, provider, sender, nil, bot.BotConfig{GuildID: "guild_1"})
	runner := NewRunner(RunnerConfig{Bot: appBot, Provider: provider, GuildID: "guild_1", Out: &out})

	path := writeScript(t, `{"type": "setup_alias", "user_id": "1", "alias": "a", "stray_field": 1}
{"type": "command", "command": "!help", "executor_id": "a", "channel_id": "c1"}
`)
	require.NoError(t, runner.RunScript(path))
	assert.Len(t, sender.sent, 1)
	assert.Contains(t, out.String(), "PASS "+path+" (2 steps)")
}

func TestStringListUnmarshal(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    StringList
		wantErr bool
	}{
		{"single string", `"a"`, StringList{"a"}, false},
		{"array", `["a","b"]`, StringList{"a", "b"}, false},
		{"empty array", `[]`, StringList{}, false},
		{"null", `null`, nil, false},
		{"number", `3`, nil, true},
		{"array of numbers", `[1]`, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var got StringList
			err := json.Unmarshal([]byte(tt.input), &got)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestExitCode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  error
		want int
	}{
		{"nil", nil, 0},
		{"invalid script", &InvalidScriptError{Path: "p", Line: 1, Msg: "m"}, 2},
		{"wrapped invalid script", errors.Join(errors.New("ctx"), &InvalidScriptError{Msg: "m"}), 2},
		{"step failed", &StepFailedError{Path: "p", Line: 1}, 1},
		{"other error", errors.New("boom"), 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, ExitCode(tt.err))
		})
	}
}

func TestStepFailedErrorReportPrintsEventsUnescaped(t *testing.T) {
	t.Parallel()

	err := &StepFailedError{
		Path: "s.jsonl", Line: 7, Step: `{"type":"expect"}`, Expected: "x", Actual: "y",
		Events:    []dispatcher.OutputEvent{{Kind: "message", Content: "hi <@3000> & more"}},
		ErrorLogs: []string{"bad thing"},
		Panics:    []string{"panic in x: boom"},
	}
	report := err.Report()

	assert.Contains(t, report, "FAILED s.jsonl:7")
	assert.Contains(t, report, `{"kind":"message","content":"hi <@3000> & more"}`)
	assert.Contains(t, report, "bad thing")
	assert.Contains(t, report, "panic in x: boom")
	assert.Contains(t, err.Error(), "s.jsonl:7")
}

func TestLogCaptureKeepsOnlyErrors(t *testing.T) {
	t.Parallel()

	logger := logrus.New()
	logger.SetOutput(&bytes.Buffer{})
	capture := NewLogCapture()
	logger.AddHook(capture)

	logger.Info("ignored")
	logger.Warn("ignored too")
	logger.WithError(errors.New("cause")).Error("failed\n")

	assert.Equal(t, []string{"failed (error: cause)"}, capture.Drain())
	assert.Empty(t, capture.Drain())
}
