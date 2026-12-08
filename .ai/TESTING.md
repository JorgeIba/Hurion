# Testing Guidelines

This document defines the testing strategy for the repo by **confidence boundary**, not by setup mechanics. A test is classified by the behavior it validates, not by whether it seeds data, uses a real DB, or touches multiple files.

The repo currently uses three suites:
- **Unit tests** validate isolated logic and local behavior.
- **Integration tests** validate real contracts between adjacent application layers.
- **Workflow tests** validate multi-step user journeys and actor-driven state transitions.

---

## Part 1: Unit Testing
*Located alongside the code (for example `app/services/user_service_test.go`).*

### What unit tests prove
- One component behaves correctly in isolation.
- Failures should point to a narrow rule, transformation, or branch in that component.
- The test should explain *why* the logic is wrong without needing to inspect other layers.

### Typical scope in this repo
- Service methods with mocked repositories.
- Controller helpers and adapter behavior.
- Provider logic with mocked Discord session interfaces.
- Sorting, parsing, validation, and presentation formatting helpers.

### Unit test standards
- **Table-Driven Testing**: ALWAYS use anonymous structs for test cases.
- **Assertions**: Use `github.com/stretchr/testify/assert`.
- **Mocking**: Use `go.uber.org/mock/gomock` for interfaces.
- **Parallelism**: ALWAYS call `t.Parallel()` at the start of the test AND inside the `t.Run` loop (but if the test file is not already following these guidelines, please ignore this rule for that file).
- **Error Layer Validation**: Assert that lower-layer errors (for example `dataerr`) are correctly transformed into higher-layer errors (for example `serviceerr`) using `assert.IsType`.

### Standard unit test loop
Every unit test should follow this template so the test validates business logic, not just the absence of errors.

```go
func TestMethod(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		setupMock   func(*mocks.MockDataStore)
		wantErr     bool
		wantErrType error
		assertFunc  func(t *testing.T, res ResultType)
	}{...}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()
			mockStore := mocks.NewMockDataStore(ctrl)
			tt.setupMock(mockStore)
			// ... ACT and ASSERT ...
		})
	}
}
```

---

## Part 2: Integration Testing
*Located in the root `integration/` directory.*

### What integration tests prove
- Real adjacent layers collaborate correctly inside the application.
- The contract between layers holds when the real implementations are wired together.
- A failure should tell us that two or more real layers disagree about behavior, data shape, or domain rules.

In this repo, that usually means checks across boundaries like:
- Controller -> Service -> Repository -> SQLite
- Controller -> Presentation -> Dispatcher output
- Permission and contextual resolution flows that rely on real services plus fake external I/O

### What does **not** define an integration test
- It is **not** defined by “tests that seed data.”
- Direct seeding is only a setup technique.
- Using `:memory:` SQLite is an implementation detail, not the philosophy.

### Typical scope in this repo
- Controller-level cross-layer checks in `integration/`.
- Presentation smoke tests that validate real rendering/output contracts.
- Permission and context-aware behavior using real services and DB plus fake Discord collaborators.

### Integration test standards
- **Real Database**: Use an isolated in-memory SQLite database (`:memory:`).
- **Real Services**: Use the actual service implementations, not mocks.
- **Faked External I/O**: Use `FakeDispatcher`/test doubles to capture outgoing Discord behavior and stub role/member lookups.
- **Readable DSL**: Prefer `testEnv` helper methods over raw SQL to keep tests aligned with domain concepts instead of schema details.

### Setup guidance
- Seed **static prerequisites** directly when helpful, such as classes, problems, room mappings, and access-role mappings.
- Do not worry about whether a test seeds data; worry about whether it is validating a **layer contract**.
- Existing tests in `integration/` remain valid and should stay there unless a future change explicitly decides otherwise.

### Example fit
- Good integration tests for this repo:
  - controller-level score/list/export behavior using real DB/services
  - admin/general/mentor contract checks through controller entrypoints
  - presentation smoke tests for generated files or embeds

---

## Part 3: Workflow Testing
*Planned for a future root `workflow/` directory (to be introduced in follow-up PRs).*

### What workflow tests prove
- A real user or business journey behaves correctly across multiple steps.
- Actor transitions are correct: one user starts a flow, another user continues or approves it, and the system updates state and outputs accordingly.
- A failure should point to a broken journey, not just a broken function.

### Typical scope in this repo
- Bot-entry flows that begin from message or reaction events.
- Multi-actor transitions involving enrolled users, mentors, and admins.
- Confirmation flows and pending-state lifecycles.

### Workflow test standards
- Prefer entering through bot-level handlers or equivalent event-driven entrypoints.
- Assert **intermediate transitions** as well as final state.
- Prefer creating **dynamic workflow state** through earlier actions in the test instead of pre-seeding that exact state.
- Static prerequisites like classes, problems, room mappings, and role mappings may still be seeded directly.

### Example fit
- Good workflow tests for this repo:
  - student proposes `!ac` -> mentor reacts -> pending state becomes accepted/rejected
  - author triggers `!clear_class` -> confirmation is emitted -> author confirms/cancels -> state mutates or stays intact
  - non-author or unauthorized actor attempts to continue a workflow and the bot ignores it

---

## Part 4: General Best Practices
- **Pointer Helpers**: Use `ptrStr(s string) *string { return &s }` to handle optional fields in test structs.
- **Mock Generation**: If you modify an interface, run `make generate` before writing tests.
- **CI Readiness**: Tests must be parallel-safe and should not depend on local environment variables or files (except for `schema.sql`). The only exceptions are tests that must be sequential because they touch process-global state: `scenarios/scenarios_test.go` (and the `NewMockEnv` tests in `app/script`) run sequentially, read repo files (`scenarios/*.jsonl`, `scenarios/config.yaml`), and set environment via `t.Setenv`.
- **Workflow Additions**: Add new workflow coverage only when it provides confidence that existing unit and integration tests do not already provide.

---

## Part 5: Agent Loop: Offline Scenarios
*Reference: [SCRIPT_RUNNER.md](/docs/SCRIPT_RUNNER.md).*

A **scenario** is a JSONL script in `scenarios/` that drives the real bot (handlers, services, database) offline and **verifies** it: `expect` asserts what the bot said, `check` asserts what the database holds. A run takes about a second, needs no Discord token or config file, and tells you exactly which line failed and what the bot did instead.

### The loop
1. **Write the scenario first**, with `expect`/`check` steps for the behavior you want (a bug reproduction or a new feature).
2. **Run it and watch it fail**: `make scenario SCRIPT=scenarios/<name>.jsonl`. Read the `event:` lines to see the exact fields and texts the bot produces; never guess message texts.
3. **Implement** the change.
4. **Rerun** until it passes.
5. **Keep it**: save the scenario under `scenarios/`, or convert it to a Go workflow test when it needs Go (below).
6. Before finishing: `make test` (includes `test-scenarios`) and `make scenarios`.

Without a local Go toolchain use the Docker variants: `make scenario-docker SCRIPT=...`, `make scenarios-docker`, `make test-docker`.

### Scenarios or Go workflow tests?
- Use a **scenario** for multi-step journeys told from the users' point of view (propose, review, check scores), and for quick reproduction while developing.
- Use a **Go workflow test** (Part 3) when you must inject failures (a failing datastore, a panicking dependency), assert on typed values, or need Go control flow.

### Exit codes
`0` every step passed; `1` a step failed or the environment setup failed (bad `--config`, database error); `2` the script is invalid and nothing ran. Through `make`, read the `EXIT <code>` last line (make itself exits `2` on any failure). Failures print the line, the step, expected vs actual, every event of the step, captured error logs and panics. Runs are deterministic: the same script produces identical `stdout` and `stderr`.

### Determinism notes
`!score` output depends on `WEB_UI_BASE_URL` (pinned to `http://scenarios.invalid` in scenario runs). A `DB_PATH` would make runs stateful; the scenario targets clear it so every run starts from an empty in-memory database seeded from `scenarios/config.yaml`.

### What cannot be verified offline
A passing scenario does not prove any of the following. If your change touches one, say so in the PR and ask a human to check it on a live test bot.
- Gateway behavior and reconnects.
- Rate limits and the 3-second interaction deadline.
- Real permissions, role hierarchy, and member caching.
- Slash command registration.
- Concurrent events and races.
- Rendered images (only the state behind them, via `check`).
- Payload rules and how Discord renders messages.
- Paginated lists beyond the data present in the event.
- Not scriptable yet: slash commands, buttons, modals, autocomplete, attachments, 👍/👎 confirmations, and reacting to messages the bot sent.

### Scenario test standards
- `scenarios/scenarios_test.go` runs every `scenarios/*.jsonl` through the same constructor as `make scenario`. It is **sequential by design** (error-log capture hooks the global logger) and reads repo files; those are the documented exceptions to the parallel-test rule.
- Keep scenarios independent: each starts from an empty database seeded with `scenarios/config.yaml`, so build your own state through earlier steps.
- Prefer `expect` with `kind`, `target` and `contains` over matching entire texts, and always pair a state-changing step with a `check`.
