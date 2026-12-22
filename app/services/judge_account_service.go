package services

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/JorgeIba/Hurion/app/customerr/dataerr"
	"github.com/JorgeIba/Hurion/app/customerr/judgeerr"
	"github.com/JorgeIba/Hurion/app/customerr/serviceerr"
	"github.com/JorgeIba/Hurion/app/data"
	"github.com/JorgeIba/Hurion/app/services/service_model"
)

const (
	LinkChallengeTTL         = 10 * time.Minute
	linkVerificationLookback = 200
	challengeIssuedAtGrain   = time.Second
)

type JudgeAccountService struct {
	Datastore data.DataStore
	Judges    *JudgeRegistry
	Now       func() time.Time
}

type LinkChallenge struct {
	UserID   string
	Judge    service_model.JudgeCode
	Handle   string
	Problem  service_model.VerificationProblem
	IssuedAt time.Time
}

func (s *JudgeAccountService) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

func (s *JudgeAccountService) registeredJudge(code service_model.JudgeCode) (Judge, error) {
	judge, ok := s.Judges.Get(code)
	if !ok {
		return nil, serviceerr.NewValidationError(fmt.Sprintf("judge %q is not available", code), nil)
	}
	return judge, nil
}

func mapJudgeError(code service_model.JudgeCode, err error) error {
	name := code.DisplayName()
	switch {
	case errors.As(err, new(*judgeerr.InvalidHandleError)):
		return serviceerr.NewValidationError(fmt.Sprintf("that is not a valid %s handle", name), err)
	case errors.As(err, new(*judgeerr.HandleNotFoundError)):
		return serviceerr.NewNotFoundInfoError(fmt.Sprintf("%s has no user with that handle", name), err)
	default:
		return serviceerr.NewInternalError(fmt.Sprintf("%s is not responding right now, try again later", name), err)
	}
}

func (s *JudgeAccountService) StartLink(ctx context.Context, user service_model.User, code service_model.JudgeCode, handle string) (LinkChallenge, error) {
	judge, err := s.registeredJudge(code)
	if err != nil {
		return LinkChallenge{}, err
	}

	canonicalHandle, err := judge.CanonicalHandle(ctx, handle)
	if err != nil {
		return LinkChallenge{}, mapJudgeError(code, err)
	}

	owner, err := s.Datastore.GetJudgeAccountByHandle(string(code), canonicalHandle)
	switch {
	case err == nil && owner.UserID == user.UserID:
		return LinkChallenge{}, serviceerr.NewConflictError(fmt.Sprintf("this %s handle is already linked to you", code.DisplayName()), nil)
	case err == nil:
		return LinkChallenge{}, serviceerr.NewConflictError(fmt.Sprintf("this %s handle is already linked to another member", code.DisplayName()), nil)
	case !dataerr.IsNotFound(err):
		return LinkChallenge{}, serviceerr.MakeGeneralError(err)
	}

	problem, err := judge.RandomVerificationProblem(ctx)
	if err != nil {
		return LinkChallenge{}, mapJudgeError(code, err)
	}

	return LinkChallenge{
		UserID:   user.UserID,
		Judge:    code,
		Handle:   canonicalHandle,
		Problem:  problem,
		IssuedAt: s.now().Truncate(challengeIssuedAtGrain),
	}, nil
}

func (s *JudgeAccountService) CompleteLink(ctx context.Context, user service_model.User, challenge LinkChallenge) (service_model.JudgeAccount, error) {
	if challenge.UserID != user.UserID {
		return service_model.JudgeAccount{}, serviceerr.NewInternalError("link challenge belongs to another user", nil)
	}

	now := s.now()
	if now.Sub(challenge.IssuedAt) > LinkChallengeTTL {
		return service_model.JudgeAccount{}, serviceerr.NewValidationError("the verification expired, start linking again", nil)
	}

	judge, err := s.registeredJudge(challenge.Judge)
	if err != nil {
		return service_model.JudgeAccount{}, err
	}

	submissions, err := judge.MostRecentSubmissions(ctx, challenge.Handle, linkVerificationLookback)
	if err != nil {
		return service_model.JudgeAccount{}, mapJudgeError(challenge.Judge, err)
	}

	if !hasChallengeCompilationError(submissions, challenge) {
		return service_model.JudgeAccount{}, serviceerr.NewNotFoundInfoError(
			"no compilation error was found on the verification problem since the verification started. Submit one and try again", nil)
	}

	account := service_model.JudgeAccount{UserID: user.UserID, Judge: challenge.Judge, Handle: challenge.Handle, VerifiedAt: now}
	if err := s.Datastore.SaveJudgeAccount(mapServiceJudgeAccountToDataJudgeAccount(account), mapServiceUserToDataUser(user)); err != nil {
		if dataerr.IsRowConflict(err) {
			return service_model.JudgeAccount{}, serviceerr.NewConflictError(
				fmt.Sprintf("this %s handle was linked by another member in the meantime", challenge.Judge.DisplayName()), err)
		}
		return service_model.JudgeAccount{}, serviceerr.MakeGeneralError(err)
	}
	return account, nil
}

func hasChallengeCompilationError(submissions []service_model.Submission, challenge LinkChallenge) bool {
	for _, submission := range submissions {
		if submission.Problem == challenge.Problem.Problem &&
			submission.Verdict == service_model.VerdictCompilationError &&
			!submission.SubmittedAt.Before(challenge.IssuedAt) {
			return true
		}
	}
	return false
}

func (s *JudgeAccountService) Unlink(userID string, code service_model.JudgeCode) error {
	deleted, err := s.Datastore.DeleteJudgeAccount(userID, string(code))
	if err != nil {
		return serviceerr.MakeGeneralError(err)
	}
	if !deleted {
		return serviceerr.NewNotFoundInfoError(fmt.Sprintf("no %s account is linked", code.DisplayName()), nil)
	}
	return nil
}

func (s *JudgeAccountService) GetAccounts(userID string) ([]service_model.JudgeAccount, error) {
	accounts, err := s.Datastore.GetJudgeAccountsByUserID(userID)
	if err != nil {
		return nil, serviceerr.MakeGeneralError(err)
	}
	return mapDataJudgeAccountsToServiceJudgeAccounts(accounts), nil
}
