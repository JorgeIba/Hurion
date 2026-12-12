package services

import (
	"cmp"
	"slices"
	"strings"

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
	PullRequestReviewRequested
)

// PullRequestEvent is a notification to deliver. Row is what to save once the
// event is delivered; for Merged, Closed and ReviewRequested it carries the
// stored channel, message and thread IDs. Reviewers are the logins (or
// "org/team") to show in an Announce or ReviewRequested; Row.PingedReviewers
// already includes them, so saving the row records the ping.
type PullRequestEvent struct {
	Kind        PullRequestEventKind
	PullRequest github.PullRequest
	Row         data.GitHubPullRequest
	Reviewers   []string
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

// DiffPullRequests compares one repo's stored rows with freshly fetched PRs.
// baseline is true when the repo was never polled (no poll marker); a baseline
// records every PR silently.
//
// It returns the events to deliver and the changed rows that have no event.
// An event's row is only in event.Row, never in rows. Callers should:
//   - save rows right away (on baseline, together with the poll marker);
//   - for each event in order, post it, then save event.Row with the channel,
//     message and thread IDs. If the message was sent but the thread failed,
//     still save message_id so the PR is never announced twice;
//   - errors that will not go away (deleted message or thread, missing
//     permission) are logged, the row is saved, and polling moves on;
//   - only transient errors keep the ETag and since unchanged, so the next
//     poll refetches and retries the undelivered events.
//
// Reviewers are shown once per PR: in its announcement, or later as a
// ReviewRequested event while it is posted and open. A removed and re-requested
// reviewer is not shown again.
//
// Events come out oldest PR first (by number), so a backlog posts in order.
//
// A PR opened and merged between polls yields Announce then Merged. The
// Announce row stays "open", so if posting the merge fails the next poll emits
// Merged again; the caller copies the IDs from the Announce onto the Merged row.
func DiffPullRequests(repo string, baseline bool, stored []data.GitHubPullRequest, fetched []github.PullRequest, ignoreAuthors []string) ([]PullRequestEvent, []data.GitHubPullRequest) {
	byNumber := make(map[int]data.GitHubPullRequest, len(stored))
	for _, row := range stored {
		byNumber[row.PRNumber] = row
	}

	var (
		events []PullRequestEvent
		rows   []data.GitHubPullRequest
	)
	// GitHub lists newest-updated first; deliver in PR order instead.
	fetched = slices.SortedFunc(slices.Values(fetched), func(a, b github.PullRequest) int { return cmp.Compare(a.Number, b.Number) })
	for _, pr := range fetched {
		old, exists := byNumber[pr.Number]
		row := old
		row.Repo, row.PRNumber, row.State, row.UpdatedAt = repo, pr.Number, pullRequestState(pr), pr.UpdatedAt
		if exists && row.State == old.State && row.UpdatedAt.Equal(old.UpdatedAt) {
			continue
		}

		reviewers := newReviewers(repo, pr, old.PingedReviewers)
		pinged := row
		pinged.PingedReviewers = append(slices.Clone(old.PingedReviewers), reviewers...)

		posted := old.MessageID != nil
		// A PR is announced once, when first seen non-draft: new, or a never-posted draft.
		announce := !baseline && !posted && (!exists || old.State == PullRequestDraft) &&
			!slices.ContainsFunc(ignoreAuthors, func(a string) bool { return strings.EqualFold(a, pr.AuthorLogin) })
		switch {
		case announce && row.State == PullRequestOpen:
			events = append(events, PullRequestEvent{Kind: PullRequestAnnounce, PullRequest: pr, Row: pinged, Reviewers: reviewers})
		case announce && row.State == PullRequestMerged:
			announced := row
			announced.State = PullRequestOpen
			events = append(events,
				PullRequestEvent{Kind: PullRequestAnnounce, PullRequest: pr, Row: announced},
				PullRequestEvent{Kind: PullRequestMergedEvent, PullRequest: pr, Row: row})
		case !baseline && posted && row.State == PullRequestMerged && old.State != PullRequestMerged:
			events = append(events, PullRequestEvent{Kind: PullRequestMergedEvent, PullRequest: pr, Row: row})
		case !baseline && posted && row.State == PullRequestClosed && old.State != PullRequestClosed:
			events = append(events, PullRequestEvent{Kind: PullRequestClosedEvent, PullRequest: pr, Row: row})
		case !baseline && posted && row.State == PullRequestOpen && len(reviewers) > 0:
			events = append(events, PullRequestEvent{Kind: PullRequestReviewRequested, PullRequest: pr, Row: pinged, Reviewers: reviewers})
		default:
			rows = append(rows, row)
		}
	}
	return events, rows
}

// newReviewers lists the PR's requested users, then teams as "org/team" (a
// repo's teams belong to its owner), minus those already pinged.
func newReviewers(repo string, pr github.PullRequest, pinged []string) []string {
	owner, _, _ := strings.Cut(repo, "/")
	requested := slices.Clone(pr.RequestedReviewers)
	for _, team := range pr.RequestedTeams {
		requested = append(requested, owner+"/"+team)
	}
	return slices.DeleteFunc(requested, func(r string) bool {
		return slices.ContainsFunc(pinged, func(p string) bool { return strings.EqualFold(p, r) })
	})
}
