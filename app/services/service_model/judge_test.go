package service_model

import (
	"testing"

	"github.com/JorgeIba/Hurion/app/customerr/serviceerr"
	"github.com/stretchr/testify/assert"
)

func TestParseJudgeCode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    JudgeCode
		wantErr bool
	}{
		{name: "lowercase", input: "codeforces", want: JudgeCodeforces},
		{name: "trims and lowercases", input: " Codeforces ", want: JudgeCodeforces},
		{name: "uppercase", input: "CODEFORCES", want: JudgeCodeforces},
		{name: "empty", input: "", wantErr: true},
		{name: "unknown judge", input: "atcoder", wantErr: true},
		{name: "inner space", input: "code forces", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ParseJudgeCode(tt.input)
			if tt.wantErr {
				assert.IsType(t, &serviceerr.ValidationError{}, err)
				assert.Empty(t, got)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestKnownJudgeCodesAreParseable(t *testing.T) {
	t.Parallel()

	for _, code := range KnownJudgeCodes {
		got, err := ParseJudgeCode(string(code))
		assert.NoError(t, err)
		assert.Equal(t, code, got)
	}
}
