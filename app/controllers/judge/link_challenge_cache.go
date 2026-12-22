package judge

import (
	"time"

	"github.com/JorgeIba/Hurion/app/services"
	"github.com/JorgeIba/Hurion/app/services/service_model"
	"github.com/maypok86/otter/v2"
)

const (
	linkChallengeCapacity = 500
	challengeCacheGrace   = time.Minute
	linkChallengeCacheTTL = services.LinkChallengeTTL + challengeCacheGrace
)

type linkChallengeKey struct {
	guildID string
	userID  string
	judge   service_model.JudgeCode
}

type linkChallengeCache struct {
	cache *otter.Cache[linkChallengeKey, services.LinkChallenge]
}

func newLinkChallengeCache(clock otter.Clock) *linkChallengeCache {
	return &linkChallengeCache{cache: otter.Must(&otter.Options[linkChallengeKey, services.LinkChallenge]{
		MaximumSize:      linkChallengeCapacity,
		ExpiryCalculator: otter.ExpiryWriting[linkChallengeKey, services.LinkChallenge](linkChallengeCacheTTL),
		Clock:            clock,
	})}
}

func (c *linkChallengeCache) store(key linkChallengeKey, challenge services.LinkChallenge) {
	c.cache.Set(key, challenge)
}

func (c *linkChallengeCache) load(key linkChallengeKey) (services.LinkChallenge, bool) {
	return c.cache.GetIfPresent(key)
}

func (c *linkChallengeCache) invalidate(key linkChallengeKey) {
	c.cache.Invalidate(key)
}
