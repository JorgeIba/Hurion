package services

import (
	"testing"
	"time"

	"github.com/JorgeIba/Hurion/app/data"
	"github.com/JorgeIba/Hurion/app/providers/github"
	"github.com/stretchr/testify/assert"
)

func TestDiffPullRequests(t *testing.T) {
	t.Parallel()
	const repo = "o/r"
	t0 := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	t1 := t0.Add(time.Hour)
	merged := t1
	msg := "msg-1"

	pr := func(number int, state string, draft bool) github.PullRequest {
		p := github.PullRequest{Number: number, State: state, Draft: draft, AuthorLogin: "alice", UpdatedAt: t1}
		if state == "merged" {
			p.State, p.MergedAt = "closed", &merged
		}
		return p
	}
	stored := func(number int, state string, messageID *string) data.GitHubPullRequest {
		return data.GitHubPullRequest{Repo: repo, PRNumber: number, State: state, MessageID: messageID, UpdatedAt: t0}
	}
	// other keeps the repo out of baseline mode.
	other := stored(99, PullRequestOpen, nil)

	tests := []struct {
		name       string
		stored     []data.GitHubPullRequest
		fetched    []github.PullRequest
		ignore     []string
		wantEvents []PullRequestEventKind
		wantRows   map[int]string // pr number -> persisted state
	}{
		{
			name:     "baseline records every PR silently",
			fetched:  []github.PullRequest{pr(1, "open", false), pr(2, "open", true), pr(3, "merged", false), pr(4, "closed", false)},
			wantRows: map[int]string{1: PullRequestOpen, 2: PullRequestDraft, 3: PullRequestMerged, 4: PullRequestClosed},
		},
		{
			name:       "announces a new open PR",
			stored:     []data.GitHubPullRequest{other},
			fetched:    []github.PullRequest{pr(1, "open", false)},
			wantEvents: []PullRequestEventKind{PullRequestAnnounce},
			wantRows:   map[int]string{1: PullRequestOpen},
		},
		{
			name:     "never announces a new draft",
			stored:   []data.GitHubPullRequest{other},
			fetched:  []github.PullRequest{pr(1, "open", true)},
			wantRows: map[int]string{1: PullRequestDraft},
		},
		{
			name:       "announces a draft that became ready after baseline",
			stored:     []data.GitHubPullRequest{other, stored(1, PullRequestDraft, nil)},
			fetched:    []github.PullRequest{pr(1, "open", false)},
			wantEvents: []PullRequestEventKind{PullRequestAnnounce},
			wantRows:   map[int]string{1: PullRequestOpen},
		},
		{
			name:       "announces a baseline-recorded draft that became ready",
			stored:     []data.GitHubPullRequest{stored(1, PullRequestDraft, nil)},
			fetched:    []github.PullRequest{pr(1, "open", false)},
			wantEvents: []PullRequestEventKind{PullRequestAnnounce},
			wantRows:   map[int]string{1: PullRequestOpen},
		},
		{
			name:     "never announces a PR recorded open at baseline",
			stored:   []data.GitHubPullRequest{stored(1, PullRequestOpen, nil)},
			fetched:  []github.PullRequest{pr(1, "open", false)},
			wantRows: map[int]string{1: PullRequestOpen},
		},
		{
			name:     "does not announce twice once the announced row is stored",
			stored:   []data.GitHubPullRequest{other, stored(1, PullRequestOpen, nil)},
			fetched:  []github.PullRequest{pr(1, "open", false)},
			wantRows: map[int]string{1: PullRequestOpen},
		},
		{
			name:     "does not re-announce a posted PR that went back to draft and is ready again",
			stored:   []data.GitHubPullRequest{other, stored(1, PullRequestDraft, &msg)},
			fetched:  []github.PullRequest{pr(1, "open", false)},
			wantRows: map[int]string{1: PullRequestOpen},
		},
		{
			name:     "records an ignored author's PR silently",
			stored:   []data.GitHubPullRequest{other},
			fetched:  []github.PullRequest{pr(1, "open", false)},
			ignore:   []string{"alice"},
			wantRows: map[int]string{1: PullRequestOpen},
		},
		{
			name:       "emits merged for a posted PR",
			stored:     []data.GitHubPullRequest{stored(1, PullRequestOpen, &msg)},
			fetched:    []github.PullRequest{pr(1, "merged", false)},
			wantEvents: []PullRequestEventKind{PullRequestMergedEvent},
			wantRows:   map[int]string{1: PullRequestMerged},
		},
		{
			name:     "does not emit merged twice",
			stored:   []data.GitHubPullRequest{stored(1, PullRequestMerged, &msg)},
			fetched:  []github.PullRequest{pr(1, "merged", false)},
			wantRows: map[int]string{1: PullRequestMerged},
		},
		{
			name:     "does not emit merged for a PR that was never posted",
			stored:   []data.GitHubPullRequest{stored(1, PullRequestOpen, nil)},
			fetched:  []github.PullRequest{pr(1, "merged", false)},
			wantRows: map[int]string{1: PullRequestMerged},
		},
		{
			name:       "emits closed for a posted PR closed without merge",
			stored:     []data.GitHubPullRequest{stored(1, PullRequestOpen, &msg)},
			fetched:    []github.PullRequest{pr(1, "closed", false)},
			wantEvents: []PullRequestEventKind{PullRequestClosedEvent},
			wantRows:   map[int]string{1: PullRequestClosed},
		},
		{
			name:     "does not emit closed twice",
			stored:   []data.GitHubPullRequest{stored(1, PullRequestClosed, &msg)},
			fetched:  []github.PullRequest{pr(1, "closed", false)},
			wantRows: map[int]string{1: PullRequestClosed},
		},
		{
			name:     "reopening only updates state",
			stored:   []data.GitHubPullRequest{stored(1, PullRequestClosed, &msg)},
			fetched:  []github.PullRequest{pr(1, "open", false)},
			wantRows: map[int]string{1: PullRequestOpen},
		},
		{
			name:     "skips unchanged rows",
			stored:   []data.GitHubPullRequest{{Repo: repo, PRNumber: 1, State: PullRequestOpen, MessageID: &msg, UpdatedAt: t1}},
			fetched:  []github.PullRequest{pr(1, "open", false)},
			wantRows: map[int]string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			events, rows := DiffPullRequests(repo, tt.stored, tt.fetched, tt.ignore)

			var kinds []PullRequestEventKind
			for _, event := range events {
				kinds = append(kinds, event.Kind)
				assert.Equal(t, event.PullRequest.Number, event.Row.PRNumber)
			}
			assert.Equal(t, tt.wantEvents, kinds)

			gotRows := map[int]string{}
			for _, row := range rows {
				assert.Equal(t, repo, row.Repo)
				assert.Equal(t, t1, row.UpdatedAt)
				gotRows[row.PRNumber] = row.State
			}
			assert.Equal(t, tt.wantRows, gotRows)
		})
	}
}

func TestDiffPullRequestsKeepsPostedIDs(t *testing.T) {
	t.Parallel()
	ids := []*string{new("chan"), new("msg"), new("thread")}
	stored := []data.GitHubPullRequest{{Repo: "o/r", PRNumber: 1, State: PullRequestOpen, ChannelID: ids[0], MessageID: ids[1], ThreadID: ids[2]}}
	merged := time.Now()

	events, rows := DiffPullRequests("o/r", stored, []github.PullRequest{{Number: 1, State: "closed", MergedAt: &merged, UpdatedAt: merged}}, nil)

	want := data.GitHubPullRequest{Repo: "o/r", PRNumber: 1, State: PullRequestMerged, ChannelID: ids[0], MessageID: ids[1], ThreadID: ids[2], UpdatedAt: merged}
	assert.Equal(t, []data.GitHubPullRequest{want}, rows)
	assert.Equal(t, []PullRequestEvent{{Kind: PullRequestMergedEvent, PullRequest: github.PullRequest{Number: 1, State: "closed", MergedAt: &merged, UpdatedAt: merged}, Row: want}}, events)
}
