package script

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/JorgeIba/Hurion/app/bot"
	"github.com/JorgeIba/Hurion/app/data"
	"github.com/JorgeIba/Hurion/app/dispatcher"
	"github.com/JorgeIba/Hurion/app/logger"
	"github.com/JorgeIba/Hurion/app/providers"
	"github.com/bwmarrin/discordgo"
)

const (
	InstructionTypeSetupAlias   = "setup_alias"
	InstructionTypeSetupRoles   = "setup_roles"
	InstructionTypeSetupChannel = "setup_channel"
	InstructionTypeCommand      = "command"
	InstructionTypeReaction     = "reaction"
	InstructionTypeExpect       = "expect"
	InstructionTypeCheck        = "check"
)

// StringList decodes either a JSON string or an array of strings.
type StringList []string

func (l *StringList) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "null" {
		*l = nil
		return nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var items []string
		if err := json.Unmarshal(data, &items); err != nil {
			return err
		}
		*l = items
		return nil
	}
	var single string
	if err := json.Unmarshal(data, &single); err != nil {
		return fmt.Errorf("expected a string or an array of strings: %w", err)
	}
	*l = []string{single}
	return nil
}

// UserProblemCheck is the body of the "solved" and "not_solved" checks.
type UserProblemCheck struct {
	User    string `json:"user"`
	Problem int64  `json:"problem"`
}

// ProposalCheck is the body of the "pending_proposal" and "no_pending_proposal" checks.
type ProposalCheck struct {
	Target  string `json:"target"`
	User    string `json:"user"`
	Problem *int64 `json:"problem"`
}

// ProblemCheck is the body of the "problem_exists" and "not_problem_exists" checks.
type ProblemCheck struct {
	ID int64 `json:"id"`
}

type ScriptInstruction struct {
	Type         string   `json:"type"` // setup_alias, setup_roles, setup_channel, command, reaction, expect or check
	Alias        string   `json:"alias"`
	UserID       string   `json:"user_id"`
	Command      string   `json:"command"`
	ExecutorID   string   `json:"executor_id"`
	ExecutorName string   `json:"executor_name"`
	ChannelID    string   `json:"channel_id"`
	Roles        []string `json:"roles"` // Only used in setup_roles

	// command
	Ref string `json:"ref"`

	// reaction (also uses ExecutorID, ExecutorName, ChannelID) and expect/check targets
	Emoji  string `json:"emoji"`
	Target string `json:"target"`

	// expect
	None        bool       `json:"none"`
	Kind        string     `json:"kind"`
	Contains    StringList `json:"contains"`
	NotContains StringList `json:"not_contains"`
	Count       *int       `json:"count"`
	Reactions   []string   `json:"reactions"`
	Removed     []string   `json:"removed"`

	// check (exactly one)
	Solved            *UserProblemCheck `json:"solved"`
	NotSolved         *UserProblemCheck `json:"not_solved"`
	PendingProposal   *ProposalCheck    `json:"pending_proposal"`
	NoPendingProposal *ProposalCheck    `json:"no_pending_proposal"`
	ProblemExists     *ProblemCheck     `json:"problem_exists"`
	NotProblemExists  *ProblemCheck     `json:"not_problem_exists"`
}

type UserRegistry struct {
	aliases map[string]string
	names   map[string]string
}

func NewUserRegistry() *UserRegistry {
	return &UserRegistry{
		aliases: make(map[string]string),
		names:   make(map[string]string),
	}
}

func (ur *UserRegistry) Register(alias, id string) {
	ur.aliases[alias] = id
	ur.names[id] = alias
}

// TODO(Optimization): If script execution performance becomes an issue (e.g. processing large files
// with thousands of commands), we can optimize this by doing a single pre-processing pass over the
// JSONL file. We would resolve all @aliases in one pass and write the fully-translated commands
// to a temporary JSONL file, then execute that file directly to avoid loop replacements on the fly.
func (ur *UserRegistry) TranslateCommand(cmd string) string {
	words := strings.Fields(cmd)
	for i, word := range words {
		if alias, ok := strings.CutPrefix(word, "@"); ok {
			if id, exists := ur.aliases[alias]; exists {
				words[i] = "<@" + id + ">"
			}
		}
	}
	return strings.Join(words, " ")
}

func (ur *UserRegistry) TranslateExecutor(alias string) string {
	if id, ok := ur.aliases[alias]; ok {
		return id
	}
	return alias
}

func (ur *UserRegistry) GetNameByID(id string) (string, bool) {
	name, ok := ur.names[id]
	return name, ok
}

type ChannelRegistry struct {
	channels map[string]string
}

func NewChannelRegistry() *ChannelRegistry {
	return &ChannelRegistry{
		channels: make(map[string]string),
	}
}

func (cr *ChannelRegistry) Register(alias, id string) {
	cr.channels[alias] = id
}

func (cr *ChannelRegistry) TranslateChannel(alias string) string {
	if aliasClean, ok := strings.CutPrefix(alias, "#"); ok {
		if id, exists := cr.channels[aliasClean]; exists {
			return id
		}
	}
	return alias
}

func (cr *ChannelRegistry) TranslateCommand(cmd string) string {
	words := strings.Fields(cmd)
	for i, word := range words {
		if alias, ok := strings.CutPrefix(word, "#"); ok {
			if id, exists := cr.channels[alias]; exists {
				words[i] = id
			}
		}
	}
	return strings.Join(words, " ")
}

type MockRoleSetter interface {
	SetUserRoles(userID string, roles []string)
}

type MockUserSetter interface {
	SetUsername(userID, username string)
}

// RunnerConfig wires a Runner.
type RunnerConfig struct {
	Bot      *bot.Bot
	Provider providers.DiscordProvider
	GuildID  string
	// Mock enables the reaction, expect and check steps, "ref", and strict JSON decoding.
	Mock bool
	// Events is required when Mock is set: the recorder fed by the bot's RecordingMessageSender.
	Events *EventRecorder
	// Store is required when Mock is set: the read-only datastore used by check steps.
	Store data.QueryDatastore
	// Panics and ErrorLogs are optional: recovered panics fail the step, error logs are only reported.
	Panics    *PanicCollector
	ErrorLogs *LogCapture
	// Out receives the step report. Defaults to os.Stdout.
	Out io.Writer
}

type Runner struct {
	bot            *bot.Bot
	provider       providers.DiscordProvider
	defaultGuildID string
	mock           bool
	events         *EventRecorder
	store          data.QueryDatastore
	panics         *PanicCollector
	errorLogs      *LogCapture
	out            io.Writer
}

func NewRunner(cfg RunnerConfig) *Runner {
	if cfg.Mock && (cfg.Events == nil || cfg.Store == nil) {
		panic("script.NewRunner: Mock mode requires Events and Store")
	}
	out := cfg.Out
	if out == nil {
		out = os.Stdout
	}
	return &Runner{
		bot:            cfg.Bot,
		provider:       cfg.Provider,
		defaultGuildID: cfg.GuildID,
		mock:           cfg.Mock,
		events:         cfg.Events,
		store:          cfg.Store,
		panics:         cfg.Panics,
		errorLogs:      cfg.ErrorLogs,
		out:            out,
	}
}

func (r *Runner) printf(format string, args ...any) {
	fmt.Fprintf(r.out, format, args...)
}

// RunScript validates the whole script, then executes it sequentially, failing fast.
// It returns nil, an *InvalidScriptError (nothing ran) or a *StepFailedError.
// The runner prints the step report and the failure report itself.
func (r *Runner) RunScript(path string) error {
	steps, err := r.loadScript(path)
	if err != nil {
		if invalid, ok := err.(*InvalidScriptError); ok {
			if invalid.Line > 0 {
				r.printf("INVALID %s:%d: %s\n", invalid.Path, invalid.Line, invalid.Msg)
			} else {
				r.printf("INVALID %s: %s\n", invalid.Path, invalid.Msg)
			}
		}
		return err
	}

	var (
		window        []dispatcher.OutputEvent // events of the most recent action step
		lastErrorLogs []string                 // error logs of the most recent action step
	)
	for _, st := range steps {
		r.printf("[line %d] %s", st.line, st.describe())

		switch st.inst.Type {
		case InstructionTypeSetupAlias:
			r.printf("\n")
			if userSetter, ok := r.provider.(MockUserSetter); ok {
				userSetter.SetUsername(st.inst.UserID, st.inst.Alias)
			}
			logger.Log.Infof("Registered script alias: %s -> ID %s", st.inst.Alias, st.inst.UserID)

		case InstructionTypeSetupRoles:
			r.printf("\n")
			roleSetter := r.provider.(MockRoleSetter) // Safe cast since planning verified it
			roleSetter.SetUserRoles(st.executorID, st.inst.Roles)
			logger.Log.Infof("Registered mock roles for %s: %v", st.executorID, st.inst.Roles)

		case InstructionTypeSetupChannel:
			r.printf("\n")
			logger.Log.Infof("Registered script channel alias: #%s -> ID %s", st.inst.Alias, st.inst.ChannelID)

		case InstructionTypeCommand, InstructionTypeReaction:
			r.printf("\n")
			r.resetCaptures()
			if st.inst.Type == InstructionTypeCommand {
				r.executeScriptCommand(st)
			} else {
				r.executeScriptReaction(st)
			}
			var panics, errorLogs []string
			window, panics, errorLogs = r.collectCaptures()
			for _, ev := range window {
				r.printf("  event: %s\n", marshalEvent(ev))
			}
			for _, l := range errorLogs {
				r.printf("  error log: %s\n", l)
			}
			if len(panics) > 0 {
				return r.fail(path, st, "no panic", "recovered panic: "+strings.Join(panics, "; "), window, errorLogs, panics)
			}
			lastErrorLogs = errorLogs

		case InstructionTypeExpect:
			ok, expected, actual := r.evalExpect(st, window)
			if !ok {
				r.printf(" FAIL\n")
				return r.fail(path, st, expected, actual, window, lastErrorLogs, nil)
			}
			r.printf(" PASS\n")

		case InstructionTypeCheck:
			ok, expected, actual := r.evalCheck(st)
			if !ok {
				r.printf(" FAIL\n")
				return r.fail(path, st, expected, actual, window, lastErrorLogs, nil)
			}
			r.printf(" PASS\n")
		}
	}

	logger.Log.Info("Script execution completed.")
	r.printf("PASS %s (%d steps)\n", path, len(steps))
	return nil
}

// fail prints the failure report and builds the typed error.
func (r *Runner) fail(path string, st *step, expected, actual string, events []dispatcher.OutputEvent, errorLogs, panics []string) error {
	err := &StepFailedError{
		Path:      path,
		Line:      st.line,
		Step:      st.raw,
		Expected:  expected,
		Actual:    actual,
		Events:    events,
		ErrorLogs: errorLogs,
		Panics:    panics,
	}
	r.printf("%s", err.Report())
	r.printf("FAIL %s\n", path)
	return err
}

// resetCaptures drops anything recorded outside an action step.
func (r *Runner) resetCaptures() {
	if r.events != nil {
		r.events.Drain()
	}
	if r.panics != nil {
		r.panics.Drain()
	}
	if r.errorLogs != nil {
		r.errorLogs.Drain()
	}
}

func (r *Runner) collectCaptures() (events []dispatcher.OutputEvent, panics, errorLogs []string) {
	if r.events != nil {
		events = r.events.Drain()
	}
	if r.panics != nil {
		panics = r.panics.Drain()
	}
	if r.errorLogs != nil {
		errorLogs = r.errorLogs.Drain()
	}
	return events, panics, errorLogs
}

// executeScriptCommand builds a mocked context and routes the command.
func (r *Runner) executeScriptCommand(st *step) {
	if st.command == "" {
		return
	}

	// Create a mock discordgo Message (always default GuildID to r.defaultGuildID)
	author := &discordgo.User{
		ID:       st.executorID,
		Username: st.executorName,
	}

	mockMessage := &discordgo.MessageCreate{
		Message: &discordgo.Message{
			ID:        st.msgID,
			ChannelID: st.channelID,
			GuildID:   r.defaultGuildID,
			Content:   st.command,
			Author:    author,
			Member: &discordgo.Member{
				User: author,
				Nick: st.executorName,
			},
		},
	}

	// Route it directly through the primary bot pipeline (tests the real handlers)
	r.bot.HandleMessageEvent(mockMessage)
}

// executeScriptReaction injects a reaction add event as the executor.
func (r *Runner) executeScriptReaction(st *step) {
	user := &discordgo.User{
		ID:       st.executorID,
		Username: st.executorName,
	}
	r.bot.HandleReactionEvent(&discordgo.MessageReactionAdd{
		MessageReaction: &discordgo.MessageReaction{
			UserID:    st.executorID,
			MessageID: st.targetID,
			ChannelID: st.channelID,
			GuildID:   r.defaultGuildID,
			Emoji:     discordgo.Emoji{Name: st.inst.Emoji},
		},
		Member: &discordgo.Member{
			User: user,
			Nick: st.executorName,
		},
	})
}
