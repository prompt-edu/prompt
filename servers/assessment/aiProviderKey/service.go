package aiProviderKey

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/prompt-edu/prompt-sdk/ai"
	"github.com/prompt-edu/prompt/servers/assessment/aiProviderKey/aiProviderKeyDTO"
	db "github.com/prompt-edu/prompt/servers/assessment/db/sqlc"
)

const keySuffixLength = 4

type AIProviderKeyService struct {
	queries db.Queries
	box     *Box
}

func NewAIProviderKeyService(queries db.Queries, box *Box) *AIProviderKeyService {
	return &AIProviderKeyService{queries: queries, box: box}
}

func (s *AIProviderKeyService) GetStatus(ctx context.Context, coursePhaseID uuid.UUID) (aiProviderKeyDTO.ProviderKeyStatus, error) {
	status, err := s.queries.GetAIProviderKeyStatus(ctx, coursePhaseID)
	if errors.Is(err, pgx.ErrNoRows) {
		return aiProviderKeyDTO.ProviderKeyStatus{Configured: false}, nil
	}
	if err != nil {
		return aiProviderKeyDTO.ProviderKeyStatus{}, fmt.Errorf("failed to read the provider key status of course phase %s: %w", coursePhaseID, err)
	}
	return aiProviderKeyDTO.ProviderKeyStatus{
		Configured: true,
		KeySuffix:  status.KeySuffix,
		SetBy:      status.SetBy,
		SetAt:      &status.SetAt.Time,
	}, nil
}

// SetKey seals and stores the key, replacing the phase's previous one. The key is checked against
// the AI server's rule, so a key the AI server would refuse is never stored.
func (s *AIProviderKeyService) SetKey(ctx context.Context, coursePhaseID uuid.UUID, providerKey, setBy string) (aiProviderKeyDTO.ProviderKeyStatus, error) {
	providerKey = strings.TrimSpace(providerKey)
	if !ai.ValidProviderKey(providerKey) {
		return aiProviderKeyDTO.ProviderKeyStatus{}, ai.ErrInvalidProviderKey
	}
	sealed, err := s.box.Seal(coursePhaseID, providerKey)
	if err != nil {
		return aiProviderKeyDTO.ProviderKeyStatus{}, fmt.Errorf("failed to seal the provider key of course phase %s: %w", coursePhaseID, err)
	}
	stored, err := s.queries.UpsertAIProviderKey(ctx, db.UpsertAIProviderKeyParams{
		CoursePhaseID: coursePhaseID,
		EncryptedKey:  sealed,
		KeySuffix:     providerKey[len(providerKey)-keySuffixLength:],
		SetBy:         setBy,
	})
	if err != nil {
		return aiProviderKeyDTO.ProviderKeyStatus{}, fmt.Errorf("failed to store the provider key of course phase %s: %w", coursePhaseID, err)
	}
	return aiProviderKeyDTO.ProviderKeyStatus{
		Configured: true,
		KeySuffix:  stored.KeySuffix,
		SetBy:      stored.SetBy,
		SetAt:      &stored.SetAt.Time,
	}, nil
}

// DeleteKey is idempotent: removing a key that is not set succeeds.
func (s *AIProviderKeyService) DeleteKey(ctx context.Context, coursePhaseID uuid.UUID) error {
	if err := s.queries.DeleteAIProviderKey(ctx, coursePhaseID); err != nil {
		return fmt.Errorf("failed to delete the provider key of course phase %s: %w", coursePhaseID, err)
	}
	return nil
}
