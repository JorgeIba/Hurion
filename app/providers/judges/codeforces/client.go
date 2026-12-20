package codeforces

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/JorgeIba/Hurion/app/customerr/judgeerr"
	"github.com/JorgeIba/Hurion/app/providers/judges"
	"github.com/JorgeIba/Hurion/app/services"
	"github.com/JorgeIba/Hurion/app/services/service_model"
)

const (
	defaultBaseURL             = "https://codeforces.com/api"
	defaultHTTPTimeout         = 15 * time.Second
	userAgent                  = "Hurion (+https://github.com/JorgeIba/Hurion)"
	maxBodyBytes               = 64 << 20
	minRequestInterval         = 2100 * time.Millisecond
	maxAttemptsWhenRateLimited = 2
)

var (
	_ services.Judge = (*Client)(nil)

	handlePattern      = regexp.MustCompile(`^[A-Za-z0-9_.-]{3,24}$`)
	processWideLimiter = judges.NewLimiter(minRequestInterval, time.Now, judges.SleepContext)

	verdicts = map[string]service_model.Verdict{
		"OK":                      service_model.VerdictAccepted,
		"COMPILATION_ERROR":       service_model.VerdictCompilationError,
		"WRONG_ANSWER":            service_model.VerdictWrongAnswer,
		"TIME_LIMIT_EXCEEDED":     service_model.VerdictTimeLimit,
		"IDLENESS_LIMIT_EXCEEDED": service_model.VerdictTimeLimit,
		"MEMORY_LIMIT_EXCEEDED":   service_model.VerdictMemoryLimit,
		"RUNTIME_ERROR":           service_model.VerdictRuntimeError,
		"":                        service_model.VerdictPending,
		"TESTING":                 service_model.VerdictPending,
		"SUBMITTED":               service_model.VerdictPending,
	}
)

type Options struct {
	BaseURL    string
	HTTPClient *http.Client
	Limiter    *judges.Limiter
}

type Client struct {
	baseURL  string
	http     *http.Client
	limiter  *judges.Limiter
	maxBytes int64

	oldProblemsMu sync.Mutex
	oldProblems   []problemsetProblem
}

func New(opts Options) *Client {
	c := &Client{baseURL: opts.BaseURL, http: opts.HTTPClient, limiter: opts.Limiter, maxBytes: maxBodyBytes}
	if c.baseURL == "" {
		c.baseURL = defaultBaseURL
	}
	if c.http == nil {
		c.http = &http.Client{Timeout: defaultHTTPTimeout}
	}
	if c.limiter == nil {
		c.limiter = processWideLimiter
	}
	return c
}

func (c *Client) Code() service_model.JudgeCode { return service_model.JudgeCodeforces }

func (c *Client) DisplayName() string { return "Codeforces" }

func (c *Client) ParseProblemURL(rawURL string) (service_model.ProblemRef, bool) {
	return ParseProblemURL(rawURL)
}

func (c *Client) CanonicalHandle(ctx context.Context, handle string) (string, error) {
	if err := validateHandle(handle); err != nil {
		return "", err
	}
	var users []struct {
		Handle string `json:"handle"`
	}
	if err := c.get(ctx, "user.info", url.Values{"handles": {handle}}, &users); err != nil {
		return "", err
	}
	if len(users) == 0 || users[0].Handle == "" {
		return "", judgeerr.NewHandleNotFoundError("Codeforces handle not found", nil)
	}
	return users[0].Handle, nil
}

func (c *Client) MostRecentSubmissions(ctx context.Context, handle string, count int) ([]service_model.Submission, error) {
	return c.submissions(ctx, url.Values{"handle": {handle}, "from": {"1"}, "count": {strconv.Itoa(count)}})
}

func (c *Client) AllSubmissions(ctx context.Context, handle string) ([]service_model.Submission, error) {
	return c.submissions(ctx, url.Values{"handle": {handle}})
}

func (c *Client) submissions(ctx context.Context, params url.Values) ([]service_model.Submission, error) {
	if err := validateHandle(params.Get("handle")); err != nil {
		return nil, err
	}
	var rows []struct {
		ID                  int64  `json:"id"`
		CreationTimeSeconds int64  `json:"creationTimeSeconds"`
		Verdict             string `json:"verdict"`
		Problem             struct {
			ContestID int    `json:"contestId"`
			Index     string `json:"index"`
		} `json:"problem"`
	}
	if err := c.get(ctx, "user.status", params, &rows); err != nil {
		return nil, err
	}
	out := make([]service_model.Submission, 0, len(rows))
	for _, r := range rows {
		if r.Problem.ContestID <= 0 {
			continue
		}
		verdict, ok := verdicts[r.Verdict]
		if !ok {
			verdict = service_model.VerdictOther
		}
		out = append(out, service_model.Submission{
			ID:          r.ID,
			Problem:     service_model.ProblemRef{Judge: service_model.JudgeCodeforces, Key: canonicalProblemKey(r.Problem.ContestID, r.Problem.Index)},
			Verdict:     verdict,
			SubmittedAt: time.Unix(r.CreationTimeSeconds, 0).UTC(),
		})
	}
	return out, nil
}

func validateHandle(handle string) error {
	if !handlePattern.MatchString(handle) {
		return judgeerr.NewInvalidHandleError("Codeforces handles are 3-24 letters, digits, '_', '.' or '-'", nil)
	}
	return nil
}

func (c *Client) get(ctx context.Context, method string, params url.Values, result any) error {
	for attempt := 1; ; attempt++ {
		if err := c.limiter.Wait(ctx); err != nil {
			return judgeerr.NewUnavailableError("Codeforces request was cancelled", err)
		}
		status, comment, raw, err := c.fetchEnvelope(ctx, method, params)
		switch {
		case err != nil:
			return err
		case status == "OK":
			if err := json.Unmarshal(raw, result); err != nil {
				return judgeerr.NewUnavailableError("Codeforces returned an unexpected result", err)
			}
			return nil
		case strings.Contains(comment, "Call limit exceeded"):
			if attempt == maxAttemptsWhenRateLimited {
				return judgeerr.NewRateLimitedError("Codeforces is rate limiting requests", nil)
			}
		case strings.Contains(comment, "not found"):
			return judgeerr.NewHandleNotFoundError("Codeforces handle not found", nil)
		default:
			return judgeerr.NewUnavailableError("Codeforces rejected the request: "+comment, nil)
		}
	}
}

// Codeforces answers some failures, such as an unknown handle, with HTTP 400 and a
// FAILED envelope, so the HTTP status is ignored and the envelope is always decoded.
func (c *Client) fetchEnvelope(ctx context.Context, method string, params url.Values) (status, comment string, result json.RawMessage, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/"+method+"?"+params.Encode(), nil)
	if err != nil {
		return "", "", nil, judgeerr.NewUnavailableError("could not build the Codeforces request", err)
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return "", "", nil, judgeerr.NewUnavailableError("Codeforces request failed", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, c.maxBytes+1))
	if err != nil {
		return "", "", nil, judgeerr.NewUnavailableError("could not read the Codeforces response", err)
	}
	if int64(len(body)) > c.maxBytes {
		return "", "", nil, judgeerr.NewUnavailableError("Codeforces response is too large", nil)
	}
	var env struct {
		Status  string          `json:"status"`
		Comment string          `json:"comment"`
		Result  json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return "", "", nil, judgeerr.NewUnavailableError(fmt.Sprintf("Codeforces returned a non-JSON response (HTTP %d)", resp.StatusCode), err)
	}
	return env.Status, env.Comment, env.Result, nil
}
