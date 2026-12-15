package service_model

import (
	"fmt"
	"strings"
	"time"

	"github.com/JorgeIba/Hurion/app/customerr/serviceerr"
)

// JudgeCode is the canonical identifier of an online judge.
type JudgeCode string

const JudgeCodeforces JudgeCode = "codeforces"

// KnownJudgeCodes lists judges in the order commands offer them.
var KnownJudgeCodes = []JudgeCode{JudgeCodeforces}

// ParseJudgeCode trims and lowercases input; unknown codes return a ValidationError.
func ParseJudgeCode(raw string) (JudgeCode, error) {
	code := JudgeCode(strings.ToLower(strings.TrimSpace(raw)))
	for _, known := range KnownJudgeCodes {
		if code == known {
			return code, nil
		}
	}
	options := make([]string, len(KnownJudgeCodes))
	for i, known := range KnownJudgeCodes {
		options[i] = string(known)
	}
	return "", serviceerr.NewValidationError(
		fmt.Sprintf("invalid judge. Valid options: %s", strings.Join(options, ", ")), nil)
}

// ProblemRef identifies a problem on one judge. Key is judge-specific and canonical
// (Codeforces: "<contestId>/<INDEX>", e.g. "1520/B", "102222/A").
type ProblemRef struct {
	Judge JudgeCode
	Key   string
}

// Verdict is a judge-neutral submission outcome.
type Verdict string

const (
	VerdictAccepted         Verdict = "accepted"
	VerdictCompilationError Verdict = "compilation_error"
	VerdictWrongAnswer      Verdict = "wrong_answer"
	VerdictTimeLimit        Verdict = "time_limit"
	VerdictMemoryLimit      Verdict = "memory_limit"
	VerdictRuntimeError     Verdict = "runtime_error"
	VerdictPending          Verdict = "pending" // still judging or verdict absent
	VerdictOther            Verdict = "other"
)

// Submission is one judged attempt, normalized across judges.
type Submission struct {
	ID          int64
	Problem     ProblemRef
	Verdict     Verdict
	SubmittedAt time.Time
}

// VerificationProblem is where a user submits a compilation error to prove ownership.
type VerificationProblem struct {
	Problem ProblemRef
	Name    string
	URL     string
}
