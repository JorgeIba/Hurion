package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/JorgeIba/Hurion/app/authorization"
	"github.com/JorgeIba/Hurion/app/bootstrap"
	"github.com/JorgeIba/Hurion/app/bot"
	"github.com/JorgeIba/Hurion/app/controllers/mentor"
	"github.com/JorgeIba/Hurion/app/data"
	"github.com/JorgeIba/Hurion/app/dispatcher"
	"github.com/JorgeIba/Hurion/app/infrastructure/storage"
	"github.com/JorgeIba/Hurion/app/logger"
	"github.com/JorgeIba/Hurion/app/providers"
	"github.com/JorgeIba/Hurion/app/script"
	"github.com/JorgeIba/Hurion/app/services"
	"github.com/JorgeIba/Hurion/app/workers"
	"github.com/bwmarrin/discordgo"
	"github.com/sirupsen/logrus"
)

// scenarioWebUIBaseURL is pinned in Mock Script Mode so that "!score" output is identical on every machine.
const scenarioWebUIBaseURL = "http://scenarios.invalid"

func main() {
	// os.Exit would skip deferred cleanup, so everything lives in run().
	os.Exit(run())
}

func run() int {
	logger.Init()

	// 1. Parse CLI flags globally
	seedFlag := flag.Bool("seed", false, "Bootstrap the database from the config file")
	mockDiscordFlag := flag.Bool("mock-discord", false, "Use local mock providers instead of real Discord APIs")
	scriptFlag := flag.String("script", "", "Path to JSONL script file to run")
	exporterFlag := flag.Bool("exporter", false, "Enable automatic background scoreboard JSON exporting")
	configFlag := flag.String("config", "", "Path to the config file (default: $HURION_CONFIG, then config.yaml)")
	flag.Parse()

	// 2. Hydrate the RunConfig
	runCfg, err := bootstrap.NewRunConfig(*mockDiscordFlag, *scriptFlag)
	if err != nil {
		log.Fatalf("Configuration error: %v", err)
	}
	if runCfg.Mode == bootstrap.ModeMockScript {
		configureMockLogging()
	}

	// 3. Shared Setup (Config, DB, Services)
	cfg, err := bootstrap.LoadConfig(bootstrap.ResolveConfigPath(*configFlag, os.Getenv))
	if err != nil {
		log.Fatalf("Failed to load configuration: %v", err)
	}

	if runCfg.Mode == bootstrap.ModeMockScript {
		return runMockScript(cfg, runCfg, *seedFlag, *exporterFlag)
	}

	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "./data/db.sqlite"
	}

	db, err := data.NewDB(&data.DBConfig{
		DBPath: dbPath,
		DBType: data.Prod,
	})
	if err != nil {
		log.Fatalf("Error creating the DB: %v", err)
	}
	defer db.CloseDB()

	token := os.Getenv("DISCORD_BOT_TOKEN")

	logger.Log.Infof("Booting Discord Bot in mode: %s", runCfg.Mode)

	// 5. Determine Provider (online only: Mock Script Mode returned above)
	if token == "" {
		log.Fatalf("DISCORD_BOT_TOKEN environment variable is required when not running offline")
	}
	session, err := discordgo.New("Bot " + token)
	if err != nil {
		log.Fatalf("Failed to create discord session: %v", err)
	}
	var provider providers.DiscordProvider = providers.NewProviderDiscord(providers.NewDiscordGoSessionAdapter(session))

	// 6. Determine Message Sender (Console vs Discord)
	var sender dispatcher.MessageSender
	if runCfg.UsesConsoleSender() {
		sender = dispatcher.NewConsoleMessageSender()
	} else {
		realSender := dispatcher.NewDispatcher(session, 5)
		realSender.Start()
		defer realSender.Stop()
		sender = realSender
	}

	guildID := cfg.GuildID
	roleSource := authorization.NewDiscordRoleSource(provider, guildID)
	authorizer := authorization.New(
		roleSource,
		cfg.AdminRoleID,
		cfg.MentorRoleID,
		cfg.MentorRolesByClass(),
	)

	svcs := services.NewServices(db, authorizer)

	// Start background worker only if --exporter flag is set
	if *exporterFlag {
		const defaultExportsDir = "./data/exports"
		storeProvider := storage.NewStorageFromEnv(defaultExportsDir)
		exporterWorker := workers.NewScoreboardExporterWorker(svcs.Class, svcs.Score, storeProvider)
		exporterWorker.Start()
		defer exporterWorker.Stop()

		// Compile initial scoreboards on startup
		exporterWorker.Trigger()
		data.RegisterDataChangeCallback(func() {
			exporterWorker.Trigger()
		})
	}

	// 4. Optional Seeding
	if *seedFlag {
		reconciler := bootstrap.NewReconciler(svcs.Class, services.ConfigReconcilerActor())
		if err := reconciler.Reconcile(cfg); err != nil {
			log.Fatalf("Reconciliation failed: %v", err)
		}
	}

	// 7. Assemble the Bot
	responder := dispatcher.NewDiscordInteractionResponder(session)
	botCfg := bot.BotConfig{
		TestMode:         cfg.TestMode,
		WhitelistUserIDs: cfg.WhitelistUserIDs,
		WhitelistRoleIDs: cfg.WhitelistRoleIDs,
		GuildID:          guildID,
	}
	problemInteractionController := mentor.NewProblemInteractionController(svcs, responder)
	acInteractionController := mentor.NewACInteractionController(svcs, provider, responder)
	appBot := bot.NewBot(svcs, provider, sender, responder, botCfg)

	// 8. Execute Application Behavior
	switch runCfg.Mode {
	case bootstrap.ModeOnlineScript:
		guildID := cfg.GuildID
		if guildID == "" {
			log.Fatalf("Configuration error: 'guild_id' must be configured in config.yaml for Online Script Mode.")
		}
		runner := script.NewRunner(script.RunnerConfig{Bot: appBot, Provider: provider, GuildID: guildID})
		if err := runner.RunScript(runCfg.ScriptPath); err != nil {
			// The runner already printed the step or failure report to stdout.
			fmt.Fprintf(os.Stderr, "script failed: %v\n", err)
			return script.ExitCode(err)
		}
	case bootstrap.ModeOnlineDaemon:
		guildID := cfg.GuildID
		if guildID == "" {
			log.Fatalf("Configuration error: 'guild_id' must be configured to register guild slash commands.")
		}

		applicationUser, err := session.User("@me")
		if err != nil {
			log.Fatalf("Failed to identify Discord application before command registration: %v", err)
		}
		if applicationUser == nil || strings.TrimSpace(applicationUser.ID) == "" {
			log.Fatalf("Failed to identify Discord application before command registration: bot user ID is empty")
		}
		// Register the owned slash commands for the guild
		// It needs the associated application user ID to register the command correctly in the guild
		if err := bot.UpsertSlashCommands(session, applicationUser.ID, guildID); err != nil {
			log.Fatalf("Failed to register guild slash commands: %v", err)
		}
		logger.Log.Infof("Upserted guild slash commands /problem and /ac in server %s", guildID)

		appBot.ConfigureSession(session)
		appBot.RegisterHandlers(session, problemInteractionController, acInteractionController)

		if err := session.Open(); err != nil {
			log.Fatalf("Error opening Discord session: %v", err)
		}
		defer session.Close()

		// Protect session shutdown
		defer func() {
			if r := recover(); r != nil {
				log.Printf("CRITICAL: Panic recovered in serve: %v", r)
			}
		}()

		logger.Log.Info("Bot daemon running. CTRL+C to exit.")

		c := make(chan os.Signal, 1)
		signal.Notify(c, os.Interrupt, syscall.SIGTERM)
		<-c

		logger.Log.Info("Shutting down the bot...")
		logger.Log.Info("Bot shut down successfully.")
	}
	return 0
}

// configureMockLogging makes Mock Script Mode output deterministic: no timestamps or colours,
// and logs go to stderr so stdout carries only the step report.
func configureMockLogging() {
	logger.Log.SetOutput(os.Stderr)
	logger.Log.SetFormatter(&logrus.TextFormatter{DisableTimestamp: true, DisableColors: true})
}

// runMockScript runs a script fully offline and returns the process exit code:
// 0 pass, 1 a step failed, 2 the script is invalid.
func runMockScript(cfg bootstrap.Config, runCfg bootstrap.RunConfig, seed, exporter bool) int {
	logger.Log.Infof("Booting Discord Bot in mode: %s", runCfg.Mode)
	if exporter {
		logger.Log.Warn("--exporter is ignored in Mock Script Mode")
	}
	// Pin the one environment variable that changes "!score" output.
	if err := os.Setenv("WEB_UI_BASE_URL", scenarioWebUIBaseURL); err != nil {
		log.Fatalf("Failed to pin WEB_UI_BASE_URL: %v", err)
	}

	// DB_PATH empty (the default) selects a private in-memory database, so runs never touch ./data.
	env, err := script.NewMockEnv(script.MockEnvConfig{
		Config: cfg,
		Seed:   seed,
		DBPath: os.Getenv("DB_PATH"),
	})
	if err != nil {
		log.Fatalf("Failed to build the mock environment: %v", err)
	}
	defer env.Close()

	if err := env.Runner.RunScript(runCfg.ScriptPath); err != nil {
		// The runner already printed the step or failure report to stdout.
		fmt.Fprintf(os.Stderr, "script failed: %v\n", err)
		return script.ExitCode(err)
	}
	return 0
}
