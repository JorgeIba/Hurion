# ADR 0005: Judge Account Sync

* **Status**: Accepted
* **Date**: 2026-12-08

---

## 1. Context

Students solve problems on external online judges. Today an AC (accepted solution) enters Hurion in one of two ways: a mentor approves a student's proposal, or a mentor records it directly. Both depend on a mentor's time, and the judge already knows the answer.

Hurion should let a student link an online-judge account to their Discord identity and import accepted submissions from the judge's public API. The first judge is Codeforces. The design must stay judge-agnostic, so adding AtCoder, CodeChef, or another judge means implementing one interface and registering it.

Constraints that shape the design:

* `app/data/schema.sql` has no migration mechanism. `CREATE TABLE IF NOT EXISTS` creates new tables in existing databases but does not change existing ones.
* The `problems` table stores a `name` and a `url`, with no judge or contest metadata.
* Codeforces allows at most one API request every two seconds and fails excess requests with `Call limit exceeded`.
* Codeforces has no method that reports AC status for a list of problems.
* Handle ownership must be proven without credentials, because the API is anonymous and Hurion stores no secrets for judges.

## 2. Decision

### Scope

The first iteration supports Codeforces only. These are out of scope:

* mentor-driven linking
* class-wide or scheduled sync
* Codeforces group contests
* matching Div. 1/Div. 2 twin problems published under different contest IDs
* prefix (`!`) versions of these commands and script-runner support (the script runner only executes prefix commands)

### Decisions

| Topic | Decision |
| --- | --- |
| Account storage | A judge-agnostic `judge_accounts` table; one account per user per judge; a handle is claimable once per judge |
| Linking | Self-service only, with proof of handle ownership (a compilation error on a randomly chosen problem, submitted after linking starts) |
| Sync permissions | Any server member can sync themselves, across every class they can access. Syncing another member covers only the target's classes that the invoker manages, as decided by `Authorizer.CanManageClasses`; with no such class, the sync is refused |
| Judge selection | Optional `judge` option; when omitted, sync every linked judge |
| Failure handling | Each judge succeeds or fails independently and commits separately |
| Problem matching | Derived from each problem's URL by the judge's parser; no schema change to `problems` |
| Report | Lists the ACs actually inserted by this call, per judge. A list too long for Discord is also attached in full as a text file |
| Solve time | `solved_at` is the sync time, matching other AC paths |
| Undo | A mentor-removed AC that is still accepted on the judge is recorded again by the next sync |

### Data model

```sql
CREATE TABLE IF NOT EXISTS judge_accounts (
    user_id        TEXT NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    judge          TEXT NOT NULL,
    handle         TEXT NOT NULL COLLATE NOCASE,
    verified_at    TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_synced_at TIMESTAMP,
    PRIMARY KEY (user_id, judge),
    UNIQUE (judge, handle)
);
```

* **New table, not a column:** a column on `users` would not reach existing databases, because `schema.sql` has no migrations. A new table does, through `CREATE TABLE IF NOT EXISTS`.
* **`judge`:** stores a canonical code (`codeforces`) validated in `service_model`. There is no `CHECK` constraint, following [ADR 0004](0004-problem-priority-metadata.md).
* **`handle`:** stores the canonical casing returned by the judge. Uniqueness is case-insensitive.
* **Verification in progress:** only verified accounts are stored. Challenges live in a bounded in-memory TTL cache and are lost on restart; the member starts linking again.
* **AC writes:** `AddACBatch` changes to return the inserted pairs. A new transactional write records a judge sync: it inserts ACs, deletes stale pending proposals, and updates `last_synced_at`.

### Judge port and registry

Services depend on a `Judge` interface, defined in `app/services/judges.go`; implementations live under `app/providers/judges/`.

A `JudgeRegistry` holds the registered judges in registration order and maps a problem URL to at most one judge. Verdicts are normalized (`Accepted`, `CompilationError`, `WrongAnswer`, and so on), so services never see judge-specific values.

Problem matching is derived from problem URLs. Each judge's parser turns a stored `problems.url` into a canonical key (Codeforces: `<contestId>/<INDEX>`, such as `1520/B`), and the same key format is produced for each submission. The `problems` table does not change.

The port differs from the original stage 1 plan, and later stages must use these names:

| Plan | Port |
| --- | --- |
| `VerificationProblem() VerificationProblem` | `RandomVerificationProblem(ctx) (VerificationProblem, error)` |
| `LookupHandle(ctx, handle) (string, error)` | `CanonicalHandle(ctx, handle) (string, error)` |
| `Submissions(ctx, handle, limit)` with `limit <= 0` for the full history | `MostRecentSubmissions(ctx, handle, count)` and `AllSubmissions(ctx, handle)`, both newest first |

Stage 2 verification uses `MostRecentSubmissions`; stage 3 sync uses `AllSubmissions`. Two methods replace the plan's "`limit <= 0` means everything" rule, so each call site says which one it wants.

`RandomVerificationProblem` takes a context and returns an error because it reads the problemset from the API (see Self-service verification), so starting a link must handle a judge error.

Problem indexes may start with a digit: problem 921 has index `03`. The key is `<contestId>/<INDEX>` with the index uppercased, and index characters are `[A-Za-z0-9]`, 1-4 long. This differs from the original stage 1 plan, whose rule required a leading letter.

### Codeforces data source

Sync reads the user's whole history with one `user.status?handle=<h>` call and filters it locally against the URLs of the candidate problems. A submission with `verdict == "OK"` is an AC; practice, virtual, and contest submissions all count. `user.info` resolves a handle and returns its canonical casing; `problemset.problems` supplies the verification problems.

Handles are validated locally before any request. `user.info` takes a `;`-separated list, so an unchecked handle could inject extra handles.

### Rate limit

Codeforces allows one request every two seconds. Hurion uses one process-wide limiter at 2.1 seconds, shared by every Codeforces client, so concurrent syncs and verifications queue behind each other instead of each assuming it owns the budget. A request that still fails with `Call limit exceeded` is retried once, through the limiter again. A second failure returns a typed rate-limit error. The client also sets a request timeout and returns typed errors for an invalid handle, an unknown handle, rate limiting, and an unavailable judge, so callers can show a reason without parsing messages.

### Self-service verification

A member proves they own a handle by submitting code that fails to compile to a problem Hurion picks at random, after linking starts. The member then presses **Verify**, and Hurion looks for a `CompilationError` submission on that problem newer than the start of linking.

The problem is drawn at random from every rated programming problem of a Codeforces contest with ID below 1000 (before mid-2018); unrated problems include April Fools and output-only rounds. The list is fetched once per client from `problemset.problems` and cached, because old contests do not change. There is no fixed list. Submissions are public, so a problem other people still attempt would let someone point at a classmate's own compilation error. Old problems get few new submissions, and the random draw from thousands of them makes an unrelated compilation error inside the verification window unlikely. A member who only submits code that does not compile is not affected by the problem's age or difficulty.

This differs from the original stage 1 plan, which used a fixed in-package list of at least 50 problems rated 3000 or higher.

### Per-judge isolation

Each judge runs with its own deadline and its own transaction. A failure, timeout, or rate limit on one judge does not affect the others, and judges that succeeded are committed. The report lists failed or skipped judges with a reason.

### Synced ACs and mentor approval

The judge is the source of truth, so a synced AC is recorded without mentor approval. Stale pending proposals for a recorded pair are deleted in the same transaction. A mentor can remove an AC, but if the problem is still accepted on the judge, the next sync records it again. Removal does not mark a pair as ignored.

### Gym problems

Gym problem URLs (`/gym/{c}/problem/{i}` and `/problemset/gymProblem/{c}/{i}`) are parsed like contest problems, with key `<contestId>/<INDEX>`. Gym submissions appear in `user.status`, so gym problems sync like other problems.

The live test (`go test -tags live -run TestLive ./app/providers/judges/codeforces/`) confirmed this on 2026-12-08. It took a non-ghost participant of gym contest 100001 from `contest.status` and found that 92 of that handle's latest 100 `user.status` submissions had a contest ID of 100000 or more.

## 3. Alternatives Considered

| Alternative | Reason not selected |
| --- | --- |
| A `users.codeforces_handle` column | `schema.sql` has no migrations, so the column would not reach existing databases. It also hard-codes one judge into `users`. |
| A Codeforces-specific table | A second judge would need another table and duplicate queries. A judge column on one table costs nothing extra. |
| Mentor-driven linking | Mentors cannot check handle ownership either, and it adds work for them. Self-service verification needs no mentor. |
| `contest.status` per contest | It needs one request per contest under a one-request-per-two-seconds limit, and it returns every participant's submissions. `user.status` returns one user's history in one call. |
| Matching problems by name | Names are not unique across judges, are edited by mentors, and differ between translations. URLs are stable and already stored. |

## 4. Consequences

* Students get ACs without waiting for a mentor. Mentors still control which problems exist, because only stored problems match.
* A new judge needs one `Judge` implementation, one registry entry, and one canonical code. The table, commands, and sync flow stay the same.
* Sync cost is one history request per judge, but the shared limiter makes concurrent syncs slow; each waits about two seconds per request.
* The sync reads the judge's whole history, so very large accounts produce a large response. The client caps the response body.
* Removing an AC does not stick while the judge still reports it. A mentor who wants a pair to stay removed has no way to say so in this iteration.
* Verification challenges are lost on restart. This is acceptable because linking takes a few minutes and the member can start again.
* Codeforces URLs are matched only by contest ID and index, so Div. 1/Div. 2 twin problems under different contest IDs are separate problems.
* The rate limit and the old-contest cutoff for verification are properties of the Codeforces provider. They must be reviewed if the Codeforces API changes.
* Starting verification can now fail: the first call per client makes one rate-limited `problemset.problems` request.
