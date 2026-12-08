package bootstrap

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestResolveConfigPath(t *testing.T) {
	t.Parallel()

	env := func(value string) func(string) string {
		return func(key string) string {
			if key == ConfigPathEnv {
				return value
			}
			return ""
		}
	}

	tests := []struct {
		name   string
		flag   string
		getenv func(string) string
		want   string
	}{
		{name: "flag wins over env", flag: "flag.yaml", getenv: env("env.yaml"), want: "flag.yaml"},
		{name: "env used without flag", flag: "", getenv: env("env.yaml"), want: "env.yaml"},
		{name: "default when both empty", flag: "", getenv: env(""), want: DefaultConfigPath},
		{name: "blank values are ignored", flag: "  ", getenv: env("  "), want: DefaultConfigPath},
		{name: "nil getenv falls back to default", flag: "", getenv: nil, want: DefaultConfigPath},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, ResolveConfigPath(tt.flag, tt.getenv))
		})
	}
}
