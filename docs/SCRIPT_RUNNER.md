# Script Runner Developer Guide

The script runner executes a sequence of bot commands and reactions defined in a JSON Lines (JSONL) file. It has two uses:
1. **Mock Script Mode (offline)**: run bot workflows through the real handlers, services and database with no connection to Discord, and **verify the result** with `expect` (what the bot said) and `check` (what the database holds). These are the *scenarios* in `scenarios/*.jsonl`, the fast feedback loop described in [Agent Loop: Offline Scenarios](../.ai/TESTING.md#part-5-agent-loop-offline-scenarios).
2. **Online Script Mode**: execute commands against real Discord IDs and roles (for migrations or seed scripting).

---

## Operating Modes

| Mode | Flags | Network layer | Database | Output |
|---|---|---|---|---|
| **Mock Script** | `--mock-discord --script scenarios/ac_review.jsonl` | Fake provider | Private **in-memory** SQLite per run (`DB_PATH` overrides it) | Step report on `stdout`, logs on `stderr` |
| **Online Script** | `--script commands.jsonl` | Real Discord session | `DB_PATH` or `./data/db.sqlite` | Step report on `stdout` |

Both modes execute the instructions sequentially, print the dispatcher outputs, and exit. In both modes the whole script is **validated before anything runs** (see [Exit codes](#exit-codes)).

Other flags and settings:

* `--config <path>`: config file to load. Resolution order: `--config`, then the `HURION_CONFIG` environment variable, then `config.yaml`. The committed file for scenarios is `scenarios/config.yaml` (fixed fake IDs; never point it at a real server).
* `--seed`: reconcile the config file into the database (classes, rooms, student roles) before running. Scenarios always use it.
* `--exporter` is ignored in Mock Script Mode (a warning is logged).

Mock Script Mode details that keep runs identical on every machine:

* Logs go to **stderr** without timestamps or colours; `stdout` carries only the step report, so two runs of the same script produce byte-identical `stdout` and `stderr`.
* `WEB_UI_BASE_URL` is forced to `http://scenarios.invalid` (it changes the `!score` embed). The Make targets also clear `DB_PATH`, otherwise a set `DB_PATH` would make runs stateful.
* It never needs `config.yaml`, a Discord token, or a `./data` directory.
* `guild_id` falls back to `"guild_1"` when empty.

---

## Running scenarios

```bash
make scenario SCRIPT=scenarios/ac_review.jsonl   # one script
make scenarios                                   # every scenarios/*.jsonl
make test-scenarios                              # the same scripts through `go test` (part of `make test`)
```

Without a local Go toolchain, use the Docker variants (they run the same make targets inside `golang:1.27`; module and build caches live in the git-ignored `.cache/`):

```bash
make scenario-docker SCRIPT=scenarios/ac_review.jsonl
make scenarios-docker
make test-docker
```

`make scenario` builds with `go build` only (it never runs `go fmt`, so it does not modify your tree) and runs:

```bash
DB_PATH= WEB_UI_BASE_URL=http://scenarios.invalid bin/hurion --mock-discord --seed --config scenarios/config.yaml --script <SCRIPT>
```

Extra flags can be appended with `FLAGS="..."`, and `make run-mock` is an alias of `make scenario` (`SCRIPT_PATH`, default `scenarios/full_workflow.jsonl`).

---

## Exit codes

The **binary** (and `script.ExitCode`) uses:

| Code | Meaning |
|---|---|
| `0` | Every step passed. |
| `1` | A step failed (`expect`, `check`, or a panic inside a handler), **or** the environment could not be set up (bad or missing `--config`, database error). |
| `2` | The script is invalid or unreadable (bad JSON, unknown step type or field, unknown alias or ref, ...). **Nothing was executed.** |

GNU make turns any failing recipe into `Error N` and exits `2` itself, so through `make` read the real code from the `EXIT <code>` line that `make scenario` prints last (or run `bin/hurion` directly).

On a failing step the runner prints, to `stdout`: the script line and the step JSON, what was expected, what was actually seen, every event of the step as one JSON line, captured error logs, and panics, followed by `FAIL <path>`. An invalid script prints `INVALID <path>:<line>: <reason>`. The first failure stops the script (fail fast).

---

## JSONL File Schema

Each non-empty line holds exactly one JSON object. Lines starting with `#` are comments. In Mock Script Mode decoding is **strict**: unknown fields and trailing content after the object are errors. Online Script Mode keeps the lenient decoding it always had.

Steps: `setup_alias`, `setup_roles`, `setup_channel`, `command`, `reaction`, `expect`, `check`.

### `setup_alias`
Registers a friendly name and binds it to a numeric Discord ID.
```json
{"type": "setup_alias", "alias": "student_maria", "user_id": "4000"}
```

### `setup_roles` (Mock Script Mode only)
Configures the roles of a user (aliases accepted). Roles come from the fake provider, as the real bot resolves them from Discord.
```json
{"type": "setup_roles", "user_id": "mentor_pedro", "roles": ["9999999991"]}
```

### `setup_channel`
Binds a friendly channel alias to a channel ID.
```json
{"type": "setup_channel", "alias": "basicos", "channel_id": "123456"}
```

### `command`
Sends a message as a user through the bot's real message pipeline.
```json
{"type": "command", "command": "!ac 1", "executor_id": "student_luis", "channel_id": "#basicos", "ref": "luis_ac"}
```
* `command` (required): the raw command. In Mock Script Mode a blank command is invalid.
* `executor_id` (required): a registered alias (or a registered user ID). **Strict alias enforcement**: unless `executor_name` is given, the executor must be registered with `setup_alias`.
* `channel_id` (optional): a channel ID or `#alias`. In Mock Script Mode an unregistered `#alias` is an error.
* `ref` (optional, Mock Script Mode only): a name for the message this command creates, so later steps can point at it. Names use `[A-Za-z0-9_-]`, must be unique, and must not be a reserved keyword (`last_command`, `last_bot_message`, `last_modal`) or look like `mock_msg_N`.
* `roles`: decoded but ignored. Use `setup_roles`.

Every command gets a message ID `mock_msg_N`, counting from 1 in command order.

### `reaction` (Mock Script Mode only)
A user adds an emoji reaction to a message through the bot's real reaction pipeline.
```json
{"type": "reaction", "emoji": "✅", "target": "luis_ac", "executor_id": "mentor_pedro"}
```
* `emoji`, `executor_id`, `target` are required; `channel_id` is optional and defaults to the channel of the target message.
* Any emoji is accepted, but only ✅ ❌ (AC proposal review) and 👍 👎 (confirmations) have handlers. Confirmations cannot be driven end to end yet (see [limits](#current-limits)).

### Targets
`target` (in `reaction`, `expect`, and the proposal checks) names a message that an **earlier** command created:
* a `ref` defined before the line;
* `last_command`: the most recent command step;
* a raw `mock_msg_N` that was already issued.

Anything else is an invalid script. `last_bot_message` and `last_modal` are reserved for the fake Discord client and are rejected for now.

### `expect` (Mock Script Mode only)
Asserts what the bot said during the **most recent `command` or `reaction`** step (its *event window*). Several `expect`/`check` steps may follow one action; setup steps do not reset the window. An `expect` before any action is invalid.

```json
{"type": "expect", "none": true}
{"type": "expect", "kind": "reaction", "target": "luis_ac", "reactions": ["🎈"], "removed": ["✅", "❌"]}
{"type": "expect", "kind": "message", "contains": "already solved", "not_contains": "Unexpected error", "count": 1}
{"type": "expect", "contains": ["Maria", "3"]}
```

| Field | Meaning |
|---|---|
| `none` | The selection must be empty. Only the filters below may accompany it. |
| `kind` | Filter: `message`, `reply`, `embed`, `reaction`, `file`, `pagination` or `confirmation`. |
| `target` | Filter: only events that reply or react to that message. |
| `channel_id` | Filter: only events sent to that channel (`#alias` accepted). |
| `count` | Exactly this many events in the selection (at least 1; use `none` for zero). |
| `contains` | String or array. At least one event must contain **every** string (substring of its text). |
| `not_contains` | String or array. **No** event in the selection may contain any of them. |
| `reactions` / `removed` | Emojis the event adds / clears; every listed emoji must be present. |

The selection is the window filtered by `kind`, `target` and `channel_id`. Without `none` it must not be empty, and the positive matchers (`contains`, `reactions`, `removed`) must all hold for one single event. An `expect` needs at least one condition. `not_contains` alone still requires a non-empty selection; use `none` to assert silence.

Matching text: an event's text is its content, every embed's title, description, field names and values and footer, component labels, and file names, joined by newlines. It is the **raw** text the bot produced: mentions appear as `<@3000>` (IDs), and `@alias` is **not** translated inside `contains`.

### `check` (Mock Script Mode only)
Reads the database (read-only) through the datastore. Exactly one block per step; `user` must be a registered alias.

```json
{"type": "check", "solved": {"user": "student_luis", "problem": 1}}
{"type": "check", "not_solved": {"user": "student_luis", "problem": 1}}
{"type": "check", "pending_proposal": {"target": "luis_ac", "user": "student_luis", "problem": 1}}
{"type": "check", "no_pending_proposal": {"target": "luis_ac"}}
{"type": "check", "problem_exists": {"id": 1}}
{"type": "check", "not_problem_exists": {"id": 1}}
```
`pending_proposal` fails when no `!ac` proposal is waiting for review on that message; its `user` and `problem` are optional extra conditions.

---

## Events

Every message the bot hands to its sender becomes one event. The runner prints them as `  event: {json}` lines after each action step (Mock Script Mode), and `expect` matches against exactly these fields:

| Field | Meaning |
|---|---|
| `kind` | `message`, `reply`, `embed`, `reaction`, `file`, `pagination`, `confirmation` |
| `channel_id` | Channel the output goes to |
| `target` | Message the output replies or reacts to |
| `content` | Message text |
| `embeds` | `title`, `description`, `footer`, `fields` (`name`, `value`); for lists, every page the bot built |
| `components` | Flattened buttons and selects (`type`, `label`, `custom_id`, `disabled`) |
| `reactions` / `removed` | Emojis added / cleared. A `confirmation` always carries 👍 👎. |
| `files` | Attached file names (the image bytes are not inspected; verify the numbers with `check`) |
| `confirmation_args` | Arguments of a pending confirmation |

Events print as compact JSON without HTML escaping, so `<@3000>` appears literally.

Besides events, each action step reports **error logs** (`  error log: ...`): everything the bot logged at error level during the step. They never fail a step on their own (a denied command logs one by design), but they appear in failure reports. A **panic** recovered in a handler fails the step (exit `1`).

---

## Alias Resolution

To avoid long numeric IDs inside command strings, use the `@` and `#` prefixes.

1. The command string is split on spaces into tokens.
2. **User mentions**: a token `@student_maria` becomes `<@user_id>` when the alias is registered.
3. **Channel IDs**: a token `#basicos` becomes the raw channel ID (e.g. `!link_rooms advanced_go #basicos` becomes `!link_rooms advanced_go 123456`).

Matching is token based, so `@bob` never shadows `@bobby`.

---

## Console Output Reference

The console sender prints every dispatched message in a readable form (the `[BOT ...]` lines), immediately followed by the structured `event:` line:

* **Simple Message**: `[BOT MESSAGE -> #123456]: User student_luis has already solved problem 1`
* **Reply**: `[BOT REPLY -> msg:mock_msg_3 in #123456]: ...`
* **Embed**: `[BOT EMBED -> #123456]: [Scores] Maria (3 ACs), Luis (1 AC)`
* **Reaction**: `[BOT REACTION -> msg:mock_msg_8 in #123456]: +[✅ ❌] / -[]`
* **Pagination Embed**: `[BOT PAGINATION -> #123456]: Pagination embed sent` (the event carries all pages)
* **File Attachment**: `[BOT FILE -> #123456]: 1 files attached (table.png)`
* **Confirmation Prompt**: `[BOT CONFIRMATION -> msg:mock_msg_14 in #123456]: ⚠️ WARNING: This will delete class...`

Each step also prints a header such as `[line 25] command "!ac 1" by student_luis in #basicos (ref luis_ac = mock_msg_5)` and, for `expect`/`check`, a `PASS` or `FAIL` suffix. A run ends with `PASS <path> (<n> steps)`.

---

## Current limits

Not scriptable yet (they need the fake Discord client planned in issue #141): slash commands, buttons, modals, autocomplete, attachments, 👍/👎 confirmations end to end (so `!remove_problem` and `!exterminate_class` stop at the confirmation prompt), and reacting to a message the **bot** sent (`last_bot_message`). Output is also not checked against Discord's payload limits yet. See [What cannot be verified offline](../.ai/TESTING.md#what-cannot-be-verified-offline) for what no offline run can prove.

## Library entry point

`script.NewMockEnv(script.MockEnvConfig{Config, Seed, DBPath, Out})` builds the exact same environment the binary uses in Mock Script Mode (in-memory DB, fake provider, bot, runner, event and error-log capture) and is what `scenarios/scenarios_test.go` calls. It hooks the global `logger.Log`, so tests that build one must not run in parallel and must `Close()` it.
