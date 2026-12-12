package services

import (
	"slices"

	"github.com/JorgeIba/Hurion/app/data"
	"github.com/JorgeIba/Hurion/app/providers/github"
)

// Stored pull request states.
const (
	PullRequestOpen   = "open"
	PullRequestDraft  = "draft"
	PullRequestMerged = "merged"
	PullRequestClosed = "closed"
)

type PullRequestEventKind int

const (
	PullRequestAnnounce PullRequestEventKind = iota + 1
	PullRequestMergedEvent
	PullRequestClosedEvent
)

// PullRequestEvent is a notification to deliver. Row is the stored state after
// this poll; for Merged and Closed it carries the channel, message and thread IDs.
type PullRequestEvent struct {
	Kind        PullRequestEventKind
	PullRequest github.PullRequest
	Row         data.GitHubPullRequest
}

func pullRequestState(pr github.PullRequest) string {
	switch {
	case pr.MergedAt != nil:
		return PullRequestMerged
	case pr.State == "closed":
		return PullRequestClosed
	case pr.Draft:
		return PullRequestDraft
	default:
		return PullRequestOpen
	}
}

// DiffPullRequests compares one repo's stored rows with freshly fetched PRs and
// returns the events to deliver plus the rows that changed.
//
// Persist the rows before delivering events: an announced PR is stored as open
// with no message ID, which never qualifies for Announce again, so a crash or
// failed post can drop an announcement but can never post it twice.
func DiffPullRequests(repo string, stored []data.GitHubPullRequest, fetched []github.PullRequest, ignoreAuthors []string) ([]PullRequestEvent, []data.GitHubPullRequest) {
	baseline := len(stored) == 0
	byNumber := make(map[int]data.GitHubPullRequest, len(stored))
	for _, row := range stored {
		byNumber[row.PRNumber] = row
	}

	var (
		events []PullRequestEvent
		rows   []data.GitHubPullRequest
	)
	for _, pr := range fetched {
		old, exists := byNumber[pr.Number]
		row := old
		row.Repo, row.PRNumber, row.State, row.UpdatedAt = repo, pr.Number, pullRequestState(pr), pr.UpdatedAt
		if exists && row.State == old.State && row.UpdatedAt.Equal(old.UpdatedAt) {
			continue
		}
		rows = append(rows, row)
		if baseline {
			continue
		}

		posted := old.MessageID != nil
		switch {
		case row.State == PullRequestOpen && !posted && (!exists || old.State == PullRequestDraft) &&
			!slices.Contains(ignoreAuthors, pr.AuthorLogin):
			events = append(events, PullRequestEvent{Kind: PullRequestAnnounce, PullRequest: pr, Row: row})
		case row.State == PullRequestMerged && posted && old.State != PullRequestMerged:
			events = append(events, PullRequestEvent{Kind: PullRequestMergedEvent, PullRequest: pr, Row: row})
		case row.State == PullRequestClosed && posted && old.State != PullRequestClosed:
			events = append(events, PullRequestEvent{Kind: PullRequestClosedEvent, PullRequest: pr, Row: row})
		}
	}
	return events, rows
}
