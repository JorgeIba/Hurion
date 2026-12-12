package data

import (
	"testing"
	"time"

	"github.com/JorgeIba/Hurion/app/customerr/dataerr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGitHubPullRequests(t *testing.T) {
	t.Parallel()
	t1 := time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 12, 11, 9, 30, 0, 0, time.UTC)

	tests := []struct {
		name       string
		batches    [][]GitHubPullRequest
		closeDB    bool
		repo       string
		wantErr    bool
		assertFunc func(t *testing.T, rows []GitHubPullRequest)
	}{
		{
			name: "inserts rows and returns only the requested repo ordered by number",
			batches: [][]GitHubPullRequest{{
				{Repo: "o/r", PRNumber: 9, State: "draft", UpdatedAt: t1},
				{Repo: "o/r", PRNumber: 3, State: "open", UpdatedAt: t1},
				{Repo: "o/other", PRNumber: 1, State: "open", UpdatedAt: t1},
			}},
			repo: "o/r",
			assertFunc: func(t *testing.T, rows []GitHubPullRequest) {
				assert.Equal(t, []GitHubPullRequest{
					{Repo: "o/r", PRNumber: 3, State: "open", UpdatedAt: t1},
					{Repo: "o/r", PRNumber: 9, State: "draft", UpdatedAt: t1},
				}, rows)
			},
		},
		{
			name: "upsert overwrites state, IDs and updated_at",
			batches: [][]GitHubPullRequest{
				{{Repo: "o/r", PRNumber: 3, State: "open", UpdatedAt: t1}},
				{{Repo: "o/r", PRNumber: 3, State: "merged", ChannelID: ptrStr("c"), MessageID: ptrStr("m"), ThreadID: ptrStr("th"), UpdatedAt: t2}},
			},
			repo: "o/r",
			assertFunc: func(t *testing.T, rows []GitHubPullRequest) {
				assert.Equal(t, []GitHubPullRequest{
					{Repo: "o/r", PRNumber: 3, State: "merged", ChannelID: ptrStr("c"), MessageID: ptrStr("m"), ThreadID: ptrStr("th"), UpdatedAt: t2},
				}, rows)
			},
		},
		{
			name:    "returns a query error when the db is closed",
			closeDB: true,
			repo:    "o/r",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			db := setupDB(t)
			defer db.CloseDB()

			for _, batch := range tt.batches {
				require.NoError(t, db.UpsertGitHubPullRequests(batch))
			}
			if tt.closeDB {
				db.CloseDB()
				assert.IsType(t, &dataerr.QueryError{}, db.UpsertGitHubPullRequests([]GitHubPullRequest{{Repo: "o/r", PRNumber: 1, State: "open"}}))
			}

			rows, err := db.GetGitHubPullRequestsByRepo(tt.repo)
			if tt.wantErr {
				assert.IsType(t, &dataerr.QueryError{}, err)
				return
			}
			require.NoError(t, err)
			tt.assertFunc(t, rows)
		})
	}
}

func TestGitHubRepoPollMarker(t *testing.T) {
	t.Parallel()
	polledAt := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	row := GitHubPullRequest{Repo: "o/r", PRNumber: 1, State: "open", UpdatedAt: polledAt}

	tests := []struct {
		name       string
		setup      func(t *testing.T, db *DB)
		wantPolled bool
		wantRows   int
	}{
		{
			name:       "an unpolled repo has no marker",
			setup:      func(t *testing.T, db *DB) {},
			wantPolled: false,
		},
		{
			name: "marks a repo with zero pull requests",
			setup: func(t *testing.T, db *DB) {
				require.NoError(t, db.MarkGitHubRepoPolled("o/r", polledAt, nil))
			},
			wantPolled: true,
		},
		{
			name: "writes the rows together with the marker",
			setup: func(t *testing.T, db *DB) {
				require.NoError(t, db.MarkGitHubRepoPolled("o/r", polledAt, []GitHubPullRequest{row}))
			},
			wantPolled: true,
			wantRows:   1,
		},
		{
			name: "plain upserts do not mark the repo",
			setup: func(t *testing.T, db *DB) {
				require.NoError(t, db.UpsertGitHubPullRequests([]GitHubPullRequest{row}))
			},
			wantPolled: false,
			wantRows:   1,
		},
		{
			name: "a failed row write leaves no marker",
			setup: func(t *testing.T, db *DB) {
				_, err := db.conn.Exec("DROP TABLE github_pull_requests")
				require.NoError(t, err)
				assert.IsType(t, &dataerr.QueryError{}, db.MarkGitHubRepoPolled("o/r", polledAt, []GitHubPullRequest{row}))
				_, err = db.conn.Exec(embeddedSchema)
				require.NoError(t, err)
			},
			wantPolled: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			db := setupDB(t)
			defer db.CloseDB()
			tt.setup(t, db)

			got, polled, err := db.GetGitHubRepoPolledAt("o/r")
			require.NoError(t, err)
			assert.Equal(t, tt.wantPolled, polled)
			if tt.wantPolled {
				assert.Equal(t, polledAt, got)
			}
			rows, err := db.GetGitHubPullRequestsByRepo("o/r")
			require.NoError(t, err)
			assert.Len(t, rows, tt.wantRows)
		})
	}
}

func TestGitHubReviewPings(t *testing.T) {
	t.Parallel()
	db := setupDB(t)
	defer db.CloseDB()
	row := GitHubPullRequest{Repo: "o/r", PRNumber: 1, State: "open", UpdatedAt: time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)}

	require.NoError(t, db.UpsertGitHubPullRequests([]GitHubPullRequest{row}))
	rows, err := db.GetGitHubPullRequestsByRepo("o/r")
	require.NoError(t, err)
	assert.Nil(t, rows[0].PingedReviewers, "no pings yet")

	row.PingedReviewers = []string{"carol", "o/team"}
	require.NoError(t, db.UpsertGitHubPullRequests([]GitHubPullRequest{row}))
	row.PingedReviewers = []string{"bob", "carol"} // saving only adds pings
	require.NoError(t, db.UpsertGitHubPullRequests([]GitHubPullRequest{row, {Repo: "o/other", PRNumber: 1, State: "open", PingedReviewers: []string{"zed"}}}))

	rows, err = db.GetGitHubPullRequestsByRepo("o/r")
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, []string{"bob", "carol", "o/team"}, rows[0].PingedReviewers)
}

func TestGitHubIdentities(t *testing.T) {
	t.Parallel()
	db := setupDB(t)
	defer db.CloseDB()

	require.NoError(t, db.LinkGitHubIdentity("alice", "u1", false))
	require.NoError(t, db.LinkGitHubIdentity("bob", "u2", false))
	require.NoError(t, db.LinkGitHubIdentity("alice2", "u1", false), "relinking replaces the user's old login")
	require.NoError(t, db.LinkGitHubIdentity("alice2", "u1", false), "relinking the same login is allowed")
	assert.IsType(t, &dataerr.RowConflictError{}, db.LinkGitHubIdentity("BOB", "u3", false), "a taken login is not moved, ignoring case")
	require.NoError(t, db.LinkGitHubIdentity("BOB", "u3", true), "takeover moves a login from its old user")

	identities, err := db.GetGitHubIdentities()
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"alice2": "u1", "BOB": "u3"}, identities)

	removed, err := db.UnlinkGitHubIdentity("u3")
	require.NoError(t, err)
	assert.True(t, removed)
	removed, err = db.UnlinkGitHubIdentity("u3")
	require.NoError(t, err)
	assert.False(t, removed)

	identities, err = db.GetGitHubIdentities()
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"alice2": "u1"}, identities)
}

func TestExterminateUserRemovesGitHubIdentity(t *testing.T) {
	t.Parallel()
	db := setupDB(t)
	defer db.CloseDB()
	require.NoError(t, db.EnsureUser(User{UserID: "u1", DisplayName: "u1"}))
	require.NoError(t, db.LinkGitHubIdentity("alice", "u1", false))
	require.NoError(t, db.LinkGitHubIdentity("bob", "u2", false))

	require.NoError(t, db.ExterminateUser("u1"))

	identities, err := db.GetGitHubIdentities()
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"bob": "u2"}, identities)
}
