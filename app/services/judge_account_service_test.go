package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/JorgeIba/Hurion/app/customerr/dataerr"
	"github.com/JorgeIba/Hurion/app/customerr/judgeerr"
	"github.com/JorgeIba/Hurion/app/customerr/serviceerr"
	"github.com/JorgeIba/Hurion/app/data"
	"github.com/JorgeIba/Hurion/app/data/mock_data"
	"github.com/JorgeIba/Hurion/app/services/mock_services"
	"github.com/JorgeIba/Hurion/app/services/service_model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

const (
	linkingJudge                              = service_model.JudgeCodeforces
	unregisteredJudge service_model.JudgeCode = "atcoder"
	typedHandle                               = "TOURIST"
	canonicalHandle                           = "Tourist"
	linkingUserID                             = "u1"
	otherUserID                               = "u2"
)

var (
	linkingUser         = service_model.User{UserID: linkingUserID, DisplayName: "Ana"}
	linkIssuedAt        = time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	verificationProblem = service_model.VerificationProblem{
		Problem: service_model.ProblemRef{Judge: linkingJudge, Key: "100/A"},
		Name:    "Old Problem",
		URL:     "https://codeforces.com/contest/100/problem/A",
	}
	otherProblem = service_model.ProblemRef{Judge: linkingJudge, Key: "200/B"}
)

func challengeIssuedAt(issuedAt time.Time) LinkChallenge {
	return LinkChallenge{
		UserID:   linkingUserID,
		Judge:    linkingJudge,
		Handle:   canonicalHandle,
		Problem:  verificationProblem,
		IssuedAt: issuedAt,
	}
}

func submissionOf(problem service_model.ProblemRef, verdict service_model.Verdict, at time.Time) service_model.Submission {
	return service_model.Submission{Problem: problem, Verdict: verdict, SubmittedAt: at}
}

type judgeAccountFixture struct {
	service *JudgeAccountService
	store   *mock_data.MockDataStore
	judge   *mock_services.MockJudge
}

func newJudgeAccountFixture(t *testing.T, now time.Time) judgeAccountFixture {
	t.Helper()
	ctrl := gomock.NewController(t)
	store := mock_data.NewMockDataStore(ctrl)
	judge := mock_services.NewMockJudge(ctrl)
	judge.EXPECT().Code().Return(linkingJudge).AnyTimes()
	registry, err := NewJudgeRegistry(judge)
	require.NoError(t, err)
	return judgeAccountFixture{
		service: &JudgeAccountService{Datastore: store, Judges: registry, Now: func() time.Time { return now }},
		store:   store,
		judge:   judge,
	}
}

func TestJudgeAccountService_StartLink(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		now        time.Time
		judgeCode  service_model.JudgeCode
		setup      func(f judgeAccountFixture)
		assertFunc func(t *testing.T, challenge LinkChallenge, err error)
	}{
		{
			name:      "happy path returns the canonical handle and writes nothing",
			now:       linkIssuedAt,
			judgeCode: linkingJudge,
			setup: func(f judgeAccountFixture) {
				f.judge.EXPECT().CanonicalHandle(gomock.Any(), typedHandle).Return(canonicalHandle, nil)
				f.store.EXPECT().GetJudgeAccountByHandle(string(linkingJudge), canonicalHandle).Return(data.JudgeAccount{}, dataerr.NewNotFoundError("none", nil))
				f.judge.EXPECT().RandomVerificationProblem(gomock.Any()).Return(verificationProblem, nil).Times(1)
			},
			assertFunc: func(t *testing.T, challenge LinkChallenge, err error) {
				require.NoError(t, err)
				assert.Equal(t, LinkChallenge{
					UserID:   linkingUserID,
					Judge:    linkingJudge,
					Handle:   canonicalHandle,
					Problem:  verificationProblem,
					IssuedAt: linkIssuedAt,
				}, challenge)
			},
		},
		{
			name:      "IssuedAt is truncated to the whole second",
			now:       linkIssuedAt.Add(789 * time.Millisecond),
			judgeCode: linkingJudge,
			setup: func(f judgeAccountFixture) {
				f.judge.EXPECT().CanonicalHandle(gomock.Any(), typedHandle).Return(canonicalHandle, nil)
				f.store.EXPECT().GetJudgeAccountByHandle(gomock.Any(), gomock.Any()).Return(data.JudgeAccount{}, dataerr.NewNotFoundError("none", nil))
				f.judge.EXPECT().RandomVerificationProblem(gomock.Any()).Return(verificationProblem, nil)
			},
			assertFunc: func(t *testing.T, challenge LinkChallenge, err error) {
				require.NoError(t, err)
				assert.Equal(t, linkIssuedAt, challenge.IssuedAt)
			},
		},
		{
			name:      "unknown judge is a validation error without judge calls",
			now:       linkIssuedAt,
			judgeCode: unregisteredJudge,
			assertFunc: func(t *testing.T, _ LinkChallenge, err error) {
				assert.IsType(t, &serviceerr.ValidationError{}, err)
			},
		},
		{
			name:      "invalid handle is a validation error",
			now:       linkIssuedAt,
			judgeCode: linkingJudge,
			setup: func(f judgeAccountFixture) {
				f.judge.EXPECT().CanonicalHandle(gomock.Any(), typedHandle).Return("", judgeerr.NewInvalidHandleError("bad", nil))
			},
			assertFunc: func(t *testing.T, _ LinkChallenge, err error) {
				assert.IsType(t, &serviceerr.ValidationError{}, err)
			},
		},
		{
			name:      "handle not found is a not-found info error",
			now:       linkIssuedAt,
			judgeCode: linkingJudge,
			setup: func(f judgeAccountFixture) {
				f.judge.EXPECT().CanonicalHandle(gomock.Any(), typedHandle).Return("", judgeerr.NewHandleNotFoundError("missing", nil))
			},
			assertFunc: func(t *testing.T, _ LinkChallenge, err error) {
				assert.IsType(t, &serviceerr.NotFoundInfoError{}, err)
			},
		},
		{
			name:      "judge unavailable is an internal error",
			now:       linkIssuedAt,
			judgeCode: linkingJudge,
			setup: func(f judgeAccountFixture) {
				f.judge.EXPECT().CanonicalHandle(gomock.Any(), typedHandle).Return("", judgeerr.NewUnavailableError("down", nil))
			},
			assertFunc: func(t *testing.T, _ LinkChallenge, err error) {
				assert.IsType(t, &serviceerr.InternalError{}, err)
			},
		},
		{
			name:      "handle owned by another user is a conflict",
			now:       linkIssuedAt,
			judgeCode: linkingJudge,
			setup: func(f judgeAccountFixture) {
				f.judge.EXPECT().CanonicalHandle(gomock.Any(), typedHandle).Return(canonicalHandle, nil)
				f.store.EXPECT().GetJudgeAccountByHandle(string(linkingJudge), canonicalHandle).Return(data.JudgeAccount{UserID: otherUserID}, nil)
			},
			assertFunc: func(t *testing.T, _ LinkChallenge, err error) {
				assert.IsType(t, &serviceerr.ConflictError{}, err)
				assert.Contains(t, err.Error(), "another member")
			},
		},
		{
			name:      "handle already linked to the same user is a conflict",
			now:       linkIssuedAt,
			judgeCode: linkingJudge,
			setup: func(f judgeAccountFixture) {
				f.judge.EXPECT().CanonicalHandle(gomock.Any(), typedHandle).Return(canonicalHandle, nil)
				f.store.EXPECT().GetJudgeAccountByHandle(string(linkingJudge), canonicalHandle).Return(data.JudgeAccount{UserID: linkingUserID}, nil)
			},
			assertFunc: func(t *testing.T, _ LinkChallenge, err error) {
				assert.IsType(t, &serviceerr.ConflictError{}, err)
				assert.Contains(t, err.Error(), "already linked to you")
			},
		},
		{
			name:      "datastore failure is an internal error",
			now:       linkIssuedAt,
			judgeCode: linkingJudge,
			setup: func(f judgeAccountFixture) {
				f.judge.EXPECT().CanonicalHandle(gomock.Any(), typedHandle).Return(canonicalHandle, nil)
				f.store.EXPECT().GetJudgeAccountByHandle(gomock.Any(), gomock.Any()).Return(data.JudgeAccount{}, dataerr.NewQueryError("boom", nil))
			},
			assertFunc: func(t *testing.T, _ LinkChallenge, err error) {
				assert.IsType(t, &serviceerr.InternalError{}, err)
			},
		},
		{
			name:      "verification problem failure is mapped like other judge errors",
			now:       linkIssuedAt,
			judgeCode: linkingJudge,
			setup: func(f judgeAccountFixture) {
				f.judge.EXPECT().CanonicalHandle(gomock.Any(), typedHandle).Return(canonicalHandle, nil)
				f.store.EXPECT().GetJudgeAccountByHandle(gomock.Any(), gomock.Any()).Return(data.JudgeAccount{}, dataerr.NewNotFoundError("none", nil))
				f.judge.EXPECT().RandomVerificationProblem(gomock.Any()).Return(service_model.VerificationProblem{}, judgeerr.NewUnavailableError("down", nil))
			},
			assertFunc: func(t *testing.T, challenge LinkChallenge, err error) {
				assert.IsType(t, &serviceerr.InternalError{}, err)
				assert.Equal(t, LinkChallenge{}, challenge, "no challenge may be issued without a problem")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newJudgeAccountFixture(t, tt.now)
			if tt.setup != nil {
				tt.setup(f)
			}
			challenge, err := f.service.StartLink(context.Background(), linkingUser, tt.judgeCode, typedHandle)
			tt.assertFunc(t, challenge, err)
		})
	}
}

func TestJudgeAccountService_CompleteLink(t *testing.T) {
	t.Parallel()

	matchingCompilationError := func(at time.Time) service_model.Submission {
		return submissionOf(verificationProblem.Problem, service_model.VerdictCompilationError, at)
	}
	expectSubmissions := func(f judgeAccountFixture, submissions []service_model.Submission) {
		f.judge.EXPECT().MostRecentSubmissions(gomock.Any(), canonicalHandle, linkVerificationLookback).Return(submissions, nil)
	}
	expectSaved := func(f judgeAccountFixture) {
		f.store.EXPECT().SaveJudgeAccount(
			gomock.Cond(func(account data.JudgeAccount) bool {
				return account.UserID == linkingUserID && account.Judge == string(linkingJudge) && account.Handle == canonicalHandle
			}),
			data.User{UserID: linkingUserID, DisplayName: "Ana"},
		).Return(nil).Times(1)
	}

	busySubmitter := []service_model.Submission{}
	for i := range 50 {
		busySubmitter = append(busySubmitter, submissionOf(otherProblem, service_model.VerdictWrongAnswer, linkIssuedAt.Add(time.Duration(i+2)*time.Minute/10)))
	}
	busySubmitter = append(busySubmitter, matchingCompilationError(linkIssuedAt.Add(time.Minute)))

	tests := []struct {
		name       string
		now        time.Time
		challenge  LinkChallenge
		user       service_model.User
		setup      func(f judgeAccountFixture)
		assertFunc func(t *testing.T, account service_model.JudgeAccount, err error)
	}{
		{
			name:      "matching compilation error after issuance links the account",
			now:       linkIssuedAt.Add(2 * time.Minute),
			challenge: challengeIssuedAt(linkIssuedAt),
			user:      linkingUser,
			setup: func(f judgeAccountFixture) {
				expectSubmissions(f, []service_model.Submission{matchingCompilationError(linkIssuedAt.Add(time.Minute))})
				expectSaved(f)
			},
			assertFunc: func(t *testing.T, account service_model.JudgeAccount, err error) {
				require.NoError(t, err)
				assert.Equal(t, linkingUserID, account.UserID)
				assert.Equal(t, linkingJudge, account.Judge)
				assert.Equal(t, canonicalHandle, account.Handle)
			},
		},
		{
			name:      "compilation error exactly at IssuedAt succeeds",
			now:       linkIssuedAt.Add(time.Minute),
			challenge: challengeIssuedAt(linkIssuedAt),
			user:      linkingUser,
			setup: func(f judgeAccountFixture) {
				expectSubmissions(f, []service_model.Submission{matchingCompilationError(linkIssuedAt)})
				expectSaved(f)
			},
			assertFunc: func(t *testing.T, _ service_model.JudgeAccount, err error) {
				assert.NoError(t, err)
			},
		},
		{
			name:      "busy submitter with 50 newer submissions still links",
			now:       linkIssuedAt.Add(5 * time.Minute),
			challenge: challengeIssuedAt(linkIssuedAt),
			user:      linkingUser,
			setup: func(f judgeAccountFixture) {
				expectSubmissions(f, busySubmitter)
				expectSaved(f)
			},
			assertFunc: func(t *testing.T, _ service_model.JudgeAccount, err error) {
				assert.NoError(t, err)
			},
		},
		{
			name:      "compilation error on another problem does not link",
			now:       linkIssuedAt.Add(time.Minute),
			challenge: challengeIssuedAt(linkIssuedAt),
			user:      linkingUser,
			setup: func(f judgeAccountFixture) {
				expectSubmissions(f, []service_model.Submission{submissionOf(otherProblem, service_model.VerdictCompilationError, linkIssuedAt.Add(time.Second))})
			},
			assertFunc: func(t *testing.T, _ service_model.JudgeAccount, err error) {
				assert.IsType(t, &serviceerr.NotFoundInfoError{}, err)
			},
		},
		{
			name:      "wrong answer on the right problem does not link",
			now:       linkIssuedAt.Add(time.Minute),
			challenge: challengeIssuedAt(linkIssuedAt),
			user:      linkingUser,
			setup: func(f judgeAccountFixture) {
				expectSubmissions(f, []service_model.Submission{submissionOf(verificationProblem.Problem, service_model.VerdictWrongAnswer, linkIssuedAt.Add(time.Second))})
			},
			assertFunc: func(t *testing.T, _ service_model.JudgeAccount, err error) {
				assert.IsType(t, &serviceerr.NotFoundInfoError{}, err)
			},
		},
		{
			name:      "compilation error one second before IssuedAt does not link",
			now:       linkIssuedAt.Add(time.Minute),
			challenge: challengeIssuedAt(linkIssuedAt),
			user:      linkingUser,
			setup: func(f judgeAccountFixture) {
				expectSubmissions(f, []service_model.Submission{matchingCompilationError(linkIssuedAt.Add(-time.Second))})
			},
			assertFunc: func(t *testing.T, _ service_model.JudgeAccount, err error) {
				assert.IsType(t, &serviceerr.NotFoundInfoError{}, err)
			},
		},
		{
			name:      "no submissions does not link",
			now:       linkIssuedAt.Add(time.Minute),
			challenge: challengeIssuedAt(linkIssuedAt),
			user:      linkingUser,
			setup: func(f judgeAccountFixture) {
				expectSubmissions(f, nil)
			},
			assertFunc: func(t *testing.T, _ service_model.JudgeAccount, err error) {
				assert.IsType(t, &serviceerr.NotFoundInfoError{}, err)
			},
		},
		{
			name:      "expired challenge is a validation error without judge calls",
			now:       linkIssuedAt.Add(LinkChallengeTTL + time.Second),
			challenge: challengeIssuedAt(linkIssuedAt),
			user:      linkingUser,
			assertFunc: func(t *testing.T, _ service_model.JudgeAccount, err error) {
				assert.IsType(t, &serviceerr.ValidationError{}, err)
			},
		},
		{
			name:      "challenge exactly at the TTL is still valid",
			now:       linkIssuedAt.Add(LinkChallengeTTL),
			challenge: challengeIssuedAt(linkIssuedAt),
			user:      linkingUser,
			setup: func(f judgeAccountFixture) {
				expectSubmissions(f, []service_model.Submission{matchingCompilationError(linkIssuedAt.Add(time.Minute))})
				expectSaved(f)
			},
			assertFunc: func(t *testing.T, _ service_model.JudgeAccount, err error) {
				assert.NoError(t, err)
			},
		},
		{
			name:      "challenge of another user is an internal error without judge calls",
			now:       linkIssuedAt.Add(time.Minute),
			challenge: challengeIssuedAt(linkIssuedAt),
			user:      service_model.User{UserID: otherUserID, DisplayName: "Bia"},
			assertFunc: func(t *testing.T, _ service_model.JudgeAccount, err error) {
				assert.IsType(t, &serviceerr.InternalError{}, err)
			},
		},
		{
			name:      "judge failure while fetching submissions is mapped",
			now:       linkIssuedAt.Add(time.Minute),
			challenge: challengeIssuedAt(linkIssuedAt),
			user:      linkingUser,
			setup: func(f judgeAccountFixture) {
				f.judge.EXPECT().MostRecentSubmissions(gomock.Any(), canonicalHandle, linkVerificationLookback).Return(nil, judgeerr.NewRateLimitedError("slow down", nil))
			},
			assertFunc: func(t *testing.T, _ service_model.JudgeAccount, err error) {
				assert.IsType(t, &serviceerr.InternalError{}, err)
			},
		},
		{
			name:      "handle claimed by another member in the meantime is a conflict",
			now:       linkIssuedAt.Add(time.Minute),
			challenge: challengeIssuedAt(linkIssuedAt),
			user:      linkingUser,
			setup: func(f judgeAccountFixture) {
				expectSubmissions(f, []service_model.Submission{matchingCompilationError(linkIssuedAt.Add(time.Second))})
				f.store.EXPECT().SaveJudgeAccount(gomock.Any(), gomock.Any()).Return(dataerr.NewRowConflictError("taken", errors.New("unique")))
			},
			assertFunc: func(t *testing.T, _ service_model.JudgeAccount, err error) {
				assert.IsType(t, &serviceerr.ConflictError{}, err)
			},
		},
		{
			name:      "save failure is an internal error",
			now:       linkIssuedAt.Add(time.Minute),
			challenge: challengeIssuedAt(linkIssuedAt),
			user:      linkingUser,
			setup: func(f judgeAccountFixture) {
				expectSubmissions(f, []service_model.Submission{matchingCompilationError(linkIssuedAt.Add(time.Second))})
				f.store.EXPECT().SaveJudgeAccount(gomock.Any(), gomock.Any()).Return(dataerr.NewQueryError("boom", nil))
			},
			assertFunc: func(t *testing.T, _ service_model.JudgeAccount, err error) {
				assert.IsType(t, &serviceerr.InternalError{}, err)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newJudgeAccountFixture(t, tt.now)
			if tt.setup != nil {
				tt.setup(f)
			}
			account, err := f.service.CompleteLink(context.Background(), tt.user, tt.challenge)
			tt.assertFunc(t, account, err)
		})
	}
}

func TestJudgeAccountService_Unlink(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		setup      func(f judgeAccountFixture)
		assertFunc func(t *testing.T, err error)
	}{
		{
			name: "existing account is removed",
			setup: func(f judgeAccountFixture) {
				f.store.EXPECT().DeleteJudgeAccount(linkingUserID, string(linkingJudge)).Return(true, nil)
			},
			assertFunc: func(t *testing.T, err error) { assert.NoError(t, err) },
		},
		{
			name: "missing account is a not-found info error",
			setup: func(f judgeAccountFixture) {
				f.store.EXPECT().DeleteJudgeAccount(linkingUserID, string(linkingJudge)).Return(false, nil)
			},
			assertFunc: func(t *testing.T, err error) {
				assert.IsType(t, &serviceerr.NotFoundInfoError{}, err)
			},
		},
		{
			name: "datastore failure is an internal error",
			setup: func(f judgeAccountFixture) {
				f.store.EXPECT().DeleteJudgeAccount(linkingUserID, string(linkingJudge)).Return(false, dataerr.NewQueryError("boom", nil))
			},
			assertFunc: func(t *testing.T, err error) {
				assert.IsType(t, &serviceerr.InternalError{}, err)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newJudgeAccountFixture(t, linkIssuedAt)
			tt.setup(f)
			tt.assertFunc(t, f.service.Unlink(linkingUserID, linkingJudge))
		})
	}
}

func TestJudgeAccountService_GetAccounts(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		setup      func(f judgeAccountFixture)
		assertFunc func(t *testing.T, accounts []service_model.JudgeAccount, err error)
	}{
		{
			name: "maps data accounts to service accounts",
			setup: func(f judgeAccountFixture) {
				f.store.EXPECT().GetJudgeAccountsByUserID(linkingUserID).Return([]data.JudgeAccount{
					{UserID: linkingUserID, Judge: string(linkingJudge), Handle: canonicalHandle, VerifiedAt: linkIssuedAt},
				}, nil)
			},
			assertFunc: func(t *testing.T, accounts []service_model.JudgeAccount, err error) {
				require.NoError(t, err)
				assert.Equal(t, []service_model.JudgeAccount{
					{UserID: linkingUserID, Judge: linkingJudge, Handle: canonicalHandle, VerifiedAt: linkIssuedAt},
				}, accounts)
			},
		},
		{
			name: "datastore failure is an internal error",
			setup: func(f judgeAccountFixture) {
				f.store.EXPECT().GetJudgeAccountsByUserID(linkingUserID).Return(nil, dataerr.NewQueryError("boom", nil))
			},
			assertFunc: func(t *testing.T, _ []service_model.JudgeAccount, err error) {
				assert.IsType(t, &serviceerr.InternalError{}, err)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newJudgeAccountFixture(t, linkIssuedAt)
			tt.setup(f)
			accounts, err := f.service.GetAccounts(linkingUserID)
			tt.assertFunc(t, accounts, err)
		})
	}
}
