package script

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/JorgeIba/Hurion/app/dispatcher"
)

const (
	targetLastCommand    = "last_command"
	targetLastBotMessage = "last_bot_message"
	targetLastModal      = "last_modal"

	maxScriptLineBytes = 1 << 20
)

var (
	refNamePattern   = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	rawMessageTarget = regexp.MustCompile(`^mock_msg_(\d+)$`)
)

// step is one executable script line with everything that depends on earlier lines already resolved.
type step struct {
	line int
	raw  string
	inst ScriptInstruction

	executorID   string // command/reaction executor (translated); setup_roles user
	executorName string
	channelID    string // command/reaction channel; expect channel filter (translated)
	command      string // command text after alias translation
	msgID        string // ID given to a command message
	targetID     string // message an action/expect/check refers to
	checkUserID  string // resolved user of a check
}

// loadScript reads and validates the whole script. Nothing is executed.
func (r *Runner) loadScript(path string) ([]*step, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, &InvalidScriptError{Path: path, Msg: fmt.Sprintf("failed to open script file: %v", err)}
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), maxScriptLineBytes)

	p := &planner{
		r:          r,
		users:      NewUserRegistry(),
		channels:   NewChannelRegistry(),
		refs:       make(map[string]string),
		msgChannel: make(map[string]string),
	}

	var steps []*step
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue // Skip empty lines and comments
		}

		inst, err := r.decodeInstruction(line)
		if err != nil {
			return nil, &InvalidScriptError{Path: path, Line: lineNumber, Msg: fmt.Sprintf("failed to parse JSON: %v. Line: %s", err, line)}
		}

		st := &step{line: lineNumber, raw: line, inst: inst}
		if msg := p.plan(st); msg != "" {
			return nil, &InvalidScriptError{Path: path, Line: lineNumber, Msg: msg}
		}
		steps = append(steps, st)
	}
	if err := scanner.Err(); err != nil {
		return nil, &InvalidScriptError{Path: path, Msg: fmt.Sprintf("error reading script file: %v", err)}
	}
	return steps, nil
}

// decodeInstruction is strict in mock mode (unknown fields and trailing content are errors)
// and lenient otherwise so that existing online scripts keep working.
func (r *Runner) decodeInstruction(line string) (ScriptInstruction, error) {
	var inst ScriptInstruction
	if !r.mock {
		return inst, json.Unmarshal([]byte(line), &inst)
	}

	dec := json.NewDecoder(strings.NewReader(line))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&inst); err != nil {
		return inst, err
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		if err == nil {
			return inst, errors.New("unexpected content after the JSON object")
		}
		return inst, fmt.Errorf("unexpected content after the JSON object: %w", err)
	}
	return inst, nil
}

// planner walks the script once, tracking the state earlier lines establish.
type planner struct {
	r          *Runner
	users      *UserRegistry
	channels   *ChannelRegistry
	refs       map[string]string // ref -> message ID
	msgChannel map[string]string // message ID -> channel the command ran in
	issued     int               // message IDs handed out so far
	lastCmdID  string
	sawAction  bool
}

// plan validates st and fills its resolved fields. It returns "" or a description of the problem.
func (p *planner) plan(st *step) string {
	inst := &st.inst
	mock := p.r.mock

	switch inst.Type {
	case InstructionTypeReaction, InstructionTypeExpect, InstructionTypeCheck:
		if !mock {
			return fmt.Sprintf("%s is only supported in Mock Script Mode", inst.Type)
		}
	}
	if inst.Ref != "" && !mock {
		return "'ref' is only supported in Mock Script Mode"
	}
	if inst.Ref != "" && inst.Type != InstructionTypeCommand {
		return fmt.Sprintf("'ref' is only valid on command steps, not on %s", inst.Type)
	}

	switch inst.Type {
	case InstructionTypeSetupAlias:
		if strings.TrimSpace(inst.Alias) == "" || strings.TrimSpace(inst.UserID) == "" {
			return "validation failed: setup_alias requires non-empty 'alias' and 'user_id'"
		}
		p.users.Register(inst.Alias, inst.UserID)

	case InstructionTypeSetupRoles:
		if strings.TrimSpace(inst.UserID) == "" {
			return "validation failed: setup_roles requires non-empty 'user_id'"
		}
		if _, ok := p.r.provider.(MockRoleSetter); !ok {
			return "validation failed: setup_roles is only supported in Mock Script Mode (provider does not support mock roles)"
		}
		st.executorID = p.users.TranslateExecutor(inst.UserID)

	case InstructionTypeSetupChannel:
		if strings.TrimSpace(inst.Alias) == "" || strings.TrimSpace(inst.ChannelID) == "" {
			return "validation failed: setup_channel requires non-empty 'alias' and 'channel_id'"
		}
		p.channels.Register(inst.Alias, inst.ChannelID)

	case InstructionTypeCommand:
		return p.planCommand(st)

	case InstructionTypeReaction:
		return p.planReaction(st)

	case InstructionTypeExpect:
		return p.planExpect(st)

	case InstructionTypeCheck:
		return p.planCheck(st)

	default:
		return fmt.Sprintf("unknown instruction type %q", inst.Type)
	}
	return ""
}

// resolveExecutor translates the executor alias and finds the display name.
func (p *planner) resolveExecutor(st *step) string {
	inst := &st.inst
	if strings.TrimSpace(inst.ExecutorID) == "" {
		return fmt.Sprintf("validation failed: %s instruction requires a non-empty 'executor_id'", inst.Type)
	}
	st.executorID = p.users.TranslateExecutor(inst.ExecutorID)
	st.executorName = inst.ExecutorName
	if st.executorName == "" {
		name, ok := p.users.GetNameByID(st.executorID)
		if !ok {
			return fmt.Sprintf("executor ID '%s' is not registered as an alias and 'executor_name' is missing", st.executorID)
		}
		st.executorName = name
	}
	return ""
}

func (p *planner) resolveChannel(raw string) (string, string) {
	channel := p.channels.TranslateChannel(raw)
	if p.r.mock && strings.HasPrefix(channel, "#") {
		return "", fmt.Sprintf("channel alias %q is not registered (use setup_channel before it)", raw)
	}
	return channel, ""
}

func (p *planner) planCommand(st *step) string {
	inst := &st.inst
	if strings.TrimSpace(inst.ExecutorID) == "" {
		return "validation failed: command instruction requires a non-empty 'executor_id'"
	}
	if p.r.mock && strings.TrimSpace(inst.Command) == "" {
		return "validation failed: command instruction requires a non-empty 'command'"
	}

	st.command = p.channels.TranslateCommand(p.users.TranslateCommand(inst.Command))
	channel, msg := p.resolveChannel(inst.ChannelID)
	if msg != "" {
		return msg
	}
	st.channelID = channel
	if msg := p.resolveExecutor(st); msg != "" {
		return msg
	}

	p.issued++
	st.msgID = fmt.Sprintf("mock_msg_%d", p.issued)
	p.msgChannel[st.msgID] = st.channelID
	p.lastCmdID = st.msgID
	p.sawAction = true

	if inst.Ref != "" {
		if msg := p.validateRef(inst.Ref); msg != "" {
			return msg
		}
		p.refs[inst.Ref] = st.msgID
	}
	return ""
}

func (p *planner) validateRef(ref string) string {
	switch {
	case !refNamePattern.MatchString(ref):
		return fmt.Sprintf("invalid ref %q: use only letters, digits, '_' and '-'", ref)
	case ref == targetLastCommand || ref == targetLastBotMessage || ref == targetLastModal:
		return fmt.Sprintf("ref %q is a reserved target keyword", ref)
	case rawMessageTarget.MatchString(ref):
		return fmt.Sprintf("ref %q looks like a raw message ID; choose another name", ref)
	}
	if _, exists := p.refs[ref]; exists {
		return fmt.Sprintf("duplicate ref %q", ref)
	}
	return ""
}

func (p *planner) planReaction(st *step) string {
	inst := &st.inst
	if strings.TrimSpace(inst.Emoji) == "" {
		return "validation failed: reaction instruction requires a non-empty 'emoji'"
	}
	if msg := p.resolveExecutor(st); msg != "" {
		return msg
	}
	target, msg := p.resolveTarget(inst.Target)
	if msg != "" {
		return msg
	}
	st.targetID = target

	if strings.TrimSpace(inst.ChannelID) != "" {
		channel, msg := p.resolveChannel(inst.ChannelID)
		if msg != "" {
			return msg
		}
		st.channelID = channel
	} else {
		st.channelID = p.msgChannel[target]
	}
	p.sawAction = true
	return ""
}

// resolveTarget maps a target (ref, last_command or raw mock_msg_N) to a message ID issued by an earlier command.
func (p *planner) resolveTarget(target string) (string, string) {
	target = strings.TrimSpace(target)
	switch target {
	case "":
		return "", "'target' is required (a ref, last_command or mock_msg_N)"
	case targetLastBotMessage, targetLastModal:
		return "", fmt.Sprintf("target %q is not supported yet: it needs the fake Discord client (issue #141, PR 2/3)", target)
	case targetLastCommand:
		if p.lastCmdID == "" {
			return "", "target \"last_command\" used before any command step"
		}
		return p.lastCmdID, ""
	}
	if id, ok := p.refs[target]; ok {
		return id, ""
	}
	if m := rawMessageTarget.FindStringSubmatch(target); m != nil {
		n, err := strconv.Atoi(m[1])
		if err == nil && n >= 1 && n <= p.issued {
			return target, ""
		}
		return "", fmt.Sprintf("target %q refers to a message that has not been issued yet", target)
	}
	return "", fmt.Sprintf("unknown target %q: define it with \"ref\" on an earlier command step", target)
}

func (p *planner) planExpect(st *step) string {
	inst := &st.inst
	if !p.sawAction {
		return "expect needs an earlier command or reaction step whose output it can check"
	}
	if inst.Kind != "" && !slices.Contains(dispatcher.EventKinds(), inst.Kind) {
		return fmt.Sprintf("unknown kind %q (valid: %s)", inst.Kind, strings.Join(dispatcher.EventKinds(), ", "))
	}
	if inst.Target != "" {
		id, msg := p.resolveTarget(inst.Target)
		if msg != "" {
			return msg
		}
		st.targetID = id
	}
	if strings.TrimSpace(inst.ChannelID) != "" {
		channel, msg := p.resolveChannel(inst.ChannelID)
		if msg != "" {
			return msg
		}
		st.channelID = channel
	}
	if slices.Contains(inst.Contains, "") || slices.Contains(inst.NotContains, "") {
		return "'contains' and 'not_contains' must not contain empty strings"
	}
	if inst.Count != nil && *inst.Count < 1 {
		return "'count' must be at least 1 (use \"none\": true to expect no output)"
	}

	hasMatcher := len(inst.Contains) > 0 || len(inst.NotContains) > 0 || inst.Count != nil ||
		len(inst.Reactions) > 0 || len(inst.Removed) > 0
	hasFilter := inst.Kind != "" || inst.Target != "" || strings.TrimSpace(inst.ChannelID) != ""
	switch {
	case inst.None && hasMatcher:
		return "expect with \"none\": true cannot be combined with contains, not_contains, count, reactions or removed"
	case !inst.None && !hasMatcher && !hasFilter:
		return "expect needs at least one of none, kind, target, channel_id, contains, not_contains, count, reactions or removed"
	}
	return ""
}

func (p *planner) planCheck(st *step) string {
	inst := &st.inst
	blocks := 0
	for _, present := range []bool{
		inst.Solved != nil, inst.NotSolved != nil, inst.PendingProposal != nil,
		inst.NoPendingProposal != nil, inst.ProblemExists != nil, inst.NotProblemExists != nil,
	} {
		if present {
			blocks++
		}
	}
	if blocks != 1 {
		return fmt.Sprintf("check needs exactly one of solved, not_solved, pending_proposal, no_pending_proposal, problem_exists, not_problem_exists (found %d)", blocks)
	}

	switch {
	case inst.Solved != nil:
		return p.planUserProblem(st, inst.Solved)
	case inst.NotSolved != nil:
		return p.planUserProblem(st, inst.NotSolved)
	case inst.PendingProposal != nil:
		return p.planProposal(st, inst.PendingProposal)
	case inst.NoPendingProposal != nil:
		return p.planProposal(st, inst.NoPendingProposal)
	case inst.ProblemExists != nil:
		return validateProblemID(inst.ProblemExists.ID)
	default:
		return validateProblemID(inst.NotProblemExists.ID)
	}
}

func validateProblemID(id int64) string {
	if id < 1 {
		return "check 'id' must be a positive problem ID"
	}
	return ""
}

func (p *planner) resolveCheckUser(alias string) (string, string) {
	id, ok := p.users.aliases[alias]
	if !ok {
		return "", fmt.Sprintf("check user %q is not a registered alias (use setup_alias before it)", alias)
	}
	return id, ""
}

func (p *planner) planUserProblem(st *step, c *UserProblemCheck) string {
	id, msg := p.resolveCheckUser(c.User)
	if msg != "" {
		return msg
	}
	st.checkUserID = id
	if c.Problem < 1 {
		return "check 'problem' must be a positive problem ID"
	}
	return ""
}

func (p *planner) planProposal(st *step, c *ProposalCheck) string {
	id, msg := p.resolveTarget(c.Target)
	if msg != "" {
		return msg
	}
	st.targetID = id
	if c.User != "" {
		userID, msg := p.resolveCheckUser(c.User)
		if msg != "" {
			return msg
		}
		st.checkUserID = userID
	}
	if c.Problem != nil && *c.Problem < 1 {
		return "check 'problem' must be a positive problem ID"
	}
	return ""
}

// describe renders the step as one human-readable line (without the "[line N]" prefix).
func (st *step) describe() string {
	inst := st.inst
	switch inst.Type {
	case InstructionTypeSetupAlias:
		return fmt.Sprintf("setup_alias %s = %s", inst.Alias, inst.UserID)
	case InstructionTypeSetupRoles:
		return fmt.Sprintf("setup_roles %s roles=%v", inst.UserID, inst.Roles)
	case InstructionTypeSetupChannel:
		return fmt.Sprintf("setup_channel #%s = %s", inst.Alias, inst.ChannelID)
	case InstructionTypeCommand:
		ref := st.msgID
		if inst.Ref != "" {
			ref = "ref " + inst.Ref + " = " + st.msgID
		}
		return fmt.Sprintf("command %q by %s in %s (%s)", inst.Command, inst.ExecutorID, st.channelOrNone(), ref)
	case InstructionTypeReaction:
		return fmt.Sprintf("reaction %s by %s on %s (%s)", inst.Emoji, inst.ExecutorID, inst.Target, st.targetID)
	case InstructionTypeExpect:
		return "expect " + st.describeExpect()
	case InstructionTypeCheck:
		return "check " + st.describeCheck()
	}
	return inst.Type
}

func (st *step) channelOrNone() string {
	if st.inst.ChannelID == "" {
		return "(no channel)"
	}
	return st.inst.ChannelID
}

func (st *step) describeExpect() string {
	inst := st.inst
	var parts []string
	if inst.None {
		parts = append(parts, "none")
	}
	if inst.Kind != "" {
		parts = append(parts, "kind="+inst.Kind)
	}
	if inst.Target != "" {
		parts = append(parts, fmt.Sprintf("target=%s(%s)", inst.Target, st.targetID))
	}
	if inst.ChannelID != "" {
		parts = append(parts, "channel_id="+inst.ChannelID)
	}
	if inst.Count != nil {
		parts = append(parts, "count="+strconv.Itoa(*inst.Count))
	}
	if len(inst.Contains) > 0 {
		parts = append(parts, fmt.Sprintf("contains=%q", []string(inst.Contains)))
	}
	if len(inst.NotContains) > 0 {
		parts = append(parts, fmt.Sprintf("not_contains=%q", []string(inst.NotContains)))
	}
	if len(inst.Reactions) > 0 {
		parts = append(parts, fmt.Sprintf("reactions=%v", inst.Reactions))
	}
	if len(inst.Removed) > 0 {
		parts = append(parts, fmt.Sprintf("removed=%v", inst.Removed))
	}
	return strings.Join(parts, " ")
}

func (st *step) describeCheck() string {
	inst := st.inst
	switch {
	case inst.Solved != nil:
		return fmt.Sprintf("solved user=%s problem=%d", inst.Solved.User, inst.Solved.Problem)
	case inst.NotSolved != nil:
		return fmt.Sprintf("not_solved user=%s problem=%d", inst.NotSolved.User, inst.NotSolved.Problem)
	case inst.PendingProposal != nil:
		return "pending_proposal " + describeProposal(inst.PendingProposal, st.targetID)
	case inst.NoPendingProposal != nil:
		return "no_pending_proposal " + describeProposal(inst.NoPendingProposal, st.targetID)
	case inst.ProblemExists != nil:
		return fmt.Sprintf("problem_exists id=%d", inst.ProblemExists.ID)
	case inst.NotProblemExists != nil:
		return fmt.Sprintf("not_problem_exists id=%d", inst.NotProblemExists.ID)
	}
	return ""
}

func describeProposal(c *ProposalCheck, targetID string) string {
	s := fmt.Sprintf("target=%s(%s)", c.Target, targetID)
	if c.User != "" {
		s += " user=" + c.User
	}
	if c.Problem != nil {
		s += fmt.Sprintf(" problem=%d", *c.Problem)
	}
	return s
}
