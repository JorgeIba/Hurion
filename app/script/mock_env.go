package script

import (
	"fmt"
	"io"
	"os"

	"github.com/JorgeIba/Hurion/app/authorization"
	"github.com/JorgeIba/Hurion/app/bootstrap"
	"github.com/JorgeIba/Hurion/app/bot"
	"github.com/JorgeIba/Hurion/app/data"
	"github.com/JorgeIba/Hurion/app/dispatcher"
	"github.com/JorgeIba/Hurion/app/logger"
	"github.com/JorgeIba/Hurion/app/services"
	"github.com/sirupsen/logrus"
)

const (
	defaultMockGuildID = "guild_1"
	// mockWebUIBaseURL is pinned so that "!score" output is the same on every machine.
	mockWebUIBaseURL = "http://scenarios.invalid"
)

// MockEnvConfig describes an offline environment. It is the single constructor shared by
// "--mock-discord --script" and the scenarios Go test, so both run the exact same wiring.
type MockEnvConfig struct {
	Config bootstrap.Config // loaded config (scenarios/config.yaml for scenarios)
	Seed   bool             // reconcile the config into the database
	DBPath string           // "" selects a private in-memory database
	Out    io.Writer        // console sender and step report; defaults to os.Stdout
}

// MockEnv is a fully wired offline bot. Close it when done.
type MockEnv struct {
	DB       *data.DB
	Services *services.Services
	Provider *FakeDiscordProvider
	Bot      *bot.Bot
	Runner   *Runner
	Events   *EventRecorder
	Panics   *PanicCollector
	Logs     *LogCapture

	prevHooks logrus.LevelHooks
}

// NewMockEnv builds the offline environment.
//
// The error-log capture is a hook on the process-global logger.Log, and WEB_UI_BASE_URL is set
// for the whole process. So at most one MockEnv may be open at a time, and tests that build one
// must not run in parallel.
func NewMockEnv(cfg MockEnvConfig) (*MockEnv, error) {
	logger.Init()
	if err := os.Setenv("WEB_UI_BASE_URL", mockWebUIBaseURL); err != nil {
		return nil, fmt.Errorf("pinning WEB_UI_BASE_URL: %w", err)
	}

	out := cfg.Out
	if out == nil {
		out = os.Stdout
	}

	dbCfg := &data.DBConfig{DBPath: cfg.DBPath, DBType: data.Prod}
	if dbCfg.DBPath == "" || dbCfg.DBPath == ":memory:" {
		dbCfg.DBPath = ":memory:"
		dbCfg.DBType = data.Test
	}
	db, err := data.NewDB(dbCfg)
	if err != nil {
		return nil, fmt.Errorf("creating the mock environment database: %w", err)
	}

	guildID := cfg.Config.GuildID
	if guildID == "" {
		guildID = defaultMockGuildID
	}

	provider := NewFakeDiscordProvider()
	authorizer := authorization.New(
		authorization.NewDiscordRoleSource(provider, guildID),
		cfg.Config.AdminRoleID,
		cfg.Config.MentorRoleID,
		cfg.Config.MentorRolesByClass(),
	)
	svcs := services.NewServices(db, authorizer)

	if cfg.Seed {
		reconciler := bootstrap.NewReconciler(svcs.Class, services.ConfigReconcilerActor())
		if err := reconciler.Reconcile(cfg.Config); err != nil {
			db.CloseDB()
			return nil, fmt.Errorf("reconciliation failed: %w", err)
		}
	}

	env := &MockEnv{
		DB:       db,
		Services: svcs,
		Provider: provider,
		Events:   NewEventRecorder(),
		Panics:   NewPanicCollector(),
		Logs:     NewLogCapture(),
	}
	env.installLogCapture()

	sender := dispatcher.NewRecordingMessageSender(dispatcher.NewConsoleMessageSender(out), env.Events.Record)
	env.Bot = bot.NewBot(svcs, provider, sender, nil /* no interaction responder yet */, bot.BotConfig{
		TestMode:         cfg.Config.TestMode,
		WhitelistUserIDs: cfg.Config.WhitelistUserIDs,
		WhitelistRoleIDs: cfg.Config.WhitelistRoleIDs,
		GuildID:          guildID,
		PanicReporter:    env.Panics.Report,
	})
	env.Runner = NewRunner(RunnerConfig{
		Bot:       env.Bot,
		Provider:  provider,
		GuildID:   guildID,
		Mock:      true,
		Events:    env.Events,
		Store:     db,
		Panics:    env.Panics,
		ErrorLogs: env.Logs,
		Out:       out,
	})
	return env, nil
}

// installLogCapture adds the capture hook to a copy of the logger's hooks and swaps the copy in.
// logrus's AddHook would append into the shared map, making the saved "previous" value useless.
func (e *MockEnv) installLogCapture() {
	hooks := make(logrus.LevelHooks)
	for level, levelHooks := range logger.Log.Hooks {
		hooks[level] = append([]logrus.Hook(nil), levelHooks...)
	}
	hooks.Add(e.Logs)
	e.prevHooks = logger.Log.ReplaceHooks(hooks)
}

// Close releases the database and removes the log capture.
func (e *MockEnv) Close() {
	logger.Log.ReplaceHooks(e.prevHooks)
	e.DB.CloseDB()
}
