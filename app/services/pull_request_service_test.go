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
	type event struct {
		Kind   PullRequestEventKind
		State  string // state of event.Row
		Number int
	}
	announce := event{PullRequestAnnounce, PullRequestOpen, 1}
	mergedEvent := event{PullRequestMergedEvent, PullRequestMerged, 1}

	tests := []struct {
		name       string
		baseline   bool
		stored     []data.GitHubPullRequest
		fetched    []github.PullRequest
		ignore     []string
		wantEvents []event
		wantRows   map[int]string // rows without an event: pr number -> state
	}{
		{
			name:     "baseline records every PR silently",
			baseline: true,
			fetched:  []github.PullRequest{pr(1, "open", false), pr(2, "open", true), pr(3, "merged", false), pr(4, "closed", false)},
			wantRows: map[int]string{1: PullRequestOpen, 2: PullRequestDraft, 3: PullRequestMerged, 4: PullRequestClosed},
		},
		{
			name:     "baseline of a repo with zero PRs records nothing",
			baseline: true,
			wantRows: map[int]string{},
		},
		{
			name:       "announces the first PR of a repo baselined with zero PRs",
			fetched:    []github.PullRequest{pr(1, "open", false)},
			wantEvents: []event{announce},
			wantRows:   map[int]string{},
		},
		{
			name:     "never announces a new draft",
			fetched:  []github.PullRequest{pr(1, "open", true)},
			wantRows: map[int]string{1: PullRequestDraft},
		},
		{
			name:       "announces a draft that became ready after baseline",
			stored:     []data.GitHubPullRequest{stored(1, PullRequestDraft, nil)},
			fetched:    []github.PullRequest{pr(1, "open", false)},
			wantEvents: []event{announce},
			wantRows:   map[int]string{},
		},
		{
			name:     "never announces a PR recorded open at baseline",
			stored:   []data.GitHubPullRequest{stored(1, PullRequestOpen, nil)},
			fetched:  []github.PullRequest{pr(1, "open", false)},
			wantRows: map[int]string{1: PullRequestOpen},
		},
		{
			name:     "does not announce a posted PR again",
			stored:   []data.GitHubPullRequest{stored(1, PullRequestOpen, &msg)},
			fetched:  []github.PullRequest{pr(1, "open", false)},
			wantRows: map[int]string{1: PullRequestOpen},
		},
		{
			name:     "does not re-announce a posted PR that went back to draft and is ready again",
			stored:   []data.GitHubPullRequest{stored(1, PullRequestDraft, &msg)},
			fetched:  []github.PullRequest{pr(1, "open", false)},
			wantRows: map[int]string{1: PullRequestOpen},
		},
		{
			name:     "records an ignored author's PR silently, ignoring case",
			fetched:  []github.PullRequest{pr(1, "open", false), pr(2, "merged", false)},
			ignore:   []string{"ALICE"},
			wantRows: map[int]string{1: PullRequestOpen, 2: PullRequestMerged},
		},
		{
			name:       "announces then merges a PR opened and merged between polls",
			fetched:    []github.PullRequest{pr(1, "merged", false)},
			wantEvents: []event{announce, mergedEvent},
			wantRows:   map[int]string{},
		},
		{
			name:       "announces then merges a never-posted draft merged between polls",
			stored:     []data.GitHubPullRequest{stored(1, PullRequestDraft, nil)},
			fetched:    []github.PullRequest{pr(1, "merged", false)},
			wantEvents: []event{announce, mergedEvent},
			wantRows:   map[int]string{},
		},
		{
			name:       "emits events oldest PR first, Announce before Merged",
			fetched:    []github.PullRequest{pr(3, "open", false), pr(2, "merged", false)},
			wantEvents: []event{{PullRequestAnnounce, PullRequestOpen, 2}, {PullRequestMergedEvent, PullRequestMerged, 2}, {PullRequestAnnounce, PullRequestOpen, 3}},
			wantRows:   map[int]string{},
		},
		{
			name:     "records a PR first seen closed without merge silently",
			fetched:  []github.PullRequest{pr(1, "closed", false)},
			wantRows: map[int]string{1: PullRequestClosed},
		},
		{
			name:       "emits merged for a posted PR",
			stored:     []data.GitHubPullRequest{stored(1, PullRequestOpen, &msg)},
			fetched:    []github.PullRequest{pr(1, "merged", false)},
			wantEvents: []event{mergedEvent},
			wantRows:   map[int]string{},
		},
		{
			name:     "does not emit merged twice",
			stored:   []data.GitHubPullRequest{stored(1, PullRequestMerged, &msg)},
			fetched:  []github.PullRequest{pr(1, "merged", false)},
			wantRows: map[int]string{1: PullRequestMerged},
		},
		{
			name:     "does not emit merged for a PR recorded open at baseline",
			stored:   []data.GitHubPullRequest{stored(1, PullRequestOpen, nil)},
			fetched:  []github.PullRequest{pr(1, "merged", false)},
			wantRows: map[int]string{1: PullRequestMerged},
		},
		{
			name:       "emits closed for a posted PR closed without merge",
			stored:     []data.GitHubPullRequest{stored(1, PullRequestOpen, &msg)},
			fetched:    []github.PullRequest{pr(1, "closed", false)},
			wantEvents: []event{{PullRequestClosedEvent, PullRequestClosed, 1}},
			wantRows:   map[int]string{},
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
			events, rows := DiffPullRequests(repo, tt.baseline, tt.stored, tt.fetched, tt.ignore)

			var got []event
			for _, e := range events {
				got = append(got, event{e.Kind, e.Row.State, e.Row.PRNumber})
				assert.Equal(t, e.PullRequest.Number, e.Row.PRNumber)
			}
			assert.Equal(t, tt.wantEvents, got)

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

	events, rows := DiffPullRequests("o/r", false, stored, []github.PullRequest{{Number: 1, State: "closed", MergedAt: &merged, UpdatedAt: merged}}, nil)

	want := data.GitHubPullRequest{Repo: "o/r", PRNumber: 1, State: PullRequestMerged, ChannelID: ids[0], MessageID: ids[1], ThreadID: ids[2], UpdatedAt: merged}
	assert.Empty(t, rows)
	assert.Equal(t, []PullRequestEvent{{Kind: PullRequestMergedEvent, PullRequest: github.PullRequest{Number: 1, State: "closed", MergedAt: &merged, UpdatedAt: merged}, Row: want}}, events)
}

func TestDiffPullRequestsReviewers(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	t1 := t0.Add(time.Hour)
	msg := "msg"
	pr := func(state string, merged bool) github.PullRequest {
		p := github.PullRequest{Number: 1, State: state, UpdatedAt: t1, RequestedReviewers: []string{"Bob", "carol"}, RequestedTeams: []string{"mentors"}}
		if merged {
			p.MergedAt = &t1
		}
		return p
	}
	posted := func(pinged ...string) []data.GitHubPullRequest {
		return []data.GitHubPullRequest{{Repo: "o/r", PRNumber: 1, State: PullRequestOpen, MessageID: &msg, UpdatedAt: t0, PingedReviewers: pinged}}
	}
	type event struct {
		Kind      PullRequestEventKind
		Reviewers []string
		Pinged    []string
	}

	tests := []struct {
		name       string
		baseline   bool
		stored     []data.GitHubPullRequest
		fetched    github.PullRequest
		wantEvents []event
		wantPinged []string // PingedReviewers of the event-less row, if any
	}{
		{
			name:       "a new PR is announced with its reviewers and teams",
			fetched:    pr("open", false),
			wantEvents: []event{{PullRequestAnnounce, []string{"Bob", "carol", "o/mentors"}, []string{"Bob", "carol", "o/mentors"}}},
		},
		{
			name:       "only reviewers not yet pinged are requested on a posted PR",
			stored:     posted("bob", "o/mentors"),
			fetched:    pr("open", false),
			wantEvents: []event{{PullRequestReviewRequested, []string{"carol"}, []string{"bob", "o/mentors", "carol"}}},
		},
		{
			name:       "already pinged reviewers are not pinged again",
			stored:     posted("Bob", "carol", "o/mentors"),
			fetched:    pr("open", false),
			wantPinged: []string{"Bob", "carol", "o/mentors"},
		},
		{
			name:     "baseline pings nobody",
			baseline: true,
			fetched:  pr("open", false),
		},
		{
			name:       "a merged PR pings nobody",
			stored:     posted(),
			fetched:    pr("closed", true),
			wantEvents: []event{{PullRequestMergedEvent, nil, nil}},
		},
		{
			name:       "a PR opened and merged between polls is announced without reviewers",
			fetched:    pr("closed", true),
			wantEvents: []event{{PullRequestAnnounce, nil, nil}, {PullRequestMergedEvent, nil, nil}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			events, rows := DiffPullRequests("o/r", tt.baseline, tt.stored, []github.PullRequest{tt.fetched}, nil)

			var got []event
			for _, e := range events {
				got = append(got, event{e.Kind, e.Reviewers, e.Row.PingedReviewers})
			}
			assert.Equal(t, tt.wantEvents, got)
			if len(rows) > 0 {
				assert.Equal(t, tt.wantPinged, rows[0].PingedReviewers)
			}
		})
	}
}
