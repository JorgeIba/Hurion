package codeforces

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/JorgeIba/Hurion/app/customerr/judgeerr"
	"github.com/JorgeIba/Hurion/app/providers/judges"
	"github.com/JorgeIba/Hurion/app/services/service_model"
)

var frozenClock = time.Unix(1_700_000_000, 0)

type canned struct {
	status int
	body   string
}

type recordedRequest struct {
	path, query, userAgent string
}

// fakeAPI serves canned responses in order (the last one repeats) and records requests.
type fakeAPI struct {
	mu        sync.Mutex
	responses []canned
	requests  []recordedRequest
	sleeps    []time.Duration
	client    *Client
}

// newFakeAPI returns a client wired to a test server. The limiter's clock never advances,
// so every Wait after the first records exactly one sleep: waits == sleeps + 1.
func newFakeAPI(t *testing.T, responses ...canned) *fakeAPI {
	t.Helper()
	api := &fakeAPI{responses: responses}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		api.mu.Lock()
		api.requests = append(api.requests, recordedRequest{r.URL.Path, r.URL.RawQuery, r.Header.Get("User-Agent")})
		resp := api.responses[min(len(api.requests), len(api.responses))-1]
		api.mu.Unlock()
		w.WriteHeader(resp.status)
		_, _ = w.Write([]byte(resp.body))
	}))
	t.Cleanup(server.Close)
	limiter := judges.NewLimiter(time.Second,
		func() time.Time { return frozenClock },
		func(_ context.Context, d time.Duration) error { api.sleeps = append(api.sleeps, d); return nil })
	api.client = New(Options{BaseURL: server.URL, Limiter: limiter})
	return api
}

func ok(result string) canned {
	return canned{http.StatusOK, `{"status":"OK","result":` + result + `}`}
}

func failed(status int, comment string) canned {
	return canned{status, `{"status":"FAILED","comment":"` + comment + `"}`}
}

func TestCanonicalHandle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		handle       string
		responses    []canned
		want         string
		wantErr      error
		wantRequests int
	}{
		{"canonical spelling", "tourist", []canned{ok(`[{"handle":"Tourist"}]`)}, "Tourist", nil, 1},
		{"not found", "xyz", []canned{failed(400, "handles: User with handle xyz not found")}, "", &judgeerr.HandleNotFoundError{}, 1},
		{"empty result", "xyz", []canned{ok(`[]`)}, "", &judgeerr.HandleNotFoundError{}, 1},
		{"semicolon", "a;b", nil, "", &judgeerr.InvalidHandleError{}, 0},
		{"too short", "ab", nil, "", &judgeerr.InvalidHandleError{}, 0},
		{"too long", strings.Repeat("a", 25), nil, "", &judgeerr.InvalidHandleError{}, 0},
		{"empty", "", nil, "", &judgeerr.InvalidHandleError{}, 0},
		{"other failure", "tourist", []canned{failed(400, "something else")}, "", &judgeerr.UnavailableError{}, 1},
		{"html 502", "tourist", []canned{{502, "<html>Bad gateway</html>"}}, "", &judgeerr.UnavailableError{}, 1},
		{"json 502", "tourist", []canned{{502, `{"status":"FAILED"}`}}, "", &judgeerr.UnavailableError{}, 1},
		{"bad result shape", "tourist", []canned{ok(`{"x":1}`)}, "", &judgeerr.UnavailableError{}, 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			api := newFakeAPI(t, tc.responses...)

			got, err := api.client.CanonicalHandle(context.Background(), tc.handle)

			assert.Equal(t, tc.want, got)
			if tc.wantErr == nil {
				assert.NoError(t, err)
			} else {
				assert.IsType(t, tc.wantErr, err)
			}
			assert.Len(t, api.requests, tc.wantRequests)
			if tc.wantRequests > 0 {
				assert.Equal(t, recordedRequest{"/user.info", "handles=" + tc.handle, userAgent}, api.requests[0])
			}
		})
	}
}

const submissionsBody = `[
 {"id":3,"creationTimeSeconds":1700000300,"verdict":"OK","problem":{"contestId":1520,"index":"b"}},
 {"id":2,"creationTimeSeconds":1700000200,"problem":{"contestId":102222,"index":"A"}},
 {"id":1,"creationTimeSeconds":1700000100,"verdict":"WRONG_ANSWER","problem":{"index":"A"}}
]`

func TestMostRecentSubmissions(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		limit     int
		wantQuery string
	}{
		{"full history", 0, "handle=tourist"},
		{"negative limit", -1, "handle=tourist"},
		{"limited", 20, "count=20&from=1&handle=tourist"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			api := newFakeAPI(t, ok(submissionsBody))

			got, err := api.client.MostRecentSubmissions(context.Background(), "tourist", tc.limit)

			assert.NoError(t, err)
			assert.Equal(t, []recordedRequest{{"/user.status", tc.wantQuery, userAgent}}, api.requests)
			// The submission without contestId is skipped; order is preserved.
			assert.Equal(t, []service_model.Submission{
				{ID: 3, Problem: ref("1520/B"), Verdict: service_model.VerdictAccepted, SubmittedAt: time.Unix(1700000300, 0).UTC()},
				{ID: 2, Problem: ref("102222/A"), Verdict: service_model.VerdictPending, SubmittedAt: time.Unix(1700000200, 0).UTC()},
			}, got)
		})
	}
}

func ref(key string) service_model.ProblemRef {
	return service_model.ProblemRef{Judge: service_model.JudgeCodeforces, Key: key}
}

func TestVerdictMapping(t *testing.T) {
	t.Parallel()

	tests := []struct {
		verdict string // empty means the field is absent
		want    service_model.Verdict
	}{
		{"OK", service_model.VerdictAccepted},
		{"COMPILATION_ERROR", service_model.VerdictCompilationError},
		{"WRONG_ANSWER", service_model.VerdictWrongAnswer},
		{"TIME_LIMIT_EXCEEDED", service_model.VerdictTimeLimit},
		{"IDLENESS_LIMIT_EXCEEDED", service_model.VerdictTimeLimit},
		{"MEMORY_LIMIT_EXCEEDED", service_model.VerdictMemoryLimit},
		{"RUNTIME_ERROR", service_model.VerdictRuntimeError},
		{"", service_model.VerdictPending},
		{"TESTING", service_model.VerdictPending},
		{"SUBMITTED", service_model.VerdictPending},
		{"PRESENTATION_ERROR", service_model.VerdictOther},
		{"CHALLENGED", service_model.VerdictOther},
		{"SKIPPED", service_model.VerdictOther},
	}
	var rows []string
	for i, tc := range tests {
		field := ""
		if tc.verdict != "" {
			field = fmt.Sprintf(`"verdict":%q,`, tc.verdict)
		}
		rows = append(rows, fmt.Sprintf(`{"id":%d,"creationTimeSeconds":1,%s"problem":{"contestId":1,"index":"A"}}`, i, field))
	}
	api := newFakeAPI(t, ok("["+strings.Join(rows, ",")+"]"))

	got, err := api.client.MostRecentSubmissions(context.Background(), "tourist", 0)

	assert.NoError(t, err)
	if assert.Len(t, got, len(tests)) {
		for i, tc := range tests {
			assert.Equal(t, tc.want, got[i].Verdict, "verdict %q", tc.verdict)
		}
	}
}

func TestKeysAgree(t *testing.T) {
	t.Parallel()

	var rows []string
	var want []service_model.ProblemRef
	for _, tc := range urlCases {
		if tc.wantKey == "" {
			continue
		}
		parsed, ok := ParseProblemURL(tc.input)
		assert.True(t, ok, tc.name)
		want = append(want, parsed)
		contest, index, _ := strings.Cut(tc.wantKey, "/")
		rows = append(rows, fmt.Sprintf(`{"id":1,"creationTimeSeconds":1,"verdict":"OK","problem":{"contestId":%s,"index":%q}}`, contest, strings.ToLower(index)))
	}
	api := newFakeAPI(t, ok("["+strings.Join(rows, ",")+"]"))

	subs, err := api.client.MostRecentSubmissions(context.Background(), "tourist", 0)

	assert.NoError(t, err)
	if assert.Len(t, subs, len(want)) {
		for i, sub := range subs {
			assert.Equal(t, want[i], sub.Problem)
		}
	}
}

func TestCallLimitRetry(t *testing.T) {
	t.Parallel()

	limited := failed(503, "Call limit exceeded")

	t.Run("recovers on the second try", func(t *testing.T) {
		t.Parallel()
		api := newFakeAPI(t, limited, ok(`[{"handle":"tourist"}]`))

		got, err := api.client.CanonicalHandle(context.Background(), "tourist")

		assert.NoError(t, err)
		assert.Equal(t, "tourist", got)
		assert.Len(t, api.requests, 2)
		assert.Equal(t, []time.Duration{time.Second}, api.sleeps) // 2 waits: only the second sleeps
	})
	t.Run("gives up after one retry", func(t *testing.T) {
		t.Parallel()
		api := newFakeAPI(t, limited)

		_, err := api.client.CanonicalHandle(context.Background(), "tourist")

		assert.IsType(t, &judgeerr.RateLimitedError{}, err)
		assert.Len(t, api.requests, 2)
	})
}

func TestBodyCap(t *testing.T) {
	t.Parallel()

	const valid = `{"status":"OK","result":[{"handle":"tourist"}]}`
	tests := []struct {
		name    string
		body    string
		wantErr bool
	}{
		{"exactly at the cap", valid, false},
		{"one byte over, valid JSON", valid + " ", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			api := newFakeAPI(t, canned{http.StatusOK, tc.body})
			api.client.maxBytes = int64(len(valid))

			got, err := api.client.CanonicalHandle(context.Background(), "tourist")

			if tc.wantErr {
				assert.IsType(t, &judgeerr.UnavailableError{}, err)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, "tourist", got)
			}
		})
	}
}

func TestTimeouts(t *testing.T) {
	t.Parallel()

	blocked := func(t *testing.T) *httptest.Server {
		server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
		t.Cleanup(server.Close)
		return server
	}
	t.Run("context deadline", func(t *testing.T) {
		t.Parallel()
		client := New(Options{BaseURL: blocked(t).URL, Limiter: judges.NewLimiter(0, time.Now, judges.SleepContext)})
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		defer cancel()

		_, err := client.CanonicalHandle(ctx, "tourist")

		assert.IsType(t, &judgeerr.UnavailableError{}, err)
		assert.ErrorIs(t, err, context.DeadlineExceeded)
	})
	t.Run("expired before the limiter", func(t *testing.T) {
		t.Parallel()
		api := newFakeAPI(t)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		_, err := api.client.MostRecentSubmissions(ctx, "tourist", 0)

		assert.IsType(t, &judgeerr.UnavailableError{}, err)
		assert.ErrorIs(t, err, context.Canceled)
		assert.Empty(t, api.requests)
	})
}

func TestNewDefaults(t *testing.T) {
	t.Parallel()

	a, b := New(Options{}), New(Options{})

	assert.Same(t, a.limiter, b.limiter)
	assert.Same(t, sharedLimiter, a.limiter)
	assert.Equal(t, "https://codeforces.com/api", a.baseURL)
	assert.Equal(t, 15*time.Second, a.http.Timeout)
	assert.Equal(t, service_model.JudgeCodeforces, a.Code())
	assert.Equal(t, "Codeforces", a.DisplayName())
	parsed, parsedOK := a.ParseProblemURL("https://codeforces.com/contest/1/problem/A")
	assert.True(t, parsedOK)
	assert.Equal(t, ref("1/A"), parsed)
}

func TestRandomVerificationProblem(t *testing.T) {
	t.Parallel()

	problemset := ok(`{"problems":[
	 {"contestId":4,"index":"A","name":"Watermelon","type":"PROGRAMMING","rating":800},
	 {"contestId":999,"index":"b1","name":"Old Two","type":"PROGRAMMING","rating":3000},
	 {"contestId":1000,"index":"A","name":"Too New","type":"PROGRAMMING","rating":800},
	 {"contestId":2000,"index":"A","name":"Newer","type":"PROGRAMMING","rating":800},
	 {"contestId":921,"index":"01","name":"Unrated","type":"PROGRAMMING"},
	 {"contestId":5,"index":"C","name":"Question","type":"QUESTION","rating":800}
	],"problemStatistics":[]}`)
	want := map[service_model.ProblemRef]string{ref("4/A"): "Watermelon", ref("999/B1"): "Old Two"}

	t.Run("picks old programming problems and caches the problemset", func(t *testing.T) {
		t.Parallel()
		api := newFakeAPI(t, problemset)

		seen := map[service_model.ProblemRef]bool{}
		for range 100 {
			vp, err := api.client.RandomVerificationProblem(context.Background())
			assert.NoError(t, err)
			assert.Equal(t, want[vp.Problem], vp.Name, "%+v", vp)
			parsed, parsedOK := ParseProblemURL(vp.URL)
			assert.True(t, parsedOK, vp.URL)
			assert.Equal(t, vp.Problem, parsed)
			seen[vp.Problem] = true
		}

		assert.Len(t, seen, len(want))
		assert.Equal(t, []recordedRequest{{"/problemset.problems", "", userAgent}}, api.requests)
	})
	t.Run("does not cache a failure", func(t *testing.T) {
		t.Parallel()
		api := newFakeAPI(t, failed(503, "boom"), problemset)

		_, err := api.client.RandomVerificationProblem(context.Background())
		assert.IsType(t, &judgeerr.UnavailableError{}, err)

		vp, err := api.client.RandomVerificationProblem(context.Background())
		assert.NoError(t, err)
		assert.Contains(t, want, vp.Problem)
		assert.Len(t, api.requests, 2)
	})
	t.Run("no old problems", func(t *testing.T) {
		t.Parallel()
		api := newFakeAPI(t, ok(`{"problems":[{"contestId":2000,"index":"A","name":"Newer","type":"PROGRAMMING","rating":800}]}`))

		_, err := api.client.RandomVerificationProblem(context.Background())

		assert.IsType(t, &judgeerr.UnavailableError{}, err)
	})
}
