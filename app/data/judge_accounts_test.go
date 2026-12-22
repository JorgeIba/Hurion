package data

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/JorgeIba/Hurion/app/customerr/dataerr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	judgeCodeforces = "codeforces"
	judgeAtCoder    = "atcoder"
	staleTimestamp  = "2000-01-01 00:00:00"
)

const preJudgeAccountsSchema = `
CREATE TABLE users (
    user_id TEXT PRIMARY KEY,
    display_name TEXT NOT NULL,
    CONSTRAINT users_display_name_nonempty CHECK (trim(display_name) <> '')
);
CREATE TABLE classes (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    class_code TEXT UNIQUE,
    name TEXT
);
CREATE TABLE classrooms (
    room_id TEXT PRIMARY KEY,
    class_code TEXT NOT NULL,
    FOREIGN KEY (class_code) REFERENCES classes(class_code) ON DELETE CASCADE
);
CREATE TABLE class_access_roles (
    class_code TEXT NOT NULL,
    role_id TEXT NOT NULL,
    PRIMARY KEY (class_code, role_id),
    FOREIGN KEY (class_code) REFERENCES classes(class_code) ON DELETE CASCADE
);
CREATE TABLE problems (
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
CREATE TABLE solved_problems (
    user_id TEXT,
    problem_id INTEGER,
    solved_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (user_id, problem_id),
    FOREIGN KEY (user_id) REFERENCES users(user_id) ON DELETE CASCADE,
    FOREIGN KEY (problem_id) REFERENCES problems(id) ON DELETE CASCADE
);
CREATE TABLE pending_confirmations (
    message_id TEXT,
    user_id TEXT,
    problem_id INTEGER,
    FOREIGN KEY (user_id) REFERENCES users(user_id) ON DELETE CASCADE,
    FOREIGN KEY (problem_id) REFERENCES problems(id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, problem_id)
);
INSERT INTO users (user_id, display_name) VALUES ('legacy-user', 'Legacy Name');
`

func codeforcesAccount(userID, handle string) JudgeAccount {
	return JudgeAccount{UserID: userID, Judge: judgeCodeforces, Handle: handle}
}

func mustSaveAccount(t *testing.T, db *DB, account JudgeAccount) {
	t.Helper()
	require.NoError(t, db.SaveJudgeAccount(account, User{UserID: account.UserID, DisplayName: "name of " + account.UserID}))
}

func countJudgeAccountTables(t *testing.T, db *DB) int {
	t.Helper()
	var count int
	require.NoError(t, db.conn.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'judge_accounts'").Scan(&count))
	return count
}

func TestJudgeAccountsSchemaMigration(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		prepare    func(t *testing.T, path string)
		assertFunc func(t *testing.T, path string)
	}{
		{
			name: "schema applies twice to the same file",
			prepare: func(t *testing.T, path string) {
				first, err := NewDB(&DBConfig{DBPath: path, DBType: Test})
				require.NoError(t, err)
				first.CloseDB()
			},
			assertFunc: func(t *testing.T, path string) {
				second, err := NewDB(&DBConfig{DBPath: path, DBType: Test})
				require.NoError(t, err)
				defer second.CloseDB()
				assert.Equal(t, 1, countJudgeAccountTables(t, second), "judge_accounts must exist after reopening")
			},
		},
		{
			name: "existing database gains the table and keeps its rows",
			prepare: func(t *testing.T, path string) {
				legacy, err := sql.Open("sqlite3", path)
				require.NoError(t, err)
				defer legacy.Close()
				_, err = legacy.Exec(preJudgeAccountsSchema)
				require.NoError(t, err)
			},
			assertFunc: func(t *testing.T, path string) {
				db, err := NewDB(&DBConfig{DBPath: path, DBType: Test})
				require.NoError(t, err)
				defer db.CloseDB()
				assert.Equal(t, 1, countJudgeAccountTables(t, db), "judge_accounts must be created in the old database")
				user, err := db.GetUserByUserID("legacy-user")
				require.NoError(t, err)
				assert.Equal(t, "Legacy Name", user.DisplayName, "existing rows must be intact")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "hurion.sqlite")
			tt.prepare(t, path)
			tt.assertFunc(t, path)
		})
	}
}

func TestSaveJudgeAccount(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		setup      func(t *testing.T, db *DB)
		account    JudgeAccount
		user       User
		assertFunc func(t *testing.T, db *DB, err error)
	}{
		{
			name:    "round trips every field and creates the missing user",
			account: codeforcesAccount("u1", "Tourist"),
			user:    User{UserID: "u1", DisplayName: "Ana"},
			assertFunc: func(t *testing.T, db *DB, err error) {
				require.NoError(t, err)
				got, err := db.GetJudgeAccount("u1", judgeCodeforces)
				require.NoError(t, err)
				assert.Equal(t, "u1", got.UserID)
				assert.Equal(t, judgeCodeforces, got.Judge)
				assert.Equal(t, "Tourist", got.Handle)
				assert.WithinDuration(t, time.Now(), got.VerifiedAt, time.Minute)
				assert.Nil(t, got.LastSyncedAt, "a new account has never been synced")
				user, err := db.GetUserByUserID("u1")
				require.NoError(t, err)
				assert.Equal(t, "Ana", user.DisplayName)
			},
		},
		{
			name: "another user with the same handle in different case conflicts and leaves the first account unchanged",
			setup: func(t *testing.T, db *DB) {
				mustSaveAccount(t, db, codeforcesAccount("u1", "tourist"))
			},
			account: codeforcesAccount("u2", "TOURIST"),
			user:    User{UserID: "u2", DisplayName: "Bia"},
			assertFunc: func(t *testing.T, db *DB, err error) {
				assert.IsType(t, &dataerr.RowConflictError{}, err)
				first, getErr := db.GetJudgeAccount("u1", judgeCodeforces)
				require.NoError(t, getErr)
				assert.Equal(t, "tourist", first.Handle)
				_, getErr = db.GetJudgeAccount("u2", judgeCodeforces)
				assert.IsType(t, &dataerr.NotFoundError{}, getErr, "the rejected user must not gain an account")
			},
		},
		{
			name: "same handle on a different judge is allowed",
			setup: func(t *testing.T, db *DB) {
				mustSaveAccount(t, db, JudgeAccount{UserID: "u1", Judge: judgeAtCoder, Handle: "tourist"})
			},
			account: codeforcesAccount("u2", "tourist"),
			user:    User{UserID: "u2", DisplayName: "Bia"},
			assertFunc: func(t *testing.T, db *DB, err error) {
				require.NoError(t, err)
				byHandle, getErr := db.GetJudgeAccountByHandle(judgeCodeforces, "tourist")
				require.NoError(t, getErr)
				assert.Equal(t, "u2", byHandle.UserID)
			},
		},
		{
			name: "relinking replaces the handle, refreshes verified_at and clears last_synced_at",
			setup: func(t *testing.T, db *DB) {
				mustSaveAccount(t, db, codeforcesAccount("u1", "old"))
				_, err := db.conn.Exec("UPDATE judge_accounts SET verified_at = ?, last_synced_at = ?", staleTimestamp, staleTimestamp)
				require.NoError(t, err)
			},
			account: codeforcesAccount("u1", "new"),
			user:    User{UserID: "u1", DisplayName: "Ana"},
			assertFunc: func(t *testing.T, db *DB, err error) {
				require.NoError(t, err)
				accounts, getErr := db.GetJudgeAccountsByUserID("u1")
				require.NoError(t, getErr)
				require.Len(t, accounts, 1)
				assert.Equal(t, "new", accounts[0].Handle)
				assert.WithinDuration(t, time.Now(), accounts[0].VerifiedAt, time.Minute, "verified_at must be refreshed")
				assert.Nil(t, accounts[0].LastSyncedAt, "last_synced_at must be cleared")
			},
		},
		{
			name: "an Unknown display name does not overwrite a real name",
			setup: func(t *testing.T, db *DB) {
				require.NoError(t, db.EnsureUser(User{UserID: "u1", DisplayName: "Real Name"}))
			},
			account: codeforcesAccount("u1", "tourist"),
			user:    User{UserID: "u1", DisplayName: "Unknown"},
			assertFunc: func(t *testing.T, db *DB, err error) {
				require.NoError(t, err)
				user, getErr := db.GetUserByUserID("u1")
				require.NoError(t, getErr)
				assert.Equal(t, "Real Name", user.DisplayName)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			db := setupDB(t)
			defer db.CloseDB()
			if tt.setup != nil {
				tt.setup(t, db)
			}
			err := db.SaveJudgeAccount(tt.account, tt.user)
			tt.assertFunc(t, db, err)
		})
	}
}

func TestGetJudgeAccounts(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		setup      func(t *testing.T, db *DB)
		assertFunc func(t *testing.T, db *DB)
	}{
		{
			name: "handle lookup ignores case",
			setup: func(t *testing.T, db *DB) {
				mustSaveAccount(t, db, codeforcesAccount("u1", "tourist"))
			},
			assertFunc: func(t *testing.T, db *DB) {
				got, err := db.GetJudgeAccountByHandle(judgeCodeforces, "TOURIST")
				require.NoError(t, err)
				assert.Equal(t, "tourist", got.Handle)
				assert.Equal(t, "u1", got.UserID)
			},
		},
		{
			name: "missing accounts are not found",
			assertFunc: func(t *testing.T, db *DB) {
				_, err := db.GetJudgeAccount("u1", judgeCodeforces)
				assert.IsType(t, &dataerr.NotFoundError{}, err)
				_, err = db.GetJudgeAccountByHandle(judgeCodeforces, "tourist")
				assert.IsType(t, &dataerr.NotFoundError{}, err)
			},
		},
		{
			name: "accounts of a user are ordered by judge and an empty result is an empty slice",
			setup: func(t *testing.T, db *DB) {
				mustSaveAccount(t, db, codeforcesAccount("u1", "tourist"))
				mustSaveAccount(t, db, JudgeAccount{UserID: "u1", Judge: judgeAtCoder, Handle: "tourist"})
			},
			assertFunc: func(t *testing.T, db *DB) {
				accounts, err := db.GetJudgeAccountsByUserID("u1")
				require.NoError(t, err)
				require.Len(t, accounts, 2)
				assert.Equal(t, judgeAtCoder, accounts[0].Judge)
				assert.Equal(t, judgeCodeforces, accounts[1].Judge)

				none, err := db.GetJudgeAccountsByUserID("nobody")
				require.NoError(t, err)
				assert.NotNil(t, none)
				assert.Empty(t, none)
			},
		},
		{
			name: "last_synced_at is returned when set",
			setup: func(t *testing.T, db *DB) {
				mustSaveAccount(t, db, codeforcesAccount("u1", "tourist"))
				_, err := db.conn.Exec("UPDATE judge_accounts SET last_synced_at = ?", staleTimestamp)
				require.NoError(t, err)
			},
			assertFunc: func(t *testing.T, db *DB) {
				got, err := db.GetJudgeAccount("u1", judgeCodeforces)
				require.NoError(t, err)
				require.NotNil(t, got.LastSyncedAt)
				assert.Equal(t, 2000, got.LastSyncedAt.Year())
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			db := setupDB(t)
			defer db.CloseDB()
			if tt.setup != nil {
				tt.setup(t, db)
			}
			tt.assertFunc(t, db)
		})
	}
}

func TestDeleteJudgeAccount(t *testing.T) {
	t.Parallel()

	db := setupDB(t)
	defer db.CloseDB()
	mustSaveAccount(t, db, codeforcesAccount("u1", "tourist"))

	deleted, err := db.DeleteJudgeAccount("u1", judgeCodeforces)
	require.NoError(t, err)
	assert.True(t, deleted, "first delete removes the row")

	deleted, err = db.DeleteJudgeAccount("u1", judgeCodeforces)
	require.NoError(t, err)
	assert.False(t, deleted, "second delete finds nothing")
}

func TestExterminateUserCascadesToJudgeAccounts(t *testing.T) {
	t.Parallel()

	db := setupDB(t)
	defer db.CloseDB()
	mustSaveAccount(t, db, codeforcesAccount("u1", "tourist"))
	mustSaveAccount(t, db, codeforcesAccount("u2", "petr"))

	require.NoError(t, db.ExterminateUser("u1"))

	accounts, err := db.GetJudgeAccountsByUserID("u1")
	require.NoError(t, err)
	assert.Empty(t, accounts, "exterminated user keeps no accounts")
	_, err = db.GetJudgeAccount("u2", judgeCodeforces)
	assert.NoError(t, err, "other users keep their accounts")
}
