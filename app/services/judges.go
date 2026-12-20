package services

import (
	"context"
	"errors"
	"fmt"

	"github.com/JorgeIba/Hurion/app/services/service_model"
)

//go:generate go tool mockgen -destination=mock_services/mock_judge.go -package=mock_services . Judge
type Judge interface {
	Code() service_model.JudgeCode
	DisplayName() string
	ParseProblemURL(rawURL string) (service_model.ProblemRef, bool)
	RandomVerificationProblem(ctx context.Context) (service_model.VerificationProblem, error)
	CanonicalHandle(ctx context.Context, handle string) (string, error)
	// limit <= 0 means the full history.
	MostRecentSubmissions(ctx context.Context, handle string, limit int) ([]service_model.Submission, error)
}

// A nil or empty JudgeRegistry is valid and matches nothing.
type JudgeRegistry struct {
	judges []Judge
}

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

// Codes are in registration order.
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

// MatchProblem uses the first judge whose parser accepts rawURL.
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
