package script

import (
	"fmt"
	"slices"
	"strings"

	"github.com/JorgeIba/Hurion/app/customerr/dataerr"
	"github.com/JorgeIba/Hurion/app/dispatcher"
)

// evalExpect checks the window of the most recent action step against an expect step.
func (r *Runner) evalExpect(st *step, window []dispatcher.OutputEvent) (ok bool, actual string) {
	inst := st.inst
	var selection []dispatcher.OutputEvent
	for _, ev := range window {
		if inst.Kind != "" && ev.Kind != inst.Kind {
			continue
		}
		if st.targetID != "" && ev.Target != st.targetID {
			continue
		}
		if st.channelID != "" && ev.ChannelID != st.channelID {
			continue
		}
		selection = append(selection, ev)
	}

	if inst.None {
		if len(selection) > 0 {
			return false, fmt.Sprintf("%d matching event(s)", len(selection))
		}
		return true, ""
	}

	if len(selection) == 0 {
		return false, fmt.Sprintf("no matching event (the step produced %d event(s))", len(window))
	}
	if inst.Count != nil && len(selection) != *inst.Count {
		return false, fmt.Sprintf("%d matching event(s)", len(selection))
	}

	for _, ev := range selection {
		text := ev.Text()
		for _, banned := range inst.NotContains {
			if strings.Contains(text, banned) {
				return false, fmt.Sprintf("an event contains %q (not_contains)", banned)
			}
		}
	}

	if len(inst.Contains) == 0 && len(inst.Reactions) == 0 && len(inst.Removed) == 0 {
		return true, ""
	}
	for _, ev := range selection {
		if eventSatisfies(ev, inst) {
			return true, ""
		}
	}
	return false, fmt.Sprintf("%d matching event(s), none satisfying contains/reactions/removed together", len(selection))
}

func eventSatisfies(ev dispatcher.OutputEvent, inst ScriptInstruction) bool {
	text := ev.Text()
	for _, want := range inst.Contains {
		if !strings.Contains(text, want) {
			return false
		}
	}
	for _, want := range inst.Reactions {
		if !slices.Contains(ev.Reactions, want) {
			return false
		}
	}
	for _, want := range inst.Removed {
		if !slices.Contains(ev.Removed, want) {
			return false
		}
	}
	return true
}

// evalCheck reads state through the read-only datastore.
func (r *Runner) evalCheck(st *step) (ok bool, actual string) {
	inst := st.inst
	switch {
	case inst.Solved != nil, inst.NotSolved != nil:
		c, want := inst.Solved, true
		if inst.NotSolved != nil {
			c, want = inst.NotSolved, false
		}
		solved, err := r.store.HasUserSolvedProblem(st.checkUserID, c.Problem)
		if err != nil {
			return false, "datastore error: " + err.Error()
		}
		if solved != want {
			return false, fmt.Sprintf("user %s solved problem %d: %t", c.User, c.Problem, solved)
		}
		return true, ""

	case inst.PendingProposal != nil:
		c := inst.PendingProposal
		userID, problemID, err := r.store.GetPendingConfirmation(st.targetID)
		if err != nil {
			if dataerr.IsNotFound(err) {
				return false, fmt.Sprintf("no pending proposal for message %s", st.targetID)
			}
			return false, "datastore error: " + err.Error()
		}
		if c.User != "" && userID != st.checkUserID {
			return false, fmt.Sprintf("pending proposal belongs to user %s (want %s)", userID, st.checkUserID)
		}
		if c.Problem != nil && problemID != *c.Problem {
			return false, fmt.Sprintf("pending proposal is for problem %d", problemID)
		}
		return true, ""

	case inst.NoPendingProposal != nil:
		exists, err := r.store.ExistsPendingConfirmation(st.targetID)
		if err != nil {
			return false, "datastore error: " + err.Error()
		}
		if exists {
			return false, fmt.Sprintf("a proposal is still pending for message %s", st.targetID)
		}
		return true, ""

	case inst.ProblemExists != nil, inst.NotProblemExists != nil:
		c, want := inst.ProblemExists, true
		if inst.NotProblemExists != nil {
			c, want = inst.NotProblemExists, false
		}
		_, err := r.store.GetProblemByID(c.ID)
		exists := err == nil
		if err != nil && !dataerr.IsNotFound(err) {
			return false, "datastore error: " + err.Error()
		}
		if exists != want {
			return false, fmt.Sprintf("problem %d exists: %t", c.ID, exists)
		}
		return true, ""
	}
	return false, "unsupported check"
}
