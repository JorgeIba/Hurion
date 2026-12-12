// Package github is a minimal read-only client for the GitHub REST API.
package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"time"
)

const DefaultBaseURL = "https://api.github.com"

// ErrNotModified means the first page matched the given ETag, so nothing changed.
var ErrNotModified = errors.New("github: not modified")

// RateLimitError means GitHub refused the request until RetryAt.
type RateLimitError struct {
	RetryAt time.Time
}

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("github: rate limited until %s", e.RetryAt.Format(time.RFC3339))
}

// PullRequest holds the list-endpoint fields the notifier needs.
type PullRequest struct {
	Number          int
	Title           string
	HTMLURL         string
	AuthorLogin     string
	AuthorAvatarURL string
	Draft           bool
	State           string // open | closed
	MergedAt        *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
	HeadRef         string
	BaseRef         string
	Labels          []string
	// RequestedReviewers are user logins; RequestedTeams are team slugs of the repo's org.
	RequestedReviewers []string
	RequestedTeams     []string
}

type apiPullRequest struct {
	Number   int        `json:"number"`
	Title    string     `json:"title"`
	HTMLURL  string     `json:"html_url"`
	Draft    bool       `json:"draft"`
	State    string     `json:"state"`
	MergedAt *time.Time `json:"merged_at"`
	Created  time.Time  `json:"created_at"`
	Updated  time.Time  `json:"updated_at"`
	User     struct {
		Login     string `json:"login"`
		AvatarURL string `json:"avatar_url"`
	} `json:"user"`
	Head struct {
		Ref string `json:"ref"`
	} `json:"head"`
	Base struct {
		Ref string `json:"ref"`
	} `json:"base"`
	Labels []struct {
		Name string `json:"name"`
	} `json:"labels"`
	RequestedReviewers []struct {
		Login string `json:"login"`
	} `json:"requested_reviewers"`
	RequestedTeams []struct {
		Slug string `json:"slug"`
	} `json:"requested_teams"`
}

type Client struct {
	BaseURL string
	Token   string
	HTTP    *http.Client
}

func NewClient(token string) *Client {
	return &Client{BaseURL: DefaultBaseURL, Token: token, HTTP: &http.Client{Timeout: 30 * time.Second}}
}

var nextLinkPattern = regexp.MustCompile(`<([^>]+)>;\s*rel="next"`)

// ListPullRequests returns the PRs of repo ("owner/name") updated at or after since,
// most recently updated first, and the first page's ETag for the next call.
// It returns ErrNotModified when etag still matches.
func (c *Client) ListPullRequests(ctx context.Context, repo string, since time.Time, etag string) ([]PullRequest, string, error) {
	url := fmt.Sprintf("%s/repos/%s/pulls?state=all&sort=updated&direction=desc&per_page=50", c.BaseURL, repo)
	var (
		result  []PullRequest
		newETag string
	)
	for first := true; url != ""; first = false {
		// Only the first page can tell us nothing changed; later pages shift as PRs update.
		pageETag := ""
		if first {
			pageETag = etag
		}
		page, next, respETag, err := c.fetchPage(ctx, url, pageETag)
		if err != nil {
			return nil, "", err
		}
		if first {
			newETag = respETag
		}
		url = next
		for _, pr := range page {
			if pr.UpdatedAt.Before(since) {
				return result, newETag, nil
			}
			result = append(result, pr)
		}
	}
	return result, newETag, nil
}

// PullRequestDetails holds the single-PR fields the list endpoint does not return.
type PullRequestDetails struct {
	MergedBy  string // login; empty until merged
	Additions int
	Deletions int
}

// GetPullRequest fetches one PR's merge author and line counts.
func (c *Client) GetPullRequest(ctx context.Context, repo string, number int) (PullRequestDetails, error) {
	resp, err := c.get(ctx, fmt.Sprintf("%s/repos/%s/pulls/%d", c.BaseURL, repo, number), "")
	if err != nil {
		return PullRequestDetails{}, err
	}
	defer resp.Body.Close()

	var raw struct {
		MergedBy *struct {
			Login string `json:"login"`
		} `json:"merged_by"`
		Additions int `json:"additions"`
		Deletions int `json:"deletions"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return PullRequestDetails{}, fmt.Errorf("github: decode pull request: %w", err)
	}
	details := PullRequestDetails{Additions: raw.Additions, Deletions: raw.Deletions}
	if raw.MergedBy != nil {
		details.MergedBy = raw.MergedBy.Login
	}
	return details, nil
}

// get sends a GET and turns every non-200 response into an error.
func (c *Client) get(ctx context.Context, url, etag string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusOK {
		return resp, nil
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotModified:
		return nil, ErrNotModified
	case resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests:
		if retryAt, limited := rateLimitRetryAt(resp, time.Now()); limited {
			return nil, &RateLimitError{RetryAt: retryAt}
		}
	}
	return nil, fmt.Errorf("github: %s %s: %s", req.Method, req.URL.Path, resp.Status)
}

func (c *Client) fetchPage(ctx context.Context, url, etag string) (page []PullRequest, next, respETag string, err error) {
	resp, err := c.get(ctx, url, etag)
	if err != nil {
		return nil, "", "", err
	}
	defer resp.Body.Close()

	var raw []apiPullRequest
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, "", "", fmt.Errorf("github: decode pull requests: %w", err)
	}
	page = make([]PullRequest, len(raw))
	for i, pr := range raw {
		labels := make([]string, len(pr.Labels))
		for j, label := range pr.Labels {
			labels[j] = label.Name
		}
		var reviewers, teams []string
		for _, r := range pr.RequestedReviewers {
			reviewers = append(reviewers, r.Login)
		}
		for _, team := range pr.RequestedTeams {
			teams = append(teams, team.Slug)
		}
		page[i] = PullRequest{
			Number:          pr.Number,
			Title:           pr.Title,
			HTMLURL:         pr.HTMLURL,
			AuthorLogin:     pr.User.Login,
			AuthorAvatarURL: pr.User.AvatarURL,
			Draft:           pr.Draft,
			State:           pr.State,
			MergedAt:        pr.MergedAt,
			CreatedAt:       pr.Created,
			UpdatedAt:       pr.Updated,
			HeadRef:         pr.Head.Ref,
			BaseRef:         pr.Base.Ref,
			Labels:          labels,

			RequestedReviewers: reviewers,
			RequestedTeams:     teams,
		}
	}
	if m := nextLinkPattern.FindStringSubmatch(resp.Header.Get("Link")); m != nil {
		next = m[1]
	}
	return page, next, resp.Header.Get("ETag"), nil
}

// rateLimitRetryAt reads GitHub's primary (x-ratelimit-*) and secondary (retry-after) limit headers.
func rateLimitRetryAt(resp *http.Response, now time.Time) (time.Time, bool) {
	if seconds, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil {
		return now.Add(time.Duration(seconds) * time.Second), true
	}
	if resp.Header.Get("X-RateLimit-Remaining") == "0" {
		if reset, err := strconv.ParseInt(resp.Header.Get("X-RateLimit-Reset"), 10, 64); err == nil {
			return time.Unix(reset, 0), true
		}
		return now.Add(time.Minute), true
	}
	// GitHub documents a 429 without headers as a secondary limit: wait at least a minute.
	if resp.StatusCode == http.StatusTooManyRequests {
		return now.Add(time.Minute), true
	}
	return time.Time{}, false
}
