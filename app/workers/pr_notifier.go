package workers

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/JorgeIba/Hurion/app/bootstrap"
	"github.com/JorgeIba/Hurion/app/data"
	"github.com/JorgeIba/Hurion/app/dispatcher"
	"github.com/JorgeIba/Hurion/app/logger"
	discordpresentation "github.com/JorgeIba/Hurion/app/presentation/discord"
	"github.com/JorgeIba/Hurion/app/providers/github"
	"github.com/JorgeIba/Hurion/app/services"
)

// pullRequestSinceMargin re-fetches PRs updated shortly before the last poll, to cover
// clock skew between the bot and GitHub and GitHub's eventual consistency. It assumes
// the server clock is roughly synced with GitHub's (NTP); more skew can miss PRs.
// Re-fetched PRs that did not change produce no events.
const pullRequestSinceMargin = 5 * time.Minute

type pullRequestClient interface {
	ListPullRequests(ctx context.Context, repo string, since time.Time, etag string) ([]github.PullRequest, string, error)
	GetPullRequest(ctx context.Context, repo string, number int) (github.PullRequestDetails, error)
}

type pullRequestStore interface {
	GetGitHubPullRequestsByRepo(repo string) ([]data.GitHubPullRequest, error)
	GetGitHubRepoPolledAt(repo string) (time.Time, bool, error)
	UpsertGitHubPullRequests(rows []data.GitHubPullRequest) error
	MarkGitHubRepoPolled(repo string, polledAt time.Time, rows []data.GitHubPullRequest) error
}

type repoPollState struct {
	etag    string
	retryAt time.Time
}

// PullRequestNotifier polls GitHub and announces pull requests in Discord.
//
// The poll marker (github_repo_polls.polled_at) is the "since" watermark: it is
// moved to the poll's start time only after every event of that poll was
// delivered, and each poll fetches PRs updated since marker - margin. Reading it
// from the DB each tick keeps "since" correct across restarts. The ETag lives in
// memory only and moves together with the marker.
type PullRequestNotifier struct {
	cfg       bootstrap.GitHubNotificationsConfig
	client    pullRequestClient
	store     pullRequestStore
	publisher dispatcher.ChannelPublisher
	now       func() time.Time
	repos     map[string]*repoPollState
	ctx       context.Context
	cancel    context.CancelFunc
	wg        sync.WaitGroup
}

func NewPullRequestNotifier(cfg bootstrap.GitHubNotificationsConfig, client pullRequestClient, store pullRequestStore, publisher dispatcher.ChannelPublisher) *PullRequestNotifier {
	ctx, cancel := context.WithCancel(context.Background())
	return &PullRequestNotifier{
		cfg:       cfg,
		client:    client,
		store:     store,
		publisher: publisher,
		now:       time.Now,
		repos:     make(map[string]*repoPollState),
		ctx:       ctx,
		cancel:    cancel,
	}
}

func (w *PullRequestNotifier) Start() {
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		ticker := time.NewTicker(w.cfg.PollInterval)
		defer ticker.Stop()
		for {
			w.pollAll(w.ctx)
			select {
			case <-ticker.C:
			case <-w.ctx.Done():
				return
			}
		}
	}()
}

// Stop cancels in-flight GitHub requests and waits for the current poll to end.
func (w *PullRequestNotifier) Stop() {
	w.cancel()
	w.wg.Wait()
}

func (w *PullRequestNotifier) pollAll(ctx context.Context) {
	for _, repo := range w.cfg.Repos {
		if ctx.Err() != nil {
			return
		}
		st := w.repos[repo.Repo]
		if st == nil {
			st = &repoPollState{}
			w.repos[repo.Repo] = st
		}
		if w.now().Before(st.retryAt) {
			continue
		}
		if err := w.pollRepo(ctx, repo, st); err != nil {
			var rateLimited *github.RateLimitError
			if errors.As(err, &rateLimited) {
				st.retryAt = rateLimited.RetryAt
			}
			logger.Log.Warnf("PR notifier: poll of %s failed, retrying next tick: %v", repo.Repo, err)
		}
	}
}

// pollRepo returns an error only for transient failures; the marker and ETag then
// stay put so the next poll re-fetches and retries the undelivered events.
func (w *PullRequestNotifier) pollRepo(ctx context.Context, repo bootstrap.GitHubRepoConfig, st *repoPollState) error {
	polledAt, polled, err := w.store.GetGitHubRepoPolledAt(repo.Repo)
	if err != nil {
		return err
	}
	start := w.now()
	var since time.Time
	if polled {
		since = polledAt.Add(-pullRequestSinceMargin)
	}
	fetched, etag, err := w.client.ListPullRequests(ctx, repo.Repo, since, st.etag)
	if errors.Is(err, github.ErrNotModified) {
		return nil
	}
	if err != nil {
		return err
	}
	stored, err := w.store.GetGitHubPullRequestsByRepo(repo.Repo)
	if err != nil {
		return err
	}

	events, rows := services.DiffPullRequests(repo.Repo, !polled, stored, fetched, repo.IgnoreAuthors)
	if !polled {
		if err := w.store.MarkGitHubRepoPolled(repo.Repo, start, rows); err != nil {
			return err
		}
		st.etag = etag
		return nil
	}
	if len(rows) > 0 {
		if err := w.store.UpsertGitHubPullRequests(rows); err != nil {
			return err
		}
	}

	announced := make(map[int]data.GitHubPullRequest)
	for _, event := range events {
		row, err := w.deliver(ctx, repo, event, announced)
		if err != nil {
			// Stop here so later events (such as the Merged of a failed Announce) keep their order.
			return err
		}
		if err := w.store.UpsertGitHubPullRequests([]data.GitHubPullRequest{row}); err != nil {
			return err
		}
		if event.Kind == services.PullRequestAnnounce {
			announced[row.PRNumber] = row
		}
	}

	if err := w.store.MarkGitHubRepoPolled(repo.Repo, start, nil); err != nil {
		return err
	}
	st.etag = etag
	return nil
}

// deliver posts one event and returns the row to save. Once something visible is
// posted, later step failures are only logged, so a retry never posts it twice.
func (w *PullRequestNotifier) deliver(ctx context.Context, repo bootstrap.GitHubRepoConfig, event services.PullRequestEvent, announced map[int]data.GitHubPullRequest) (data.GitHubPullRequest, error) {
	row, pr := event.Row, event.PullRequest
	if event.Kind == services.PullRequestClosedEvent {
		if row.ThreadID != nil {
			return row, w.publishErr(repo, pr, "archive thread", w.publisher.ArchiveThread(*row.ThreadID))
		}
		return row, nil
	}

	details, err := w.client.GetPullRequest(ctx, repo.Repo, pr.Number)
	if err != nil {
		return row, err
	}

	switch event.Kind {
	case services.PullRequestAnnounce:
		messageID, err := w.publisher.SendMessage(repo.ChannelID, discordpresentation.BuildPullRequestAnnouncement(pr, details))
		if err != nil {
			return row, w.publishErr(repo, pr, "announce", err)
		}
		channelID := repo.ChannelID
		row.ChannelID, row.MessageID = &channelID, &messageID
		pingChannelID, replyToID := channelID, messageID
		threadID, err := w.publisher.StartThread(channelID, messageID, discordpresentation.PullRequestThreadName(pr))
		if err != nil {
			w.logStepFailure(repo, pr, "start thread", err)
		} else {
			row.ThreadID = &threadID
			pingChannelID, replyToID = threadID, ""
		}
		// A PR merged before it was announced needs no review.
		if pr.MergedAt == nil {
			w.sendReviewPing(repo, pr, pingChannelID, replyToID)
		}

	case services.PullRequestMergedEvent:
		if a, ok := announced[pr.Number]; ok {
			row.ChannelID, row.MessageID, row.ThreadID = a.ChannelID, a.MessageID, a.ThreadID
		}
		if row.ThreadID != nil {
			_, err := w.publisher.SendMessage(*row.ThreadID, discordpresentation.BuildPullRequestMergedMessage(details.MergedBy, pr.BaseRef))
			if err := w.publishErr(repo, pr, "post merge", err); err != nil {
				return row, err
			}
		}
		if row.ChannelID != nil && row.MessageID != nil {
			if err := w.publisher.EditMessage(*row.ChannelID, *row.MessageID, discordpresentation.BuildPullRequestEmbed(pr, details, true)); err != nil {
				w.logStepFailure(repo, pr, "mark root message merged", err)
			}
		}
		if row.ThreadID != nil {
			if err := w.publisher.ArchiveThread(*row.ThreadID); err != nil {
				w.logStepFailure(repo, pr, "archive thread", err)
			}
		}
	}
	return row, nil
}

// sendReviewPing retries a transient error once, then only logs: the root message is already posted, so the
// event must not be retried on a later poll.
func (w *PullRequestNotifier) sendReviewPing(repo bootstrap.GitHubRepoConfig, pr github.PullRequest, channelID, replyToID string) {
	msg := discordpresentation.BuildPullRequestReviewPing(repo.MentionRoleID, replyToID)
	_, err := w.publisher.SendMessage(channelID, msg)
	if err != nil && !dispatcher.IsPermanentPublishError(err) {
		_, err = w.publisher.SendMessage(channelID, msg)
	}
	if err != nil {
		w.logStepFailure(repo, pr, "review ping", err)
	}
}

// publishErr returns transient errors; permanent ones are logged and dropped so the row is saved.
func (w *PullRequestNotifier) publishErr(repo bootstrap.GitHubRepoConfig, pr github.PullRequest, step string, err error) error {
	switch {
	case err == nil:
		return nil
	case dispatcher.IsPermanentPublishError(err):
		w.logStepFailure(repo, pr, step, err)
		return nil
	default:
		return fmt.Errorf("%s for PR #%d: %w", step, pr.Number, err)
	}
}

func (w *PullRequestNotifier) logStepFailure(repo bootstrap.GitHubRepoConfig, pr github.PullRequest, step string, err error) {
	logger.Log.Errorf("PR notifier: %s for %s#%d failed, skipping: %v", step, repo.Repo, pr.Number, err)
}
