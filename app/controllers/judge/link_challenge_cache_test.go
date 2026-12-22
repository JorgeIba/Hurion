package judge

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/JorgeIba/Hurion/app/services"
	"github.com/JorgeIba/Hurion/app/services/service_model"
	"github.com/stretchr/testify/assert"
)

type fakeClock struct {
	now atomic.Int64
}

func (c *fakeClock) NowNano() int64                      { return c.now.Load() }
func (c *fakeClock) Tick(time.Duration) <-chan time.Time { return nil }

func TestLinkChallengeExpiresAfterTTL(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name        string
		after       time.Duration
		wantPresent bool
	}{
		{name: "still available after the service TTL so the service decides expiry", after: services.LinkChallengeTTL, wantPresent: true},
		{name: "available just before the cache TTL", after: linkChallengeCacheTTL - time.Nanosecond, wantPresent: true},
		{name: "unavailable at the cache TTL", after: linkChallengeCacheTTL},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			clock := &fakeClock{}
			clock.now.Store(time.Now().UnixNano())
			cache := newLinkChallengeCache(clock)
			key := linkChallengeKey{guildID: "guild", userID: "member", judge: service_model.JudgeCodeforces}
			challenge := services.LinkChallenge{UserID: "member", Handle: "tourist"}
			cache.store(key, challenge)

			clock.now.Add(int64(test.after))

			got, found := cache.load(key)
			assert.Equal(t, test.wantPresent, found)
			if found {
				assert.Equal(t, challenge, got)
			}
		})
	}
}

func TestLinkChallengeKeysDoNotCollide(t *testing.T) {
	t.Parallel()
	stored := linkChallengeKey{guildID: "guild", userID: "member", judge: service_model.JudgeCodeforces}
	for _, test := range []struct {
		name string
		key  linkChallengeKey
	}{
		{name: "other guild", key: linkChallengeKey{guildID: "other", userID: "member", judge: service_model.JudgeCodeforces}},
		{name: "other member", key: linkChallengeKey{guildID: "guild", userID: "other", judge: service_model.JudgeCodeforces}},
		{name: "other judge", key: linkChallengeKey{guildID: "guild", userID: "member", judge: "atcoder"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			cache := newLinkChallengeCache(nil)
			challenge := services.LinkChallenge{UserID: "member", Handle: "tourist"}
			cache.store(stored, challenge)

			_, found := cache.load(test.key)
			assert.False(t, found)
			got, found := cache.load(stored)
			assert.True(t, found)
			assert.Equal(t, challenge, got)
		})
	}
}
