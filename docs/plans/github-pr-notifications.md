# Plan: GitHub pull request notifications in Discord

Status: approved design (2026-12-11), option A

## Goal

When someone opens a pull request in a configured GitHub repository, Hurion posts one message about it in a configured Discord channel and starts a thread on that message. When the pull request is merged (or closed), Hurion posts an update in the same thread.

Out of scope for v1: digests or "list of open PRs" messages. Each PR gets its own message.

## Constraint that decides the design

Production runs on an Azure VM **without a public IP** (`infra/README.md`). The bot only makes outbound connections. GitHub webhooks need an inbound HTTPS endpoint, so the bot cannot receive them without new infrastructure (public IP, tunnel, or relay).

## Options

| Option | How it works | Pros | Cons |
|---|---|---|---|
| **A. Bot polls GitHub (recommended)** | A background worker calls the GitHub REST API every ~60 s, compares results to SQLite, and posts what changed. | Outbound only, so it fits the infra. State (message and thread IDs) lives in the existing DB and Litestream backups. Configured like the rest of Hurion. Catches up after downtime. Makes the reviewer stretch goal possible. | Up to ~1 poll interval of delay. New Go code (~700–900 lines with tests). Needs a read-only GitHub token (the repo is public, but anonymous requests are limited to 60/hour). |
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
      mention_role_id: "456..." # required: role pinged on every new PR
      ignore_authors: ["dependabot[bot]"]  # optional
```

New env var: `GITHUB_TOKEN` (fine-grained PAT, read-only "Pull requests" on the repo). If the section is missing, the worker does not start. Config changes need a restart, like every other config field.

### Behavior

- **Baseline on first run:** PRs that exist when the feature is first enabled are recorded silently. This avoids flooding the channel with old PRs. The first poll of each repo is the baseline, even when the repo has no PRs yet; it is marked in `github_repo_polls`, so later PRs are announced.
- **New PR:** post an embed with the title, link, author and avatar, `head → base`, +/− lines and labels. Ping `mention_role_id` in the message content, with allowed mentions limited to that role. Then start a public thread on the message named `PR #138 · <title>` (cut to 100 characters).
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

Discord permissions needed in the channel: View Channel, Send Messages, Embed Links, Create Public Threads, Send Messages in Threads, Manage Threads (to archive), Mention the role (or make the role mentionable).

## Stretch goal: suggested reviewers

Status: implemented (stage 3). Drift from the sketch below:

- `github_identities(github_login PRIMARY KEY COLLATE NOCASE, user_id UNIQUE)`; logins are stored lowercase. Commands: `/github link login:<login> [user:<user>]`, `/github unlink [user:<user>]`, `/github whoami`, all private. Admin-only actions use `Authorizer.CanManageGitHubIdentities`.
- Requested reviewers are also listed in the PR announcement. Teams are shown as `org/team`, never mentioned.
- Each reviewer is shown once per PR: `github_pr_review_pings(repo, pr_number, github_login)` is loaded into `GitHubPullRequest.PingedReviewers` and written in the same transaction as the event's row, after the post succeeds. A removed and re-requested reviewer is not pinged again. Merged, closed and baseline PRs ping nobody.

The GitHub-to-Discord identity problem is real, but small:

- New table `github_identities(github_login PRIMARY KEY, user_id)`.
- `/github link <login>` lets users link themselves. Admins can link others. There is no OAuth proof, which is acceptable for a private server. Mentors can fix wrong links.
- When `requested_reviewers` on a PR changes, post "👀 Review requested: @discord-user" in the thread. Unlinked logins are shown as plain text.

This builds on the same poller and table. It does not change v1, so it can wait.

## Rollout (small PRs)

1. Config, GitHub client, table and queries, diff service, unit tests. No Discord output yet.
2. Worker, Discord presentation and publisher, thread creation, merge/close updates, `main.go` wiring, docs (`CONFIGURATION.md`, `ARCHITECTURE.md`).
3. (Stretch) Identity linking and reviewer pings.

## Decisions (2026-12-11)

1. Polling (option A).
2. Channel set in `config.yaml`: the `#bot-prs` channel.
3. Draft PRs are announced only when marked ready for review.
4. Closed-without-merge and reopen events are not posted. Threads are archived after merge (and silently on close).
5. Every new PR pings a configured role.
6. A read-only `GITHUB_TOKEN` is added to the production `.env`.
