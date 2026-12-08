package codeforces

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/JorgeIba/Hurion/app/customerr/judgeerr"
	"github.com/JorgeIba/Hurion/app/providers/judges"
	"github.com/JorgeIba/Hurion/app/services"
	"github.com/JorgeIba/Hurion/app/services/service_model"
)

const (
	defaultBaseURL = "https://codeforces.com/api"
	userAgent      = "Hurion (+https://github.com/JorgeIba/Hurion)"
	maxBodyBytes   = 64 << 20
)

var (
	_ services.Judge = (*Client)(nil)

	handlePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{3,24}$`)
	// The rate limit is per process, so clients without an injected limiter share this one.
	sharedLimiter = judges.NewLimiter(2100*time.Millisecond, time.Now, judges.SleepContext)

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

// Options configures a Client; zero values pick the defaults.
type Options struct {
	BaseURL    string          // default "https://codeforces.com/api"
	HTTPClient *http.Client    // default: 15 second timeout
	Limiter    *judges.Limiter // default: the process-wide shared limiter
}

// Client is the anonymous Codeforces API client.
type Client struct {
	baseURL  string
	http     *http.Client
	limiter  *judges.Limiter
	maxBytes int64
}

// New returns a Client for the Codeforces API.
func New(opts Options) *Client {
	c := &Client{baseURL: opts.BaseURL, http: opts.HTTPClient, limiter: opts.Limiter, maxBytes: maxBodyBytes}
	if c.baseURL == "" {
		c.baseURL = defaultBaseURL
	}
	if c.http == nil {
		c.http = &http.Client{Timeout: 15 * time.Second}
	}
	if c.limiter == nil {
		c.limiter = sharedLimiter
	}
	return c
}

func (c *Client) Code() service_model.JudgeCode { return service_model.JudgeCodeforces }

func (c *Client) DisplayName() string { return "Codeforces" }

func (c *Client) ParseProblemURL(rawURL string) (service_model.ProblemRef, bool) {
	return ParseProblemURL(rawURL)
}

// VerificationProblem picks a random problem from the fixed list, using crypto/rand.
func (c *Client) VerificationProblem() service_model.VerificationProblem {
	var b [8]byte
	_, _ = rand.Read(b[:]) // never fails since Go 1.24
	p := verificationProblems[binary.BigEndian.Uint64(b[:])%uint64(len(verificationProblems))]
	return service_model.VerificationProblem{
		Problem: service_model.ProblemRef{Judge: service_model.JudgeCodeforces, Key: problemKey(p.contestID, p.index)},
		Name:    p.name,
		URL:     fmt.Sprintf("https://codeforces.com/problemset/problem/%d/%s", p.contestID, p.index),
	}
}

// LookupHandle returns the canonical spelling of handle.
func (c *Client) LookupHandle(ctx context.Context, handle string) (string, error) {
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

// Submissions returns the newest-first submissions of handle; limit <= 0 means all.
func (c *Client) Submissions(ctx context.Context, handle string, limit int) ([]service_model.Submission, error) {
	if err := validateHandle(handle); err != nil {
		return nil, err
	}
	params := url.Values{"handle": {handle}}
	if limit > 0 {
		params.Set("from", "1")
		params.Set("count", strconv.Itoa(limit))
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
			Problem:     service_model.ProblemRef{Judge: service_model.JudgeCodeforces, Key: problemKey(r.Problem.ContestID, r.Problem.Index)},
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

// get calls one API method and decodes its result, retrying once on "Call limit exceeded".
func (c *Client) get(ctx context.Context, method string, params url.Values, result any) error {
	for attempt := 0; ; attempt++ {
		if err := c.limiter.Wait(ctx); err != nil {
			return judgeerr.NewUnavailableError("Codeforces request was cancelled", err)
		}
		status, comment, raw, err := c.fetch(ctx, method, params)
		switch {
		case err != nil:
			return err
		case status == "OK":
			if err := json.Unmarshal(raw, result); err != nil {
				return judgeerr.NewUnavailableError("Codeforces returned an unexpected result", err)
			}
			return nil
		case strings.Contains(comment, "Call limit exceeded"):
			if attempt == 1 {
				return judgeerr.NewRateLimitedError("Codeforces is rate limiting requests", nil)
			}
		case strings.Contains(comment, "not found"):
			return judgeerr.NewHandleNotFoundError("Codeforces handle not found", nil)
		default:
			return judgeerr.NewUnavailableError("Codeforces rejected the request: "+comment, nil)
		}
	}
}

// fetch sends one request and decodes the envelope, whatever the HTTP status.
func (c *Client) fetch(ctx context.Context, method string, params url.Values) (status, comment string, result json.RawMessage, err error) {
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
