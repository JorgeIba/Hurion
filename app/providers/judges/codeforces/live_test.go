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

func TestLiveLookupHandle(t *testing.T) {
	got, err := liveClient.LookupHandle(liveContext(t), "TOURIST")
	require.NoError(t, err)
	assert.Equal(t, "tourist", got)

	_, err = liveClient.LookupHandle(liveContext(t), "hurion_no_such_user_zz")
	assert.IsType(t, &judgeerr.HandleNotFoundError{}, err)
}

func TestLiveSubmissions(t *testing.T) {
	subs, err := liveClient.Submissions(liveContext(t), "tourist", 5)
	require.NoError(t, err)
	assert.NotEmpty(t, subs)
	assert.LessOrEqual(t, len(subs), 5)
	for _, s := range subs {
		assert.NotEmpty(t, s.Problem.Key)
		assert.True(t, s.SubmittedAt.After(time.Date(2010, 1, 1, 0, 0, 0, 0, time.UTC)), "%v", s.SubmittedAt)
	}
	t.Logf("tourist's latest submissions: %+v", subs)
}

func TestLiveVerificationProblemsExist(t *testing.T) {
	var result struct {
		Problems []struct {
			ContestID int    `json:"contestId"`
			Index     string `json:"index"`
			Name      string `json:"name"`
			Rating    int    `json:"rating"`
		} `json:"problems"`
	}
	require.NoError(t, liveClient.get(liveContext(t), "problemset.problems", url.Values{}, &result))
	type problem struct {
		name   string
		rating int
	}
	byKey := map[string]problem{}
	for _, p := range result.Problems {
		byKey[problemKey(p.ContestID, p.Index)] = problem{p.Name, p.Rating}
	}
	for _, v := range verificationProblems {
		got, found := byKey[problemKey(v.contestID, v.index)]
		if assert.True(t, found, "%d%s is missing", v.contestID, v.index) {
			assert.Equal(t, v.name, got.name, "%d%s", v.contestID, v.index)
			assert.GreaterOrEqual(t, got.rating, 3000, "%d%s", v.contestID, v.index)
		}
	}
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
	subs, err := liveClient.Submissions(liveContext(t), handle, 100)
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
