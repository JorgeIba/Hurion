# Architecture

## Layers

The bot follows a layered architecture with clear separation of concerns:

| Layer | Responsibility | Key Packages |
|---|---|---|
| **Discord (Entry Point)** | Receives prefix messages, reactions, slash commands, modal submissions, and button interactions via `discordgo`. | `bot/` |
| **Command Routers** | The prefix router parses `!commands`; the interaction router dispatches slash commands, modals, and components. | `bot/commandrouter.go`, `bot/interactionrouter.go` |
| **Event Context** | Carries each Discord event and its dependencies into the controller handling it. | `context/` |
| **Reaction Router** | Handles emoji reactions for AC approvals and prefix-command confirmations. | `bot/reactionrouter.go` |
| **Controllers** | Handle requests, establish actor identity, adapt inputs, call services, and deliver results. Prefix and interaction handlers belong to this layer. | `controllers/` |
| **Adapters and Interaction Transport** | Map transport values and errors, encode or decode Discord inputs and component identifiers, and prepare attachments through a shared downloader. | `controllers/adapters/`, `controllers/interactiontransport/` |
| **Providers** | Fetch Discord membership and interact with external APIs (`DiscordProvider`). | `providers/` |
| **Services** | Own business rules and coordinate user, enrollment, class, problem, solution, and score operations independently of the command transport. | `services/` |
| **Data (Repository)** | Persist and query domain data through `DataStore`. Constraints, conditional writes, and transactions protect consistency at write time. | `data/` |
| **Presentation** | Build Discord messages and components, score images, and Excel/JSON exports from application results, without performing database operations or sending responses. | `presentation/` |
| **Dispatcher and Interaction Responder** | Deliver channel messages and reactions, and acknowledge, create, edit, or delete interaction responses through the Discord client. | `dispatcher/` |
| **Logger** | Structured logging via `logrus`. | `logger/` |
| **Custom Errors** | Typed errors per layer: `dataerr`, `serviceerr`, `discorderr`, `controllerserr`, `presentationerr`. | `customerr/` |

---

## Diagram

```mermaid
graph TB
    subgraph BotLayer["Bot Layer"]
        Discord[Discord Client]
        Prefix[Prefix Command Router]
        Interactions[Interaction Router]
        Reactions[Reaction Router]
        Context[Event Context]
    end

    subgraph ControllerLayer["Controller Layer"]
        AdminCtrl[Admin Controller]
        MentorCtrl[Mentor Controller]
        EnrolledCtrl[Enrolled Controller]
        GeneralCtrl[General Controller]
        MentorInteractions[Mentor Interaction Controllers]
        TransportAdapters[Adapters and Interaction Transport]
    end

    subgraph ProviderLayer["Provider Layer"]
        DiscordProvider[Discord Provider]
    end

    subgraph ServiceLayer["Service Layer"]
        UserService[User Service]
        EnrollmentService[Enrollment Service]
        ClassService[Class Service]
        ProblemService[Problem Service]
        SolutionService[Solution Service]
        ScoreService[Score Service]
    end

    subgraph DataLayer["Data Layer"]
        DataStore[DataStore Interface]
        Queries[Database Queries]
        DB[(SQLite)]
    end

    subgraph PresentationLayer["Presentation Layer"]
        DiscordPresentation[Discord Messages and Components]
        ImageRenderer[Score Image Renderer]
        Excelizer[Excel Exporter]
        JSONExport[JSON Exporters]
    end

    subgraph DeliveryLayer["Delivery Layer"]
        Dispatcher[Message Dispatcher]
        InteractionResponder[Interaction Responder]
    end

    %% Internal connections
    Discord --> Prefix
    Discord --> Interactions
    Discord --> Reactions
    DataStore --> Queries
    Queries --> DB

    %% Flow between layers
    Prefix --> Context
    Reactions --> Context
    Interactions --> Context
    Context --> ControllerLayer
    ControllerLayer --> ProviderLayer
    ControllerLayer --> ServiceLayer
    ControllerLayer --> PresentationLayer
    ControllerLayer --> DeliveryLayer
    ServiceLayer --> DataStore
```

## Command Handling

Prefix (`!`) and slash (`/`) command handlers are part of the controller layer. Their routers live in `bot/` and select the appropriate handler. Controllers adapt each transport to the same application-service and persistence pipeline; presentation and delivery use the representation appropriate to the request. For example, `!ac` and `/ac` share proposal creation and resolution services while using different inputs and responses.

Business validation belongs in services; transport parsing, external identity lookups, and response formatting belong at the boundaries. Protected services enforce authorization through `services.Authorizer`. The authorization implementation decides permissions from current role IDs supplied by `DiscordRoleSource`; it checks all affected classes using one membership lookup. Startup reconciliation uses the same services with a process actor allowed only to create classes and link configuration resources. Data operations enforce conditions that must hold at write time and use transactions for changes that must succeed or fail together. Controllers present service outcomes after the operation completes.

Command-specific workflows and input formats are documented in the [Command Reference](COMMANDS.md) and [Mentor JSON Batch Guide](MENTOR_BATCHES.md).

## GitHub PR Notifier

`workers/pr_notifier.go` runs only in online daemon mode, and only when `github_notifications` is configured (see [Configuration](CONFIGURATION.md)). Every `poll_interval` it lists each repository's pull requests through `providers/github`, compares them with `github_pull_requests` using `services.DiffPullRequests`, and delivers the resulting events in order through `dispatcher.ChannelPublisher`. Unlike the `Dispatcher`, the publisher is synchronous, so the worker gets the message and thread IDs back and stores them. Messages are built in `presentation/discord/pull_request.go`.

- The first poll of a repository records its pull requests without posting.
- A new pull request gets a message that mentions nobody and a public thread. The first thread message pings `mention_role_id` (the `@hurionreviewers` role); if the thread cannot be started, the ping is a reply to the message instead. A ping that fails with a transient error is retried once right away; a failed ping is then only logged, so the message is never posted twice. A pull request already merged when it is announced gets no ping. The role is pinged only when the bot has "Mention @everyone, @here, and All Roles" or the role is mentionable; otherwise Discord pings nobody and returns no error, so check a real notification after deploying. A merge is posted in the thread, the message is marked "Merged", and the thread is archived. A close archives the thread without a post.
- Each event's row is saved only after the event is delivered. A permanent Discord error (any 4xx except 429, such as missing permission or a deleted message) is logged and the row is saved. A transient error leaves the poll marker and ETag unchanged, so the next poll retries the events that were not delivered.
- `github_repo_polls.polled_at` is the "since" watermark. It moves to the poll's start time only when every event of that poll was delivered. Each poll fetches pull requests updated since `polled_at` minus 5 minutes, so the watermark also holds across restarts.

---

## Domain Concepts

To ensure clarity across the system, the bot utilizes the following domain concepts:

- **Enrolled User**: A user is considered "enrolled" or to have "access" to a class if they possess a Discord Role that has been linked to that class via the `class_access_roles` table (managed by `!link_roles`).
- **Active Student**: A user who has solved at least 1 problem (AC) in a specific class. This drives the `!users` and `!score` logic.

---

## Database Schema

The bot uses **SQLite** with 7 tables.

```mermaid
erDiagram
    users ||--o{ solved_problems : "has"
    users ||--o{ pending_confirmations : "proposes"
    classes ||--o{ classrooms : "has"
    classes ||--o{ class_access_roles : "grants access via"
    classes ||--o{ problems : "contains"
    problems ||--o{ solved_problems : "is solved in"
    problems ||--o{ pending_confirmations : "awaits confirmation for"

    users {
        TEXT user_id PK
        TEXT display_name
    }
    classes {
        INTEGER id PK
        TEXT class_code UK
        TEXT name
    }
    classrooms {
        TEXT room_id PK
        TEXT class_code FK
    }
    class_access_roles {
        TEXT class_code PK, FK
        TEXT role_id PK
    }
    problems {
        INTEGER id PK
        TEXT name
        TEXT url
        INTEGER class_id FK
        TEXT difficulty
        TEXT topic
        TEXT priority
        TIMESTAMP created_at
    }
    solved_problems {
        TEXT user_id PK, FK
        INTEGER problem_id PK, FK
        TIMESTAMP solved_at
    }
    pending_confirmations {
        TEXT message_id
        TEXT user_id PK, FK
        INTEGER problem_id PK, FK
    }
```

The DDL source of truth is [app/data/schema.sql](../app/data/schema.sql).

---

## Parameter Naming Conventions

| Format | Rule | Examples |
|---|---|---|
| `lowercase_snake` | Use lowercase letters, digits, and underscores; no spaces | `class_code` → `basics_2026` |
| `CamelUpperCase` | Can contain multiple words (quotes not needed) | `ProblemName` → `Two Sum`, `ClassName` → `Basicos 2025` |

The `difficulty` parameter accepts: `Easy`, `Medium`, `Hard`, or `-` to skip.
The `topic` parameter accepts any single word, or `-` to skip.

---

## Confirmation Flow

Dangerous commands (`!remove_problem`, `!clear_class`, `!exterminate_class`, `!exterminate`) trigger a **two-step confirmation flow**:

1. The bot sends an embedded warning message with 👍 and 👎 reactions.
2. The original command author reacts:
   - **👍** → The operation is executed and the embed is updated to "EXECUTED".
   - **👎** → The operation is cancelled and the embed is updated to "CANCELLED".

For **AC proposals** (`!ac <problem_id>` by enrolled users):

1. The bot adds ✅ and ❌ reactions to the user's message and records the proposal in `pending_confirmations`.
2. A **mentor** reacts:
   - **✅** → The AC is approved and recorded in `solved_problems`. The ✅/❌ reactions are replaced by 🎈 (**Accepted**).
   - **❌** → The proposal is rejected. The ✅/❌ reactions are replaced by 🗣️ (**Rejected**).
