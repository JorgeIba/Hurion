package services

import (
	"testing"

	"github.com/JorgeIba/Hurion/app/services/mock_services"
	"github.com/JorgeIba/Hurion/app/services/service_model"
	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"
)

const testJudgeB service_model.JudgeCode = "judge_b"

// newMockJudge returns a judge with the given code. match is the key its parser accepts
// ("" means it never matches). The parser is optional so order-insensitive tests stay simple.
func newMockJudge(ctrl *gomock.Controller, code service_model.JudgeCode, match string) *mock_services.MockJudge {
	j := mock_services.NewMockJudge(ctrl)
	j.EXPECT().Code().Return(code).AnyTimes()
	j.EXPECT().ParseProblemURL(gomock.Any()).DoAndReturn(
		func(string) (service_model.ProblemRef, bool) {
			if match == "" {
				return service_model.ProblemRef{}, false
			}
			return service_model.ProblemRef{Judge: code, Key: match}, true
		}).AnyTimes()
	return j
}

func TestNewJudgeRegistry(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		judges  func(ctrl *gomock.Controller) []Judge
		wantErr bool
	}{
		{
			name:   "no judges",
			judges: func(*gomock.Controller) []Judge { return nil },
		},
		{
			name: "distinct codes",
			judges: func(ctrl *gomock.Controller) []Judge {
				return []Judge{
					newMockJudge(ctrl, service_model.JudgeCodeforces, ""),
					newMockJudge(ctrl, testJudgeB, ""),
				}
			},
		},
		{
			name:    "nil judge",
			judges:  func(*gomock.Controller) []Judge { return []Judge{nil} },
			wantErr: true,
		},
		{
			name: "duplicate code",
			judges: func(ctrl *gomock.Controller) []Judge {
				return []Judge{
					newMockJudge(ctrl, service_model.JudgeCodeforces, ""),
					newMockJudge(ctrl, service_model.JudgeCodeforces, ""),
				}
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)

			r, err := NewJudgeRegistry(tt.judges(ctrl)...)
			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, r)
				return
			}
			assert.NoError(t, err)
			assert.NotNil(t, r)
		})
	}
}

func TestJudgeRegistry_CodesAndGet(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)

	cf := newMockJudge(ctrl, service_model.JudgeCodeforces, "")
	b := newMockJudge(ctrl, testJudgeB, "")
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

	tests := []struct {
		name     string
		registry func(ctrl *gomock.Controller) *JudgeRegistry
		want     service_model.ProblemRef
		wantOK   bool
	}{
		{
			name: "first matching judge wins",
			registry: func(ctrl *gomock.Controller) *JudgeRegistry {
				first := newMockJudge(ctrl, service_model.JudgeCodeforces, "1/A")
				second := newMockJudge(ctrl, testJudgeB, "2/B")
				r, _ := NewJudgeRegistry(first, second)
				return r
			},
			want:   service_model.ProblemRef{Judge: service_model.JudgeCodeforces, Key: "1/A"},
			wantOK: true,
		},
		{
			name: "skips non-matching judge",
			registry: func(ctrl *gomock.Controller) *JudgeRegistry {
				first := newMockJudge(ctrl, service_model.JudgeCodeforces, "")
				second := newMockJudge(ctrl, testJudgeB, "2/B")
				r, _ := NewJudgeRegistry(first, second)
				return r
			},
			want:   service_model.ProblemRef{Judge: testJudgeB, Key: "2/B"},
			wantOK: true,
		},
		{
			name: "no judge matches",
			registry: func(ctrl *gomock.Controller) *JudgeRegistry {
				r, _ := NewJudgeRegistry(newMockJudge(ctrl, service_model.JudgeCodeforces, ""))
				return r
			},
		},
		{
			name: "empty registry",
			registry: func(*gomock.Controller) *JudgeRegistry {
				r, _ := NewJudgeRegistry()
				return r
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)

			got, ok := tt.registry(ctrl).MatchProblem("https://example.com/p")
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
