package workers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/JorgeIba/Hurion/app/bootstrap"
	"github.com/JorgeIba/Hurion/app/data"
	"github.com/JorgeIba/Hurion/app/logger"
	"github.com/JorgeIba/Hurion/app/providers/github"
	"github.com/bwmarrin/discordgo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	prNow    = time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	prMarker = prNow.Add(-time.Hour)
	prRepo   = bootstrap.GitHubRepoConfig{Repo: "o/r", ChannelID: "chan", MentionRoleID: "role"}
)

type fakePRClient struct {
	prs       []github.PullRequest
	etag      string
	listErr   error
	listCalls []string // "since|etag" per call
	getCalls  []int
	block     bool
}

func (c *fakePRClient) ListPullRequests(ctx context.Context, _ string, since time.Time, etag string) ([]github.PullRequest, string, error) {
	c.listCalls = append(c.listCalls, since.Format(time.RFC3339)+"|"+etag)
	if c.block {
		<-ctx.Done()
		return nil, "", ctx.Err()
	}
	return c.prs, c.etag, c.listErr
}

func (c *fakePRClient) GetPullRequest(_ context.Context, _ string, number int) (github.PullRequestDetails, error) {
	c.getCalls = append(c.getCalls, number)
	return github.PullRequestDetails{MergedBy: "bob", Additions: 5, Deletions: 2}, nil
}

type fakePRStore struct {
	rows     map[int]data.GitHubPullRequest
	polledAt *time.Time
}

func (s *fakePRStore) GetGitHubPullRequestsByRepo(string) ([]data.GitHubPullRequest, error) {
	var rows []data.GitHubPullRequest
	for _, row := range s.rows {
		rows = append(rows, row)
	}
	return rows, nil
}

func (s *fakePRStore) GetGitHubRepoPolledAt(string) (time.Time, bool, error) {
	if s.polledAt == nil {
		return time.Time{}, false, nil
	}
	return *s.polledAt, true, nil
}

func (s *fakePRStore) UpsertGitHubPullRequests(rows []data.GitHubPullRequest) error {
	for _, row := range rows {
		s.rows[row.PRNumber] = row
	}
	return nil
}

func (s *fakePRStore) MarkGitHubRepoPolled(_ string, polledAt time.Time, rows []data.GitHubPullRequest) error {
	s.polledAt = &polledAt
	return s.UpsertGitHubPullRequests(rows)
}

// fakePublisher records each call as "op target" and fails a listed call with its next error.
// A send also records the roles it may ping and the message it replies to.
type fakePublisher struct {
	calls []string
	errs  map[string][]error
	next  int
}

func (p *fakePublisher) do(call string) (string, error) {
	p.calls = append(p.calls, call)
	if errs := p.errs[call]; len(errs) > 0 {
		p.errs[call] = errs[1:]
		return "", errs[0]
	}
	p.next++
	return fmt.Sprintf("id%d", p.next), nil
}

func (p *fakePublisher) SendMessage(channelID string, msg *discordgo.MessageSend) (string, error) {
	call := "send " + channelID
	if roles := msg.AllowedMentions.Roles; len(roles) > 0 {
		call += " ping " + strings.Join(roles, ",")
	}
	if msg.Reference != nil && msg.Reference.FailIfNotExists != nil && !*msg.Reference.FailIfNotExists {
		call += " reply " + msg.Reference.MessageID
	}
	return p.do(call)
}

func (p *fakePublisher) StartThread(_, messageID, name string) (string, error) {
	return p.do("thread " + messageID + " " + name)
}

func (p *fakePublisher) EditMessage(_, messageID string, embed *discordgo.MessageEmbed) error {
	_, err := p.do("edit " + messageID + " " + embed.Title)
	return err
}

func (p *fakePublisher) ArchiveThread(threadID string) error {
	_, err := p.do("archive " + threadID)
	return err
}

func ghPR(number int, state string, merged bool) github.PullRequest {
	pr := github.PullRequest{Number: number, Title: fmt.Sprintf("T%d", number), State: state, BaseRef: "main", UpdatedAt: prNow.Add(-time.Minute)}
	if merged {
		pr.MergedAt = &pr.UpdatedAt
	}
	return pr
}

func ptr(s string) *string { return &s }

func postedRow(number int) data.GitHubPullRequest {
	return data.GitHubPullRequest{Repo: "o/r", PRNumber: number, State: "open", ChannelID: ptr("chan"), MessageID: ptr("m1"), ThreadID: ptr("t1"), UpdatedAt: prMarker}
}

func newTestNotifier(client *fakePRClient, store *fakePRStore, pub *fakePublisher) *PullRequestNotifier {
	logger.Init()
	w := NewPullRequestNotifier(bootstrap.GitHubNotificationsConfig{PollInterval: time.Minute, Repos: []bootstrap.GitHubRepoConfig{prRepo}}, client, store, pub)
	w.now = func() time.Time { return prNow }
	return w
}

func TestPullRequestNotifierPoll(t *testing.T) {
	t.Parallel()
	forbidden := &discordgo.RESTError{Response: &http.Response{StatusCode: http.StatusForbidden}}

	tests := []struct {
		name      string
		baseline  bool
		stored    []data.GitHubPullRequest
		prs       []github.PullRequest
		pubErrs   map[string][]error
		wantCalls []string
		wantGets  []int
		wantRows  map[int]data.GitHubPullRequest
	}{
		{
			name:     "baseline records PRs silently",
			baseline: true,
			prs:      []github.PullRequest{ghPR(1, "open", false), ghPR(2, "closed", true)},
			wantRows: map[int]data.GitHubPullRequest{
				1: {Repo: "o/r", PRNumber: 1, State: "open", UpdatedAt: prNow.Add(-time.Minute)},
				2: {Repo: "o/r", PRNumber: 2, State: "merged", UpdatedAt: prNow.Add(-time.Minute)},
			},
		},
		{
			name:      "announces a new PR, starts its thread and pings the role in it",
			prs:       []github.PullRequest{ghPR(7, "open", false)},
			wantCalls: []string{"send chan", "thread id1 PR #7 · T7", "send id2 ping role"},
			wantGets:  []int{7},
			wantRows: map[int]data.GitHubPullRequest{
				7: {Repo: "o/r", PRNumber: 7, State: "open", ChannelID: ptr("chan"), MessageID: ptr("id1"), ThreadID: ptr("id2"), UpdatedAt: prNow.Add(-time.Minute)},
			},
		},
		{
			name:      "a PR opened and merged between polls is announced without a ping, then merged with the announced IDs",
			prs:       []github.PullRequest{ghPR(7, "closed", true)},
			wantCalls: []string{"send chan", "thread id1 PR #7 · T7", "send id2", "edit id1 [Merged] #7 T7", "archive id2"},
			wantGets:  []int{7, 7},
			wantRows: map[int]data.GitHubPullRequest{
				7: {Repo: "o/r", PRNumber: 7, State: "merged", ChannelID: ptr("chan"), MessageID: ptr("id1"), ThreadID: ptr("id2"), UpdatedAt: prNow.Add(-time.Minute)},
			},
		},
		{
			name:      "merge posts in the thread, marks the root merged and archives",
			stored:    []data.GitHubPullRequest{postedRow(7)},
			prs:       []github.PullRequest{ghPR(7, "closed", true)},
			wantCalls: []string{"send t1", "edit m1 [Merged] #7 T7", "archive t1"},
			wantGets:  []int{7},
			wantRows: map[int]data.GitHubPullRequest{
				7: {Repo: "o/r", PRNumber: 7, State: "merged", ChannelID: ptr("chan"), MessageID: ptr("m1"), ThreadID: ptr("t1"), UpdatedAt: prNow.Add(-time.Minute)},
			},
		},
		{
			name:      "close archives the thread silently",
			stored:    []data.GitHubPullRequest{postedRow(7)},
			prs:       []github.PullRequest{ghPR(7, "closed", false)},
			wantCalls: []string{"archive t1"},
			wantRows: map[int]data.GitHubPullRequest{
				7: {Repo: "o/r", PRNumber: 7, State: "closed", ChannelID: ptr("chan"), MessageID: ptr("m1"), ThreadID: ptr("t1"), UpdatedAt: prNow.Add(-time.Minute)},
			},
		},
		{
			name:      "a permanent announce failure saves the row and moves on",
			prs:       []github.PullRequest{ghPR(7, "open", false), ghPR(8, "open", false)},
			pubErrs:   map[string][]error{"send chan": {forbidden}},
			wantCalls: []string{"send chan", "send chan", "thread id1 PR #8 · T8", "send id2 ping role"},
			wantGets:  []int{7, 8},
			wantRows: map[int]data.GitHubPullRequest{
				7: {Repo: "o/r", PRNumber: 7, State: "open", UpdatedAt: prNow.Add(-time.Minute)},
				8: {Repo: "o/r", PRNumber: 8, State: "open", ChannelID: ptr("chan"), MessageID: ptr("id1"), ThreadID: ptr("id2"), UpdatedAt: prNow.Add(-time.Minute)},
			},
		},
		{
			name:      "a failed thread start pings in a reply to the root message and saves the message ID",
			prs:       []github.PullRequest{ghPR(7, "open", false)},
			pubErrs:   map[string][]error{"thread id1 PR #7 · T7": {errors.New("timeout")}},
			wantCalls: []string{"send chan", "thread id1 PR #7 · T7", "send chan ping role reply id1"},
			wantGets:  []int{7},
			wantRows: map[int]data.GitHubPullRequest{
				7: {Repo: "o/r", PRNumber: 7, State: "open", ChannelID: ptr("chan"), MessageID: ptr("id1"), UpdatedAt: prNow.Add(-time.Minute)},
			},
		},
		{
			name: "a failed fallback reply is retried once, then logged and the row saved",
			prs:  []github.PullRequest{ghPR(7, "open", false)},
			pubErrs: map[string][]error{
				"thread id1 PR #7 · T7":         {errors.New("timeout")},
				"send chan ping role reply id1": {errors.New("timeout"), forbidden},
			},
			wantCalls: []string{"send chan", "thread id1 PR #7 · T7", "send chan ping role reply id1", "send chan ping role reply id1"},
			wantGets:  []int{7},
			wantRows: map[int]data.GitHubPullRequest{
				7: {Repo: "o/r", PRNumber: 7, State: "open", ChannelID: ptr("chan"), MessageID: ptr("id1"), UpdatedAt: prNow.Add(-time.Minute)},
			},
		},
		{
			name:      "a failed ping is retried once right away",
			prs:       []github.PullRequest{ghPR(7, "open", false)},
			pubErrs:   map[string][]error{"send id2 ping role": {errors.New("timeout")}},
			wantCalls: []string{"send chan", "thread id1 PR #7 · T7", "send id2 ping role", "send id2 ping role"},
			wantGets:  []int{7},
			wantRows: map[int]data.GitHubPullRequest{
				7: {Repo: "o/r", PRNumber: 7, State: "open", ChannelID: ptr("chan"), MessageID: ptr("id1"), ThreadID: ptr("id2"), UpdatedAt: prNow.Add(-time.Minute)},
			},
		},
		{
			name:      "a permanent ping error is not retried",
			prs:       []github.PullRequest{ghPR(7, "open", false)},
			pubErrs:   map[string][]error{"send id2 ping role": {forbidden}},
			wantCalls: []string{"send chan", "thread id1 PR #7 · T7", "send id2 ping role"},
			wantGets:  []int{7},
			wantRows: map[int]data.GitHubPullRequest{
				7: {Repo: "o/r", PRNumber: 7, State: "open", ChannelID: ptr("chan"), MessageID: ptr("id1"), ThreadID: ptr("id2"), UpdatedAt: prNow.Add(-time.Minute)},
			},
		},
		{
			name:      "an already-merged PR whose thread fails gets no ping and only its root edited",
			prs:       []github.PullRequest{ghPR(7, "closed", true)},
			pubErrs:   map[string][]error{"thread id1 PR #7 · T7": {errors.New("timeout")}},
			wantCalls: []string{"send chan", "thread id1 PR #7 · T7", "edit id1 [Merged] #7 T7"},
			wantGets:  []int{7, 7},
			wantRows: map[int]data.GitHubPullRequest{
				7: {Repo: "o/r", PRNumber: 7, State: "merged", ChannelID: ptr("chan"), MessageID: ptr("id1"), UpdatedAt: prNow.Add(-time.Minute)},
			},
		},
		{
			name:      "a ping that fails twice is logged and the row saved with its thread",
			prs:       []github.PullRequest{ghPR(7, "open", false)},
			pubErrs:   map[string][]error{"send id2 ping role": {errors.New("timeout"), errors.New("timeout")}},
			wantCalls: []string{"send chan", "thread id1 PR #7 · T7", "send id2 ping role", "send id2 ping role"},
			wantGets:  []int{7},
			wantRows: map[int]data.GitHubPullRequest{
				7: {Repo: "o/r", PRNumber: 7, State: "open", ChannelID: ptr("chan"), MessageID: ptr("id1"), ThreadID: ptr("id2"), UpdatedAt: prNow.Add(-time.Minute)},
			},
		},
		{
			name:      "a draft marked ready is announced with a ping",
			stored:    []data.GitHubPullRequest{{Repo: "o/r", PRNumber: 7, State: "draft", UpdatedAt: prMarker}},
			prs:       []github.PullRequest{ghPR(7, "open", false)},
			wantCalls: []string{"send chan", "thread id1 PR #7 · T7", "send id2 ping role"},
			wantGets:  []int{7},
			wantRows: map[int]data.GitHubPullRequest{
				7: {Repo: "o/r", PRNumber: 7, State: "open", ChannelID: ptr("chan"), MessageID: ptr("id1"), ThreadID: ptr("id2"), UpdatedAt: prNow.Add(-time.Minute)},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			client := &fakePRClient{prs: tt.prs, etag: "e2"}
			store := &fakePRStore{rows: map[int]data.GitHubPullRequest{}}
			if !tt.baseline {
				store.polledAt = &prMarker
			}
			for _, row := range tt.stored {
				store.rows[row.PRNumber] = row
			}
			pub := &fakePublisher{errs: tt.pubErrs}
			w := newTestNotifier(client, store, pub)

			w.pollAll(context.Background())

			assert.Equal(t, tt.wantCalls, pub.calls)
			assert.Equal(t, tt.wantGets, client.getCalls)
			assert.Equal(t, tt.wantRows, store.rows)
			require.NotNil(t, store.polledAt)
			assert.Equal(t, prNow, *store.polledAt)
			assert.Equal(t, "e2", w.repos["o/r"].etag)

			w.pollAll(context.Background())
			assert.Equal(t, tt.wantCalls, pub.calls, "the next poll posts nothing")
		})
	}
}

func TestPullRequestNotifierRetriesTransientFailureWithoutDoublePost(t *testing.T) {
	t.Parallel()
	client := &fakePRClient{prs: []github.PullRequest{ghPR(7, "closed", true), ghPR(8, "open", false)}, etag: "e2"}
	store := &fakePRStore{rows: map[int]data.GitHubPullRequest{7: postedRow(7)}, polledAt: &prMarker}
	// PR 7's merge is delivered, then PR 8's announce fails transiently.
	pub := &fakePublisher{errs: map[string][]error{"send chan": {errors.New("discord unavailable")}}}
	w := newTestNotifier(client, store, pub)

	w.pollAll(context.Background())
	assert.Equal(t, "merged", store.rows[7].State)
	assert.NotContains(t, store.rows, 8)
	assert.Equal(t, prMarker, *store.polledAt, "the marker does not move")
	assert.Empty(t, w.repos["o/r"].etag, "the ETag does not move")

	w.pollAll(context.Background())
	since := prMarker.Add(-pullRequestSinceMargin).Format(time.RFC3339)
	assert.Equal(t, []string{since + "|", since + "|"}, client.listCalls, "the retry re-fetches from the old marker")
	assert.Equal(t, []string{
		"send t1", "edit m1 [Merged] #7 T7", "archive t1", "send chan", // first poll
		"send chan", "thread id4 PR #8 · T8", "send id5 ping role", // retry: only PR 8
	}, pub.calls)
	assert.Equal(t, ptr("id4"), store.rows[8].MessageID)
	assert.Equal(t, prNow, *store.polledAt)
	assert.Equal(t, "e2", w.repos["o/r"].etag)
}

func TestPullRequestNotifierSkipsUntilRateLimitResets(t *testing.T) {
	t.Parallel()
	client := &fakePRClient{listErr: &github.RateLimitError{RetryAt: prNow.Add(time.Minute)}}
	store := &fakePRStore{rows: map[int]data.GitHubPullRequest{}, polledAt: &prMarker}
	w := newTestNotifier(client, store, &fakePublisher{})

	w.pollAll(context.Background())
	w.pollAll(context.Background())
	assert.Len(t, client.listCalls, 1)

	w.now = func() time.Time { return prNow.Add(2 * time.Minute) }
	client.listErr = github.ErrNotModified
	w.pollAll(context.Background())
	assert.Len(t, client.listCalls, 2)
	assert.Equal(t, prMarker, *store.polledAt, "a 304 changes nothing")
}

func TestPullRequestNotifierStopInterruptsInFlightPoll(t *testing.T) {
	t.Parallel()
	client := &fakePRClient{block: true}
	store := &fakePRStore{rows: map[int]data.GitHubPullRequest{}, polledAt: &prMarker}
	w := newTestNotifier(client, store, &fakePublisher{})

	w.Start()
	done := make(chan struct{})
	go func() { w.Stop(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Stop did not interrupt the blocked GitHub call")
	}
}
