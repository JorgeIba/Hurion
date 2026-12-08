package bot

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildGeneralHelpMessageIsDeterministic(t *testing.T) {
	t.Parallel()

	first := buildGeneralHelpMessage()
	for range 50 {
		assert.Equal(t, first, buildGeneralHelpMessage())
	}
}

func TestBuildGeneralHelpMessageFollowsCommandOrder(t *testing.T) {
	t.Parallel()

	keys := make([]Command, 0, len(Commands))
	for cmd := range Commands {
		keys = append(keys, cmd)
	}
	slices.Sort(keys)

	// The "General Commands" field lists every RoleAll command, in Command order.
	var want []string
	for _, key := range keys {
		if Commands[key].UserRoles.Contains(RoleAll) {
			want = append(want, "• `"+Commands[key].Cmd+"` - "+Commands[key].Description)
		}
	}
	require.NotEmpty(t, want)

	embed := buildGeneralHelpMessage()
	require.NotEmpty(t, embed.Fields)
	assert.Equal(t, "🌐 General Commands", embed.Fields[0].Name)
	assert.Equal(t, strings.Join(want, "\n"), embed.Fields[0].Value)
}
