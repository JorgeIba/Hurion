package bot

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBuildGeneralHelpMessageIsDeterministic(t *testing.T) {
	t.Parallel()

	first := buildGeneralHelpMessage()
	for range 50 {
		assert.Equal(t, first, buildGeneralHelpMessage())
	}
}
