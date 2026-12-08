package judgeerr

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestUnavailableErrorUnwraps(t *testing.T) {
	t.Parallel()

	err := error(NewUnavailableError("request cancelled", context.DeadlineExceeded))

	assert.ErrorIs(t, err, context.DeadlineExceeded)
	_, ok := errors.AsType[*UnavailableError](err)
	assert.True(t, ok)
}
