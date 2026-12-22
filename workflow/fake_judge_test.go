package workflow

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/JorgeIba/Hurion/app/customerr/judgeerr"
	"github.com/JorgeIba/Hurion/app/services/service_model"
)

var judgeTestNow = time.Date(2026, time.March, 1, 12, 0, 0, 0, time.UTC)

type fakeJudge struct {
	mu                  sync.Mutex
	canonicalByLowered  map[string]string
	submissionsByHandle map[string][]service_model.Submission
	verificationProblem service_model.VerificationProblem
}

func newFakeJudge() *fakeJudge {
	return &fakeJudge{
		canonicalByLowered:  map[string]string{},
		submissionsByHandle: map[string][]service_model.Submission{},
		verificationProblem: service_model.VerificationProblem{
			Problem: service_model.ProblemRef{Judge: service_model.JudgeCodeforces, Key: "1A"},
			Name:    "Theatre Square",
			URL:     "https://codeforces.com/problemset/problem/1/A",
		},
	}
}

func (f *fakeJudge) addHandle(canonical string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.canonicalByLowered[strings.ToLower(canonical)] = canonical
}

func (f *fakeJudge) addSubmission(handle string, submission service_model.Submission) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := strings.ToLower(handle)
	f.submissionsByHandle[key] = append(f.submissionsByHandle[key], submission)
}

func (f *fakeJudge) addVerificationCompilationError(handle string) {
	f.addSubmission(handle, service_model.Submission{
		Problem:     f.verificationProblem.Problem,
		Verdict:     service_model.VerdictCompilationError,
		SubmittedAt: judgeTestNow.Add(time.Minute),
	})
}

func (f *fakeJudge) Code() service_model.JudgeCode { return service_model.JudgeCodeforces }

func (f *fakeJudge) DisplayName() string { return "Codeforces" }

func (f *fakeJudge) ParseProblemURL(string) (service_model.ProblemRef, bool) {
	return service_model.ProblemRef{}, false
}

func (f *fakeJudge) RandomVerificationProblem(context.Context) (service_model.VerificationProblem, error) {
	return f.verificationProblem, nil
}

func (f *fakeJudge) CanonicalHandle(_ context.Context, handle string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	canonical, ok := f.canonicalByLowered[strings.ToLower(handle)]
	if !ok {
		return "", judgeerr.NewHandleNotFoundError("no such handle", nil)
	}
	return canonical, nil
}

func (f *fakeJudge) MostRecentSubmissions(_ context.Context, handle string, count int) ([]service_model.Submission, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	stored := f.submissionsByHandle[strings.ToLower(handle)]
	newestFirst := make([]service_model.Submission, 0, min(count, len(stored)))
	for i := len(stored) - 1; i >= 0 && len(newestFirst) < count; i-- {
		newestFirst = append(newestFirst, stored[i])
	}
	return newestFirst, nil
}

func (f *fakeJudge) AllSubmissions(context.Context, string) ([]service_model.Submission, error) {
	return nil, nil
}
