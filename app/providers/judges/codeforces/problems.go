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

const oldContestIDLimit = 1000

type problemsetProblem struct {
	ContestID int    `json:"contestId"`
	Index     string `json:"index"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	Rating    int    `json:"rating"`
}

func (c *Client) RandomVerificationProblem(ctx context.Context) (service_model.VerificationProblem, error) {
	problems, err := c.cachedOldProblems(ctx)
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

func (c *Client) cachedOldProblems(ctx context.Context) ([]problemsetProblem, error) {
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
		isOld := p.ContestID > 0 && p.ContestID < oldContestIDLimit
		isRatedProgramming := p.Type == "PROGRAMMING" && p.Rating > 0
		if isOld && isRatedProgramming && problemIndexPattern.MatchString(p.Index) {
			old = append(old, p)
		}
	}
	if len(old) == 0 {
		return nil, judgeerr.NewUnavailableError("Codeforces returned no old problems to verify with", nil)
	}
	c.oldProblems = old
	return old, nil
}
