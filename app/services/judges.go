package services

import (
	"context"
	"errors"
	"fmt"

	"github.com/JorgeIba/Hurion/app/services/service_model"
)

// Judge is the port to one online judge.
//
//go:generate go tool mockgen -destination=mock_services/mock_judge.go -package=mock_services . Judge
type Judge interface {
	Code() service_model.JudgeCode
	// DisplayName is the human-readable name, e.g. "Codeforces".
	DisplayName() string
	ParseProblemURL(rawURL string) (service_model.ProblemRef, bool)
	// VerificationProblem is random on each call.
	VerificationProblem() service_model.VerificationProblem
	// LookupHandle returns the canonical handle.
	LookupHandle(ctx context.Context, handle string) (string, error)
	// Submissions returns newest-first submissions; limit <= 0 means the full history.
	Submissions(ctx context.Context, handle string, limit int) ([]service_model.Submission, error)
}

// JudgeRegistry holds judges in registration order. A nil or empty registry is valid
// and matches nothing.
type JudgeRegistry struct {
	judges []Judge
}

// NewJudgeRegistry returns an error on a nil judge or a duplicate code.
func NewJudgeRegistry(judges ...Judge) (*JudgeRegistry, error) {
	r := &JudgeRegistry{}
	for _, j := range judges {
		if j == nil {
			return nil, errors.New("judge registry: nil judge")
		}
		if _, dup := r.Get(j.Code()); dup {
			return nil, fmt.Errorf("judge registry: duplicate judge code %q", j.Code())
		}
		r.judges = append(r.judges, j)
	}
	return r, nil
}

// Get returns the judge registered under code.
func (r *JudgeRegistry) Get(code service_model.JudgeCode) (Judge, bool) {
	if r == nil {
		return nil, false
	}
	for _, j := range r.judges {
		if j.Code() == code {
			return j, true
		}
	}
	return nil, false
}

// Codes returns a copy of the registered codes in registration order.
func (r *JudgeRegistry) Codes() []service_model.JudgeCode {
	if r == nil {
		return nil
	}
	codes := make([]service_model.JudgeCode, 0, len(r.judges))
	for _, j := range r.judges {
		codes = append(codes, j.Code())
	}
	return codes
}

// MatchProblem returns the ref from the first judge whose parser accepts rawURL.
func (r *JudgeRegistry) MatchProblem(rawURL string) (service_model.ProblemRef, bool) {
	if r == nil {
		return service_model.ProblemRef{}, false
	}
	for _, j := range r.judges {
		if ref, ok := j.ParseProblemURL(rawURL); ok {
			return ref, true
		}
	}
	return service_model.ProblemRef{}, false
}
