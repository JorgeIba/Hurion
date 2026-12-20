# Plan: GitHub pull request notifications in Discord

Status: approved design (2026-12-11), option A. Stage 3 revised 2026-12-19 at the user's request.

## Goal

When someone opens a pull request in a configured GitHub repository, Hurion posts one message about it in a configured Discord channel and starts a thread on that message. When the pull request is merged (or closed), Hurion posts an update in the same thread.

Out of scope for v1: digests or "list of open PRs" messages. Each PR gets its own message.

## Constraint that decides the design

Production runs on an Azure VM **without a public IP** (`infra/README.md`). The bot only makes outbound connections. GitHub webhooks need an inbound HTTPS endpoint, so the bot cannot receive them without new infrastructure (public IP, tunnel, or relay).

## Options

| Option | How it works | Pros | Cons |
|---|---|---|---|
| **A. Bot polls GitHub (recommended)** | A background worker calls the GitHub REST API every ~60 s, compares results to SQLite, and posts what changed. | Outbound only, so it fits the infra. State (message and thread IDs) lives in the existing DB and Litestream backups. Configured like the rest of Hurion. Catches up after downtime. | Up to ~1 poll interval of delay. New Go code (~700–900 lines with tests). Needs a read-only GitHub token (the repo is public, but anonymous requests are limited to 60/hour). |
| B. GitHub Action calls Discord | A `pull_request` workflow uses the bot token to post through the Discord REST API. | Instant. No bot code. | The bot token must be stored as a GitHub secret. PRs from forks need `pull_request_target` (a security risk). No state: the thread must be found again by name. Configured in GitHub, not in Hurion. |
| C. Inbound webhook | GitHub POSTs events to the bot. | Instant, event-driven. | Needs a public endpoint, which the infra deliberately avoids. |

## Recommended design (option A)

### Configuration (`config.yaml`)

```yaml
github_notifications:
  poll_interval: 60s          # optional, default 60s, minimum 30s
  repos:
    - repo: "JorgeIba/Hurion"
      channel_id: "123..."    # ID of the #bot-prs text channel
      mention_role_id: "456..." # required: ID of the @hurionreviewers role, pinged in each new PR thread
      ignore_authors: ["dependabot[bot]"]  # optional
```

New env var: `GITHUB_TOKEN` (fine-grained PAT, read-only "Pull requests" on the repo). If the section is missing, the worker does not start. Config changes need a restart, like every other config field.

### Behavior

- **Baseline on first run:** PRs that exist when the feature is first enabled are recorded silently. This avoids flooding the channel with old PRs. The first poll of each repo is the baseline, even when the repo has no PRs yet; it is marked in `github_repo_polls`, so later PRs are announced.
- **New PR:** post an embed with the title, link, author and avatar, `head → base`, +/− lines and labels. Then start a public thread on the message named `PR #138 · <title>` (cut to 100 characters), and post the first thread message, which pings `mention_role_id` (the `@hurionreviewers` role). The root message mentions nobody. Details are in "Stage 3: reviewer role ping".
- **Drafts:** draft PRs are never announced. The first post happens when the PR is marked ready for review.
- **Merged:** post "✅ Merged by @login into `main`" in the thread, edit the root embed to show "Merged" (purple), then archive the thread.
- **Closed without merge:** nothing is posted. The thread is archived silently.
- **Reopened:** nothing is posted.
- **Downtime:** on restart, the next poll posts PRs opened, and merges that happened, during the downtime.
- **Opened and merged between polls** (or during downtime): the PR is still announced, then the merge is posted in its thread and the thread is archived. A PR first seen already closed without merge is recorded silently.
- A deleted message or thread is logged and skipped. It is not recreated.

### Polling details

- `GET /repos/{owner}/{repo}/pulls?state=all&sort=updated&direction=desc&per_page=50`. Page until `updated_at` is older than the last successful poll.
- Use the `ETag` / `If-None-Match` headers. An unchanged poll returns 304, which does not count against the rate limit.
- On 403/429, back off using the rate-limit headers.
- `github_repo_polls.polled_at` is the "since" watermark. After a poll whose events were all delivered, it moves to that poll's start time. Each poll fetches PRs updated since `polled_at` minus 5 minutes (clock skew margin). The ETag is kept in memory only.
- After a message is posted, later failures for that event (thread start, embed edit, archive) are only logged, so a retry never posts twice.

### Data

Two new tables in `schema.sql` (`CREATE TABLE IF NOT EXISTS`, so no migration is needed):

```sql
CREATE TABLE IF NOT EXISTS github_pull_requests (
    repo TEXT NOT NULL,
    pr_number INTEGER NOT NULL,
    state TEXT NOT NULL,            -- open | draft | merged | closed
    channel_id TEXT,
    message_id TEXT,                -- NULL = recorded at baseline, never posted
    thread_id TEXT,
    updated_at TIMESTAMP NOT NULL,
    PRIMARY KEY (repo, pr_number)
);

-- A row means the repo's baseline was saved. The baseline's PR rows and this
-- marker are written in one transaction. polled_at then advances after each
-- fully delivered poll and is the "since" watermark.
CREATE TABLE IF NOT EXISTS github_repo_polls (
    repo TEXT PRIMARY KEY,
    polled_at TIMESTAMP NOT NULL
);
```

Writes to these tables do not trigger scoreboard exports.

### Code layout (follows the existing layers)

| Layer | New piece |
|---|---|
| Provider | `providers/github/` — small HTTP client: list PRs, ETag, rate limits. No new dependency. |
| Data | Queries for `github_pull_requests` on `DataStore`, plus mocks (`make generate`). |
| Service | `services/pull_request_service.go` — pure diff: (stored rows, fetched PRs) → events `Announce` (opened non-draft, or became ready), `Merged`, `Closed`. Most of the tests go here. |
| Presentation | `presentation/discord/pull_request.go` — embed and thread messages. |
| Delivery | The `Dispatcher` is fire-and-forget, but we need the message ID back to start the thread. Add a small synchronous `ChannelPublisher` in `dispatcher/` (`SendMessage`, `StartThread`, `EditMessage`, `ArchiveThread`). Threads are channels, so posts in a thread use `SendMessage`. Any Discord 4xx except 429 is a permanent error. |
| Worker | `workers/pr_notifier.go` — ticker loop with `Start/Stop`, like `ScoreboardExporterWorker`. Started only in `ModeOnlineDaemon`, when the config section exists. |

Discord permissions needed in the channel: View Channel, Send Messages, Embed Links, Create Public Threads, Send Messages in Threads, Manage Threads (to archive), Read Message History (for the fallback reply when a thread cannot be started), Mention @everyone, @here, and All Roles (or make the `@hurionreviewers` role mentionable).

## Stage 3: reviewer role ping (revised 2026-12-19)

The earlier stretch goal (link GitHub logins to Discord users with `/github link`, ping each requested reviewer) is dropped for this iteration. Instead, a Discord role, `@hurionreviewers`, is tagged in every new PR thread. People who want to review are added to that role in Discord. Hurion stores nothing about reviewers.

- **Config:** no new field and no rename. `mention_role_id` holds the ID of the `@hurionreviewers` role. The name stays accurate (the bot mentions this role) and avoids churn in stage 2.
- **Announce flow:**
  1. Post the root message (embed only) in the channel. It mentions nobody: `AllowedMentions{Parse: []}`, never a nil `AllowedMentions`.
  2. Start the thread on it, as in stage 2.
  3. Post the first thread message: `<@&ROLE> New PR ready for review.` Allowed mentions: `Parse: []` and `Roles: [ROLE]`.
  - A draft that becomes ready goes through the same Announce path, so it gets the ping too.
  - A PR that is already merged when it is announced (opened and merged between polls) gets no ping. Its thread is still created, the merge is posted, and the thread is archived.
- **Thread members:** a mention in a public thread adds the mentioned users to the thread. It is expected, but not verified, that a role mention adds the role's members (Discord may cap this for large roles). If it does not, members still get the ping and only miss the merge update. Verify after deploy.
- **If the thread cannot be started:** post the same ping in the channel instead, as a reply to the root message. The reply uses `fail_if_not_exists=false`, so it still posts if the root message was deleted. Allowed mentions are the role only, with `replied_user` false. If the fallback reply also fails, log it. The row is still saved with the message ID and no thread ID.
- **Ping failures:** a transient error (429, 5xx, network) on the ping (thread message or fallback reply) is retried once, right away, inside the same delivery. A permanent error (any other 4xx) is not retried. That cannot double post the root message. If it still fails, it is logged and not retried on a later poll, so that PR gets no reviewer notification. This is accepted to avoid double posts; someone can tag the role by hand.
- **Failures after the root message is sent** (thread start, ping): log them only, as in stage 2. A retry never posts the root message twice. The row is saved with the message ID, and the thread ID when there is one.
- **No pings anywhere else:** merge messages, edits and archives mention nobody.
- **Out of scope:** GitHub `requested_reviewers`, identity linking, and the `/github` slash command. There are no new tables.
- **Permissions:** unchanged. The bot needs "Mention @everyone, @here, and All Roles" in the channel, or `@hurionreviewers` must be mentionable. Without either, Discord still sends the message but pings nobody, and returns no error. After deploy, confirm that a role member gets a notification from the thread message.
- **Code that changes:**
  - `BuildPullRequestAnnouncement` loses the role argument and the content, and its allowed mentions are set to empty.
  - A new builder for the ping, with an optional reply reference.
  - The worker's Announce branch.
  - Tests for the above.
  - `docs/CONFIGURATION.md`, `docs/ARCHITECTURE.md` and the comment in `config.example.yaml`.

## Rollout (small PRs)

1. Config, GitHub client, table and queries, diff service, unit tests. No Discord output yet.
2. Worker, Discord presentation and publisher, thread creation, merge/close updates, `main.go` wiring, docs (`CONFIGURATION.md`, `ARCHITECTURE.md`).
3. Move the role ping from the root message to the first message in the PR thread, tagging the `@hurionreviewers` role.

## Decisions (2026-12-11)

1. Polling (option A).
2. Channel set in `config.yaml`: the `#bot-prs` channel.
3. Draft PRs are announced only when marked ready for review.
4. Closed-without-merge and reopen events are not posted. Threads are archived after merge (and silently on close).
5. Every new PR pings a configured role. Revised 2026-12-19: the role is `@hurionreviewers`, and it is pinged in the PR's thread, not in the root message.
6. A read-only `GITHUB_TOKEN` is added to the production `.env`.
7. (2026-12-19) Identity linking and per-reviewer pings are dropped for this iteration. Reviewers join the `@hurionreviewers` role in Discord.
