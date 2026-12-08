// Package codeforces implements the Judge port for codeforces.com.
package codeforces

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/JorgeIba/Hurion/app/services/service_model"
)

var (
	problemIndexPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]{0,3}$`)
	contestIDPattern    = regexp.MustCompile(`^[1-9][0-9]*$`)
	problemHosts        = map[string]bool{
		"codeforces.com": true, "www.codeforces.com": true,
		"m1.codeforces.com": true, "m2.codeforces.com": true, "m3.codeforces.com": true,
	}
)

// problemKey is the canonical key, shared by the URL parser and submission mapping.
func problemKey(contestID int, index string) string {
	return strconv.Itoa(contestID) + "/" + strings.ToUpper(index)
}

// ParseProblemURL recognizes contest, problemset and gym problem URLs.
func ParseProblemURL(rawURL string) (service_model.ProblemRef, bool) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Port() != "" || !problemHosts[strings.ToLower(u.Hostname())] {
		return service_model.ProblemRef{}, false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	var contest, index string
	switch {
	case len(parts) == 4 && (parts[0] == "contest" || parts[0] == "gym") && parts[2] == "problem":
		contest, index = parts[1], parts[3]
	case len(parts) == 4 && parts[0] == "problemset" && (parts[1] == "problem" || parts[1] == "gymProblem"):
		contest, index = parts[2], parts[3]
	default:
		return service_model.ProblemRef{}, false
	}
	id, err := strconv.Atoi(contest)
	if err != nil || !contestIDPattern.MatchString(contest) || !problemIndexPattern.MatchString(index) {
		return service_model.ProblemRef{}, false
	}
	return service_model.ProblemRef{Judge: service_model.JudgeCodeforces, Key: problemKey(id, index)}, true
}
