package dispatcher

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/bwmarrin/discordgo"
	"github.com/stretchr/testify/assert"
)

func TestIsPermanentPublishError(t *testing.T) {
	t.Parallel()
	rest := func(code int) error {
		return &discordgo.RESTError{Response: &http.Response{StatusCode: code}}
	}
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "403 missing permission", err: rest(http.StatusForbidden), want: true},
		{name: "404 unknown message, wrapped", err: fmt.Errorf("edit: %w", rest(http.StatusNotFound)), want: true},
		{name: "429 rate limited", err: rest(http.StatusTooManyRequests), want: false},
		{name: "502 bad gateway", err: rest(http.StatusBadGateway), want: false},
		{name: "network error", err: errors.New("connection reset"), want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, IsPermanentPublishError(tt.err))
		})
	}
}
