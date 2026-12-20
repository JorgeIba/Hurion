package codeforces

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"net/url"

	"github.com/JorgeIba/Hurion/app/customerr/judgeerr"
	"github.com/JorgeIba/Hurion/app/services/service_model"
)

// Problems from contests below this ID (before mid-2018) get few new submissions, so a
// compilation error on one inside the verification window is unlikely to be someone else's.
// Unrated problems are skipped: they include April Fools and output-only rounds.
const oldContestIDLimit = 1000

type problemsetProblem struct {
	ContestID int    `json:"contestId"`
	Index     string `json:"index"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	Rating    int    `json:"rating"`
}

func (c *Client) RandomVerificationProblem(ctx context.Context) (service_model.VerificationProblem, error) {
	problems, err := c.loadOldProblems(ctx)
	if err != nil {
		return service_model.VerificationProblem{}, err
	}
	var b [8]byte
	_, _ = rand.Read(b[:]) // never fails since Go 1.24
	p := problems[binary.BigEndian.Uint64(b[:])%uint64(len(problems))]
	return service_model.VerificationProblem{
		Problem: service_model.ProblemRef{Judge: service_model.JudgeCodeforces, Key: canonicalProblemKey(p.ContestID, p.Index)},
		Name:    p.Name,
		URL:     fmt.Sprintf("https://codeforces.com/problemset/problem/%d/%s", p.ContestID, p.Index),
	}, nil
}

// loadOldProblems fetches the problemset once per client; old contests do not change.
func (c *Client) loadOldProblems(ctx context.Context) ([]problemsetProblem, error) {
	c.oldProblemsMu.Lock()
	defer c.oldProblemsMu.Unlock()
	if c.oldProblems != nil {
		return c.oldProblems, nil
	}
	var result struct {
		Problems []problemsetProblem `json:"problems"`
	}
	if err := c.get(ctx, "problemset.problems", url.Values{}, &result); err != nil {
		return nil, err
	}
	var old []problemsetProblem
	for _, p := range result.Problems {
		if p.ContestID > 0 && p.ContestID < oldContestIDLimit && p.Type == "PROGRAMMING" && p.Rating > 0 && problemIndexPattern.MatchString(p.Index) {
			old = append(old, p)
		}
	}
	if len(old) == 0 {
		return nil, judgeerr.NewUnavailableError("Codeforces returned no old problems to verify with", nil)
	}
	c.oldProblems = old
	return old, nil
}
