//go:build live

package codeforces

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/JorgeIba/Hurion/app/customerr/judgeerr"
)

// One client for all live tests, so they share the process-wide rate limiter.
// Run sequentially: go test -tags live -run TestLive -v ./app/providers/judges/codeforces/
var liveClient = New(Options{})

func liveContext(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func TestLiveCanonicalHandle(t *testing.T) {
	got, err := liveClient.CanonicalHandle(liveContext(t), "TOURIST")
	require.NoError(t, err)
	assert.Equal(t, "tourist", got)

	_, err = liveClient.CanonicalHandle(liveContext(t), "hurion_no_such_user_zz")
	assert.IsType(t, &judgeerr.HandleNotFoundError{}, err)
}

func TestLiveMostRecentSubmissions(t *testing.T) {
	subs, err := liveClient.MostRecentSubmissions(liveContext(t), "tourist", 5)
	require.NoError(t, err)
	assert.NotEmpty(t, subs)
	assert.LessOrEqual(t, len(subs), 5)
	for _, s := range subs {
		assert.NotEmpty(t, s.Problem.Key)
		assert.True(t, s.SubmittedAt.After(time.Date(2010, 1, 1, 0, 0, 0, 0, time.UTC)), "%v", s.SubmittedAt)
	}
	t.Logf("tourist's latest submissions: %+v", subs)
}

func TestLiveRandomVerificationProblem(t *testing.T) {
	vp, err := liveClient.RandomVerificationProblem(liveContext(t))
	require.NoError(t, err)
	parsed, ok := ParseProblemURL(vp.URL)
	assert.True(t, ok, vp.URL)
	assert.Equal(t, vp.Problem, parsed)
	assert.NotEmpty(t, vp.Name)
	contest, _, _ := strings.Cut(vp.Problem.Key, "/")
	id, _ := strconv.Atoi(contest)
	assert.Less(t, id, oldContestIDLimit)
	t.Logf("verification problem: %+v (%d old problems)", vp, len(liveClient.oldProblems))
}

// Records a fact for ADR 0005: whether gym submissions appear in user.status. Never fails on it.
func TestLiveGymCoverage(t *testing.T) {
	var rows []struct {
		Author struct {
			Ghost   bool `json:"ghost"`
			Members []struct {
				Handle string `json:"handle"`
			} `json:"members"`
		} `json:"author"`
	}
	params := url.Values{"contestId": {"100001"}, "from": {"1"}, "count": {"20"}}
	require.NoError(t, liveClient.get(liveContext(t), "contest.status", params, &rows))
	handle := ""
	for _, r := range rows {
		if !r.Author.Ghost && len(r.Author.Members) > 0 {
			handle = r.Author.Members[0].Handle
			break
		}
	}
	if handle == "" {
		t.Skip("no non-ghost author in contest 100001")
	}
	subs, err := liveClient.MostRecentSubmissions(liveContext(t), handle, 100)
	require.NoError(t, err)
	gym := 0
	for _, s := range subs {
		contest, _, _ := strings.Cut(s.Problem.Key, "/")
		if id, _ := strconv.Atoi(contest); id >= 100000 {
			gym++
		}
	}
	t.Logf("handle %q: %d of %d submissions are gym (contest id >= 100000)", handle, gym, len(subs))
}
