# 📊 Scoreboard Exporter & Discord Activity Pipeline

This document details the **Scoreboard Exporter** pipeline, its architectural motivation, opt-in feature flag configuration, storage provider implementations, and cloud production deployment.

---

## 1. Problem & Architectural Motivation (Why the Exporter Exists)

### A. The Discord Image Legibility Issue
For algorithms club classes with 30+ students and 50+ problems, generating a single PNG table image (`!score`) resulted in massive images that Discord automatically downscaled to a 500px preview width in the chat UI. All text became completely unreadable unless users manually downloaded the file.

### B. The Interactive Web Scoreboard Solution
To solve legibility, Hurion provides an interactive React 19 web application hosted on Azure Static Web Apps and accessible directly via Discord embeds (`!score`) or as an embedded Discord Activity. The web frontend requires student score data to render responsive tables, topic filtering, and sorting.

### C. Data Push (Static JSON) vs Data Pull (Live API Queries)
We explicitly avoided building a live `GET /api/score` web server reading SQLite on demand for three key architectural reasons:
1. **SQLite Concurrency (`SQLITE_BUSY`)**: Avoids multi-process file locking conflicts when a web server reads SQLite while Litestream and the bot write to it.
2. **Zero Database Load on Web Views**: 100 users opening the scoreboard fetch static JSON files from Azure Blob Storage / CDN without executing a single query on the SQLite database.
3. **Zero Bot Command Latency**: An in-process SQLite driver update hook catches writes asynchronously, and a background worker debounces writes over 800ms to compile JSON files in the background without delaying bot commands.

---

## 2. Opt-In Feature Flag & Makefile Integration

The Scoreboard Exporter is **opt-in** and strictly disabled by default to save resources in lightweight or test environments.

### CLI Flag
* `--exporter`: Enables the background `ScoreboardExporterWorker` and SQLite driver update hook.

### Running via `make`
All execution is unified through the project `Makefile` using composable flags:

```bash
# Run bot with Exporter enabled
make run FLAGS="--exporter"

# Run bot in full local Dev Mode (enables --seed and --exporter)
make run-dev

# Combine multiple flags dynamically
make run FLAGS="--seed --exporter"
```

---

## 3. Storage Providers

The exporter uses the `storage.BlobStorage` interface (`Save(ctx context.Context, name string, data []byte) error`) to support both cloud and local workflows:

### A. Local Development (`DiskStorage`)
* Automatically selected when Azure is not configured or cannot be initialized from the environment.
* Writes JSON files atomically (`writeAtomic` via temporary file and `os.Rename`) to `./data/exports/`.
* This includes `classes.json`, `<class_code>_score.json`, and the three batch schemas.

### B. Production Cloud (`AzureBlobStorage`)
* Selected when `AZURE_STORAGE_ACCOUNT` is set together with either `AZURE_STORAGE_CONNECTION_STRING` or `AZURE_STORAGE_KEY` via `storage.NewStorageFromEnv()`.
* Uses `AZURE_STORAGE_CONTAINER`, defaulting to `exports` when unset.
* Stream JSON byte buffers directly to Azure Blob Storage over HTTPS via the official Azure SDK for Go (`azblob`).

`AZURE_STORAGE_ACCOUNT` is required even when using a connection string. If both credential options are set, `AZURE_STORAGE_CONNECTION_STRING` takes precedence over `AZURE_STORAGE_KEY`. When neither credential option is set, the exporter writes to `./data/exports`; if Azure client initialization fails, it also falls back to disk. Errors during later uploads are logged without switching providers. See the [Configuration Reference](CONFIGURATION.md) for the full environment variable index.

The JSON Schemas are embedded from `app/batchschema/` into the bot binary and written through the same `Storage.Save` path as class and scoreboard exports. The web build does not copy or publish schema files.

### Best-effort publication
* The exporter runs only when the bot starts with `--exporter`. It publishes once on startup and again after database updates, using the configured storage provider.
* Storage errors are logged and do not disable Discord commands. If Blob Storage is unavailable, public exports can remain stale until a later triggered export succeeds; the worker does not run a timed retry loop.

---

## 4. Deployment

For the complete environment variable index, see the [Configuration Reference](CONFIGURATION.md). For container setup, see [README.Docker.md](../README.Docker.md); Azure VM provisioning is covered by [infra/README.md](../infra/README.md).

The public agent guide is served by the Static Web App at `${WEB_UI_BASE_URL}/llms.txt`.

> [!NOTE]
> For the hosted Web UI to read exported scoreboards directly, the Azure Blob Storage container must have public anonymous read access and CORS enabled (`GET, HEAD, OPTIONS`) for the Static Web App domain.

---

## 5. Scoreboard JSON Schema

Exported files (`<class_code>_score.json`) follow this JSON schema:

```json
{
  "classCode": "basics",
  "className": "Basics Level 2026",
  "problems": [
    {
      "id": 101,
      "name": "Two Sum",
      "url": "https://leetcode.com/problems/two-sum",
      "difficulty": "easy",
      "priority": "recommended",
      "topic": "Arrays",
      "createdAt": "2026-01-01T12:00:00Z"
    }
  ],
  "users": [
    {
      "userId": "123456789",
      "displayName": "Alice",
      "solvedCount": 1,
      "solved": [101],
      "solvedAt": {
        "101": "2026-12-08T21:15:00Z"
      }
    }
  ]
}
```

`difficulty` and `priority` contain canonical codes, or `null` when unassigned. Display labels belong to the frontend.

### Weekly history

Each user's `solvedAt` maps problem IDs to UTC timestamps from `solved_problems.solved_at`. Keys are decimal strings. Values use RFC 3339 with a trailing `Z` and optional fractional seconds. The existing primary key allows one recorded AC per user and problem.

On startup, Hurion adds the nullable `pending_confirmations.proposed_at` column to databases that lack it. This migration leaves existing `solved_problems` rows untouched.

- A new student proposal stores the current UTC timestamp. Replacing its pending message preserves the original timestamp.
- Approval copies the proposal timestamp into `solved_at` in the same transaction that removes the pending row. For legacy proposals with a null timestamp, approval uses the current time. Rejection records no solve.
- Direct and batch mentor entries use insertion time. Duplicate entries preserve the existing solve and its timestamp.

The exporter emits `{}` when no timestamps are available for a user. Older exports omit the field. The web client ignores invalid timestamps and IDs absent from `solved`. The cumulative fields `solved` and `solvedCount` remain independent of timestamp availability.

The web client uses `America/Mexico_City` for all viewers. Each interval includes Monday midnight and excludes the following Monday midnight. The client calculates both boundaries using calendar dates to account for historical clock changes. Problem `createdAt` has no effect on this grouping.

Publish a fresh class JSON file with the updated exporter to enable weekly history. When a mentor approves a proposal from an earlier week, the next export can change that week’s results.

---

## 6. Architecture References

* [ADR 0001: Discord Activity Scoreboard Architecture](adr/0001-discord-activity-scoreboard.md)
* [Scoreboard Web UI Guide](WEB_UI.md)
* [Litestream Backup Documentation](LITESTREAM.md)
