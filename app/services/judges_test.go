package services

import (
	"testing"

	"github.com/JorgeIba/Hurion/app/services/mock_services"
	"github.com/JorgeIba/Hurion/app/services/service_model"
	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"
)

const (
	testJudgeB  service_model.JudgeCode = "judge_b"
	rejectsURLs                         = ""
)

func newMockJudge(ctrl *gomock.Controller, code service_model.JudgeCode, matchKey string) *mock_services.MockJudge {
	j := mock_services.NewMockJudge(ctrl)
	j.EXPECT().Code().Return(code).AnyTimes()
	j.EXPECT().ParseProblemURL(gomock.Any()).DoAndReturn(
		func(string) (service_model.ProblemRef, bool) {
			return service_model.ProblemRef{Judge: code, Key: matchKey}, matchKey != rejectsURLs
		}).AnyTimes()
	return j
}

func TestNewJudgeRegistry_Rejects(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		judges func(ctrl *gomock.Controller) []Judge
	}{
		{
			name:   "nil judge",
			judges: func(*gomock.Controller) []Judge { return []Judge{nil} },
		},
		{
			name: "duplicate code",
			judges: func(ctrl *gomock.Controller) []Judge {
				return []Judge{
					newMockJudge(ctrl, service_model.JudgeCodeforces, rejectsURLs),
					newMockJudge(ctrl, service_model.JudgeCodeforces, rejectsURLs),
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r, err := NewJudgeRegistry(tt.judges(gomock.NewController(t))...)
			assert.Error(t, err)
			assert.Nil(t, r)
		})
	}
}

func TestJudgeRegistry_CodesAndGet(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)

	cf := newMockJudge(ctrl, service_model.JudgeCodeforces, rejectsURLs)
	b := newMockJudge(ctrl, testJudgeB, rejectsURLs)
	r, err := NewJudgeRegistry(b, cf)
	assert.NoError(t, err)

	codes := r.Codes()
	assert.Equal(t, []service_model.JudgeCode{testJudgeB, service_model.JudgeCodeforces}, codes)
	codes[0] = "mutated"
	assert.Equal(t, testJudgeB, r.Codes()[0], "Codes must return a copy")

	got, ok := r.Get(service_model.JudgeCodeforces)
	assert.True(t, ok)
	assert.Same(t, cf, got)

	got, ok = r.Get("unknown")
	assert.False(t, ok)
	assert.Nil(t, got)
}

func TestJudgeRegistry_MatchProblem(t *testing.T) {
	t.Parallel()

	codes := []service_model.JudgeCode{service_model.JudgeCodeforces, testJudgeB}
	tests := []struct {
		name             string
		matchKeyPerJudge []string
		want             service_model.ProblemRef
		wantOK           bool
	}{
		{
			name:             "first match wins",
			matchKeyPerJudge: []string{"1/A", "2/B"},
			want:             service_model.ProblemRef{Judge: service_model.JudgeCodeforces, Key: "1/A"},
			wantOK:           true,
		},
		{
			name:             "skips non-matching judge",
			matchKeyPerJudge: []string{rejectsURLs, "2/B"},
			want:             service_model.ProblemRef{Judge: testJudgeB, Key: "2/B"},
			wantOK:           true,
		},
		{name: "none match", matchKeyPerJudge: []string{rejectsURLs, rejectsURLs}},
		{name: "empty registry"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)

			var judges []Judge
			for i, m := range tt.matchKeyPerJudge {
				judges = append(judges, newMockJudge(ctrl, codes[i], m))
			}
			r, err := NewJudgeRegistry(judges...)
			assert.NoError(t, err)

			got, ok := r.MatchProblem("https://example.com/p")
			assert.Equal(t, tt.wantOK, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestJudgeRegistry_Nil(t *testing.T) {
	t.Parallel()

	var r *JudgeRegistry

	assert.Empty(t, r.Codes())

	got, ok := r.Get(service_model.JudgeCodeforces)
	assert.False(t, ok)
	assert.Nil(t, got)

	ref, ok := r.MatchProblem("https://example.com/p")
	assert.False(t, ok)
	assert.Equal(t, service_model.ProblemRef{}, ref)
}
