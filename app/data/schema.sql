CREATE TABLE IF NOT EXISTS users (
    user_id TEXT PRIMARY KEY,
    display_name TEXT NOT NULL,
    CONSTRAINT users_display_name_nonempty CHECK (trim(display_name) <> '')
);

CREATE TABLE IF NOT EXISTS classes (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    class_code TEXT UNIQUE,
    name TEXT
);

CREATE TABLE IF NOT EXISTS classrooms (
    room_id TEXT PRIMARY KEY,
    class_code TEXT NOT NULL,
    FOREIGN KEY (class_code) REFERENCES classes(class_code) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS class_access_roles (
    class_code TEXT NOT NULL,
    role_id TEXT NOT NULL,
    PRIMARY KEY (class_code, role_id),
    FOREIGN KEY (class_code) REFERENCES classes(class_code) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS problems (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT,
    url TEXT,
    class_id INTEGER,
    difficulty TEXT,
    topic TEXT,
    priority TEXT,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (class_id) REFERENCES classes(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS solved_problems (
    user_id TEXT,
    problem_id INTEGER,
    solved_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (user_id, problem_id),
    FOREIGN KEY (user_id) REFERENCES users(user_id) ON DELETE CASCADE,
    FOREIGN KEY (problem_id) REFERENCES problems(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS pending_confirmations (
    message_id TEXT,
    user_id TEXT,
    problem_id INTEGER,
    FOREIGN KEY (user_id) REFERENCES users(user_id) ON DELETE CASCADE,
    FOREIGN KEY (problem_id) REFERENCES problems(id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, problem_id)
);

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

-- A row means the repo's first poll (baseline) was saved.
CREATE TABLE IF NOT EXISTS github_repo_polls (
    repo TEXT PRIMARY KEY,
    polled_at TIMESTAMP NOT NULL
);

CREATE TABLE IF NOT EXISTS github_identities (
    github_login TEXT PRIMARY KEY COLLATE NOCASE,
    user_id TEXT NOT NULL UNIQUE
);

-- Reviewers (user logins and "org/team") already pinged for a PR; never pinged again.
CREATE TABLE IF NOT EXISTS github_pr_review_pings (
    repo TEXT NOT NULL,
    pr_number INTEGER NOT NULL,
    github_login TEXT NOT NULL,
    PRIMARY KEY (repo, pr_number, github_login)
);
