package aiGateway

import (
	"context"
	"testing"
	"time"

	db "github.com/prompt-edu/prompt/servers/assessment/db/sqlc"
	"github.com/stretchr/testify/assert"
)

func TestHealthCacheAsksAgainOnlyAfterTheTTL(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	checks := 0
	answer := true
	cache := &healthCache{
		ttl:   30 * time.Second,
		check: func(context.Context) bool { checks++; return answer },
		now:   func() time.Time { return now },
	}

	assert.True(t, cache.healthy(context.Background()))
	answer = false
	now = now.Add(29 * time.Second)
	assert.True(t, cache.healthy(context.Background()), "a cached answer within the TTL")
	assert.Equal(t, 1, checks)

	now = now.Add(2 * time.Second)
	assert.False(t, cache.healthy(context.Background()), "a fresh answer after the TTL")
	assert.Equal(t, 2, checks)

	now = now.Add(time.Second)
	assert.False(t, cache.healthy(context.Background()), "a failed check is cached too")
	assert.Equal(t, 2, checks)
}

func TestNewFromEnvNeedsTheWholeConfiguration(t *testing.T) {
	t.Setenv("AI_ENABLED", "true")
	t.Setenv("SERVER_AI_HOST", "http://server-ai:8080")
	t.Setenv("AI_SERVICE_KEY", "service-key")

	t.Setenv(modelEnv, "")
	assert.Nil(t, NewFromEnv(db.Queries{}, nil), "no model")

	t.Setenv(modelEnv, "test-model")
	t.Setenv("AI_SERVICE_KEY", "")
	assert.Nil(t, NewFromEnv(db.Queries{}, nil), "no service key")

	t.Setenv("AI_SERVICE_KEY", "service-key")
	t.Setenv("AI_ENABLED", "false")
	assert.Nil(t, NewFromEnv(db.Queries{}, nil), "AI off")

	t.Setenv("AI_ENABLED", "true")
	gateway := NewFromEnv(db.Queries{}, nil)
	if assert.NotNil(t, gateway) {
		assert.Equal(t, "test-model", gateway.Model())
	}
}
