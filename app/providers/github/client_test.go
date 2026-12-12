package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func prJSON(number int, updated string) string {
	return fmt.Sprintf(`{"number":%d,"title":"PR %d","html_url":"https://github.com/o/r/pull/%d","draft":false,"state":"open",
		"merged_at":null,"created_at":"2026-12-01T00:00:00Z","updated_at":%q,
		"user":{"login":"alice","avatar_url":"https://avatars/alice"},"head":{"ref":"feat"},"base":{"ref":"main"},
		"labels":[{"name":"bug"}],"requested_reviewers":[{"login":"bob"}],"requested_teams":[{"slug":"mentors"}]}`, number, number, number, updated)
}

func TestListPullRequests(t *testing.T) {
	t.Parallel()
	since := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	reset := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name       string
		token      string
		etag       string
		handler    func(t *testing.T, serverURL string) http.HandlerFunc
		wantErr    error
		assertFunc func(t *testing.T, prs []PullRequest, etag string, err error)
	}{
		{
			name:  "pages until a PR is older than since and maps fields",
			token: "secret",
			handler: func(t *testing.T, serverURL string) http.HandlerFunc {
				return func(w http.ResponseWriter, r *http.Request) {
					assert.Equal(t, "Bearer secret", r.Header.Get("Authorization"))
					assert.Equal(t, "/repos/o/r/pulls", r.URL.Path)
					switch r.URL.Query().Get("page") {
					case "":
						assert.Equal(t, "all", r.URL.Query().Get("state"))
						assert.Equal(t, "updated", r.URL.Query().Get("sort"))
						assert.Equal(t, "desc", r.URL.Query().Get("direction"))
						assert.Equal(t, "50", r.URL.Query().Get("per_page"))
						w.Header().Set("ETag", `"v1"`)
						w.Header().Set("Link", fmt.Sprintf(`<%s/repos/o/r/pulls?page=2>; rel="next", <%s/repos/o/r/pulls?page=9>; rel="last"`, serverURL, serverURL))
						fmt.Fprintf(w, "[%s]", prJSON(3, "2026-12-11T00:00:00Z"))
					case "2":
						assert.Empty(t, r.Header.Get("If-None-Match"))
						w.Header().Set("Link", fmt.Sprintf(`<%s/repos/o/r/pulls?page=3>; rel="next"`, serverURL))
						fmt.Fprintf(w, "[%s,%s]", prJSON(2, "2026-12-10T00:00:00Z"), prJSON(1, "2026-12-09T00:00:00Z"))
					default:
						t.Errorf("fetched page %s after reaching since", r.URL.Query().Get("page"))
					}
				}
			},
			assertFunc: func(t *testing.T, prs []PullRequest, etag string, err error) {
				require.NoError(t, err)
				assert.Equal(t, `"v1"`, etag)
				require.Len(t, prs, 2)
				assert.Equal(t, PullRequest{
					Number:          3,
					Title:           "PR 3",
					HTMLURL:         "https://github.com/o/r/pull/3",
					AuthorLogin:     "alice",
					AuthorAvatarURL: "https://avatars/alice",
					State:           "open",
					CreatedAt:       time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
					UpdatedAt:       time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC),
					HeadRef:         "feat",
					BaseRef:         "main",
					Labels:          []string{"bug"},

					RequestedReviewers: []string{"bob"},
					RequestedTeams:     []string{"mentors"},
				}, prs[0])
				assert.Equal(t, 2, prs[1].Number)
			},
		},
		{
			name: "sends no auth header without a token and parses merged_at",
			handler: func(t *testing.T, _ string) http.HandlerFunc {
				return func(w http.ResponseWriter, r *http.Request) {
					assert.Empty(t, r.Header.Get("Authorization"))
					fmt.Fprint(w, `[{"number":7,"state":"closed","merged_at":"2026-12-11T01:02:03Z","updated_at":"2026-12-11T01:02:03Z"}]`)
				}
			},
			assertFunc: func(t *testing.T, prs []PullRequest, _ string, err error) {
				require.NoError(t, err)
				require.Len(t, prs, 1)
				require.NotNil(t, prs[0].MergedAt)
				assert.Equal(t, time.Date(2026, 12, 11, 1, 2, 3, 0, time.UTC), *prs[0].MergedAt)
			},
		},
		{
			name: "returns ErrNotModified when the ETag matches",
			etag: `"v1"`,
			handler: func(t *testing.T, _ string) http.HandlerFunc {
				return func(w http.ResponseWriter, r *http.Request) {
					assert.Equal(t, `"v1"`, r.Header.Get("If-None-Match"))
					w.WriteHeader(http.StatusNotModified)
				}
			},
			wantErr: ErrNotModified,
		},
		{
			name: "returns a rate limit error from the reset header",
			handler: func(t *testing.T, _ string) http.HandlerFunc {
				return func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("X-RateLimit-Remaining", "0")
					w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(reset.Unix(), 10))
					w.WriteHeader(http.StatusForbidden)
				}
			},
			assertFunc: func(t *testing.T, _ []PullRequest, _ string, err error) {
				var rl *RateLimitError
				require.ErrorAs(t, err, &rl)
				assert.True(t, reset.Equal(rl.RetryAt))
			},
		},
		{
			name: "returns a rate limit error from retry-after",
			handler: func(t *testing.T, _ string) http.HandlerFunc {
				return func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Retry-After", "120")
					w.WriteHeader(http.StatusTooManyRequests)
				}
			},
			assertFunc: func(t *testing.T, _ []PullRequest, _ string, err error) {
				var rl *RateLimitError
				require.ErrorAs(t, err, &rl)
				assert.WithinDuration(t, time.Now().Add(120*time.Second), rl.RetryAt, 5*time.Second)
			},
		},
		{
			name: "treats a 403 without rate limit headers as a plain error",
			handler: func(t *testing.T, _ string) http.HandlerFunc {
				return func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(http.StatusForbidden)
				}
			},
			assertFunc: func(t *testing.T, _ []PullRequest, _ string, err error) {
				var rl *RateLimitError
				require.Error(t, err)
				assert.False(t, errors.As(err, &rl))
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server := httptest.NewUnstartedServer(nil)
			server.Config.Handler = tt.handler(t, "http://"+server.Listener.Addr().String())
			server.Start()
			defer server.Close()

			client := NewClient(tt.token)
			client.BaseURL = server.URL
			prs, etag, err := client.ListPullRequests(context.Background(), "o/r", since, tt.etag)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			tt.assertFunc(t, prs, etag, err)
		})
	}
}

func TestGetPullRequest(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		status  int
		body    string
		want    PullRequestDetails
		wantErr bool
	}{
		{
			name:   "maps merged_by and line counts",
			status: http.StatusOK,
			body:   `{"number":7,"additions":12,"deletions":3,"merged_by":{"login":"bob"}}`,
			want:   PullRequestDetails{MergedBy: "bob", Additions: 12, Deletions: 3},
		},
		{
			name:   "leaves MergedBy empty for an unmerged PR",
			status: http.StatusOK,
			body:   `{"number":7,"additions":1,"deletions":0,"merged_by":null}`,
			want:   PullRequestDetails{Additions: 1},
		},
		{
			name:    "returns an error on a non-200 response",
			status:  http.StatusNotFound,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "/repos/o/r/pulls/7", r.URL.Path)
				assert.Equal(t, "Bearer secret", r.Header.Get("Authorization"))
				w.WriteHeader(tt.status)
				fmt.Fprint(w, tt.body)
			}))
			defer server.Close()

			client := NewClient("secret")
			client.BaseURL = server.URL
			got, err := client.GetPullRequest(context.Background(), "o/r", 7)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
