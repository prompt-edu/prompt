// Package aiGateway is the assessment server's side of the AI server: the client, the model the
// phase uses and the phase's Logos key. A nil *Gateway means the assessment server has no AI.
package aiGateway

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	"github.com/prompt-edu/prompt-sdk/ai"
	"github.com/prompt-edu/prompt/servers/assessment/aiProviderKey"
	db "github.com/prompt-edu/prompt/servers/assessment/db/sqlc"
	log "github.com/sirupsen/logrus"
)

const (
	// ServiceName is the assessment server's name in the AI server's AI_SERVICE_KEYS and the prefix
	// of its features.
	ServiceName = "assessment"
	modelEnv    = "ASSESSMENT_AI_MODEL"
	// healthTTL keeps the config endpoint, which every page of the phase loads, from asking the AI
	// server on every request.
	healthTTL = 30 * time.Second
)

var ErrNoProviderKey = errors.New("the course phase has no Logos key")

type Gateway struct {
	client  *ai.Client
	model   string
	queries db.Queries
	box     *aiProviderKey.Box
	health  *healthCache
}

// NewFromEnv builds the gateway from AI_ENABLED, SERVER_AI_HOST, AI_SERVICE_KEY and
// ASSESSMENT_AI_MODEL. It returns nil, with a warning when AI is on, if any of them is missing.
func NewFromEnv(queries db.Queries, box *aiProviderKey.Box) *Gateway {
	client := ai.NewClientFromEnv(ServiceName)
	if client == nil {
		return nil
	}
	model := strings.TrimSpace(promptSDK.GetEnv(modelEnv, ""))
	if model == "" {
		log.Warnf("ai: AI_ENABLED is true, but %s is not set, so the assessment server has no AI", modelEnv)
		return nil
	}
	return New(client, model, queries, box)
}

func New(client *ai.Client, model string, queries db.Queries, box *aiProviderKey.Box) *Gateway {
	return &Gateway{
		client:  client,
		model:   model,
		queries: queries,
		box:     box,
		health:  &healthCache{ttl: healthTTL, check: client.Healthy, now: time.Now},
	}
}

func (g *Gateway) Client() *ai.Client { return g.client }

func (g *Gateway) Model() string { return g.model }

// Available reports whether the phase can use AI right now: it has a Logos key and the AI server
// answers healthy. Without both, the client hides every AI surface of the phase.
func (g *Gateway) Available(ctx context.Context, coursePhaseID uuid.UUID) bool {
	hasKey, err := g.queries.AIProviderKeyExists(ctx, coursePhaseID)
	if err != nil {
		log.WithError(err).WithField("coursePhaseID", coursePhaseID).Error("Failed to check the AI provider key")
		return false
	}
	return hasKey && g.health.healthy(ctx)
}

// ProviderKey opens the phase's Logos key for one call. The key never leaves the request that
// needs it.
func (g *Gateway) ProviderKey(ctx context.Context, coursePhaseID uuid.UUID) (string, error) {
	sealed, err := g.queries.GetSealedAIProviderKey(ctx, coursePhaseID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNoProviderKey
	}
	if err != nil {
		return "", fmt.Errorf("failed to read the Logos key of course phase %s: %w", coursePhaseID, err)
	}
	key, err := g.box.Open(coursePhaseID, sealed)
	if err != nil {
		return "", fmt.Errorf("failed to open the Logos key of course phase %s: %w", coursePhaseID, err)
	}
	return key, nil
}

// healthCache remembers the AI server's health for ttl, the answer of a failed check included.
type healthCache struct {
	ttl   time.Duration
	check func(context.Context) bool
	now   func() time.Time

	mu        sync.Mutex
	checkedAt time.Time
	result    bool
}

func (h *healthCache) healthy(ctx context.Context) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.checkedAt.IsZero() && h.now().Sub(h.checkedAt) < h.ttl {
		return h.result
	}
	h.result = h.check(ctx)
	h.checkedAt = h.now()
	return h.result
}
