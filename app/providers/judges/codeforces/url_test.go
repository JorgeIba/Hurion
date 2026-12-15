package codeforces

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/JorgeIba/Hurion/app/services/service_model"
)

// urlCases are shared with the "keys agree" client test.
var urlCases = []struct {
	name    string
	input   string
	wantKey string // empty means no match
}{
	{"contest", "https://codeforces.com/contest/1520/problem/B", "1520/B"},
	{"problemset http", "http://codeforces.com/problemset/problem/4/A", "4/A"},
	{"www lowercase index", "https://www.codeforces.com/problemset/problem/1520/b", "1520/B"},
	{"mobile query fragment", "https://m2.codeforces.com/contest/1520/problem/C2?locale=en#x", "1520/C2"},
	{"m1 host", "https://m1.codeforces.com/contest/1/problem/A", "1/A"},
	{"m3 host", "https://m3.codeforces.com/contest/1/problem/A", "1/A"},
	{"gym trailing slash", "https://codeforces.com/gym/102222/problem/A/", "102222/A"},
	{"gymProblem", "https://codeforces.com/problemset/gymProblem/100001/A", "100001/A"},
	{"uppercase host", "https://CODEFORCES.COM/contest/1/problem/A", "1/A"},
	{"digit index", "https://codeforces.com/contest/921/problem/03", "921/03"},
	{"single digit index", "https://codeforces.com/contest/1520/problem/1", "1520/1"},
	{"group", "https://codeforces.com/group/abc/contest/123/problem/A", ""},
	{"contest without problem", "https://codeforces.com/contest/1520", ""},
	{"suffix host", "https://codeforces.com.evil.com/contest/1/problem/A", ""},
	{"prefix host", "https://evilcodeforces.com/contest/1/problem/A", ""},
	{"other judge", "https://atcoder.jp/contests/abc100/tasks/abc100_a", ""},
	{"ftp scheme", "ftp://codeforces.com/contest/1/problem/A", ""},
	{"leading zero", "https://codeforces.com/contest/01/problem/A", ""},
	{"empty index", "https://codeforces.com/contest/1/problem/", ""},
	{"missing index segment", "https://codeforces.com/contest/1/problem", ""},
	{"long index", "https://codeforces.com/contest/1/problem/AB123", ""},
	{"zero contest", "https://codeforces.com/problemset/problem/0/A", ""},
	{"huge contest", "https://codeforces.com/contest/99999999999999999999/problem/A", ""},
	{"explicit port", "https://codeforces.com:8080/contest/1/problem/A", ""},
	{"extra path", "https://codeforces.com/contest/1/problem/A/extra", ""},
	{"not a url", "not a url", ""},
}

func TestParseProblemURL(t *testing.T) {
	t.Parallel()

	for _, tc := range urlCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, ok := ParseProblemURL(tc.input)

			assert.Equal(t, tc.wantKey != "", ok)
			if tc.wantKey != "" {
				assert.Equal(t, service_model.ProblemRef{Judge: service_model.JudgeCodeforces, Key: tc.wantKey}, got)
			} else {
				assert.Equal(t, service_model.ProblemRef{}, got)
			}
		})
	}
}
