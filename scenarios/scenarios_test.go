package scenarios_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/JorgeIba/Hurion/app/bootstrap"
	"github.com/JorgeIba/Hurion/app/logger"
	"github.com/JorgeIba/Hurion/app/script"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	logger.Init()
	os.Exit(m.Run())
}

// TestScenarios runs every scenarios/*.jsonl through the same wiring as `make scenario`.
//
// Exceptions to the repo's "always t.Parallel()" rule, on purpose:
//   - It reads repo files (scenarios/*.jsonl and scenarios/config.yaml).
//   - It sets WEB_UI_BASE_URL with t.Setenv so "!score" output is identical everywhere.
//   - Must not call t.Parallel() (here or in subtests): error-log capture uses a hook on the
//     global logger.Log, and t.Setenv forbids it anyway.
func TestScenarios(t *testing.T) {
	t.Setenv("WEB_UI_BASE_URL", "http://scenarios.invalid")

	cfg, err := bootstrap.LoadConfig("config.yaml")
	require.NoError(t, err)

	paths, err := filepath.Glob("*.jsonl")
	require.NoError(t, err)
	require.NotEmpty(t, paths, "no scenarios found in scenarios/*.jsonl")

	for _, path := range paths { // Glob returns sorted names
		t.Run(filepath.Base(path), func(t *testing.T) {
			var out bytes.Buffer
			env, err := script.NewMockEnv(script.MockEnvConfig{Config: cfg, Seed: true, Out: &out})
			require.NoError(t, err)
			defer env.Close()

			if err := env.Runner.RunScript(path); err != nil {
				t.Fatalf("scenario failed (exit code %d): %v\n\n%s", script.ExitCode(err), err, out.String())
			}
		})
	}
}
