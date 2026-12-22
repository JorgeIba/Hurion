package service_model

import (
	"fmt"
	"strings"
	"time"

	"github.com/JorgeIba/Hurion/app/customerr/serviceerr"
)

type JudgeCode string

const JudgeCodeforces JudgeCode = "codeforces"

var KnownJudgeCodes = []JudgeCode{JudgeCodeforces}

var judgeDisplayNames = map[JudgeCode]string{
	JudgeCodeforces: "Codeforces",
}

func (c JudgeCode) DisplayName() string { return judgeDisplayNames[c] }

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

type ProblemRef struct {
	Judge JudgeCode
	Key   string
}

type Verdict string

const (
	VerdictAccepted         Verdict = "accepted"
	VerdictCompilationError Verdict = "compilation_error"
	VerdictWrongAnswer      Verdict = "wrong_answer"
	VerdictTimeLimit        Verdict = "time_limit"
	VerdictMemoryLimit      Verdict = "memory_limit"
	VerdictRuntimeError     Verdict = "runtime_error"
	VerdictPending          Verdict = "pending"
	VerdictOther            Verdict = "other"
)

type Submission struct {
	ID          int64
	Problem     ProblemRef
	Verdict     Verdict
	SubmittedAt time.Time
}

type VerificationProblem struct {
	Problem ProblemRef
	Name    string
	URL     string
}

type JudgeAccount struct {
	UserID       string
	Judge        JudgeCode
	Handle       string
	VerifiedAt   time.Time
	LastSyncedAt *time.Time
}
