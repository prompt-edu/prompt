package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	sdk "github.com/prompt-edu/prompt-sdk/keycloakTokenVerifier"
	"github.com/prompt-edu/prompt/servers/core/privacy/privacyDTO"
)

var ErrDeletionRequestNotRetryable = errors.New("deletion request not found, not failed, or created before failed deletions could be retried")

func (s *PrivacyService) PrepareDeletionRetry(ctx context.Context, requestID uuid.UUID) (Deletion, error) {
	tx, err := s.conn.Begin(ctx)
	if err != nil {
		return Deletion{}, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	txQueries := s.queries.WithTx(tx)

	record, err := txQueries.RestartFailedDeletionRequest(ctx, requestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Deletion{}, ErrDeletionRequestNotRetryable
	}
	if err != nil {
		return Deletion{}, fmt.Errorf("failed to restart deletion request: %w", err)
	}

	var subject sdk.SubjectIdentifiers
	if err := json.Unmarshal(record.SubjectIdentifiers, &subject); err != nil {
		return Deletion{}, fmt.Errorf("failed to parse stored subject identifiers: %w", err)
	}

	retriedSubrequests, err := txQueries.ResetFailedDeletionSubrequests(ctx, requestID)
	if err != nil {
		return Deletion{}, fmt.Errorf("failed to reset failed subrequests: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return Deletion{}, fmt.Errorf("failed to commit transaction: %w", err)
	}

	state := Deletion{
		Record:            privacyDTO.GetPrivacyDeletionRequestDTOFromDBModel(record),
		Subject:           subject,
		ExternalDeletions: make([]ServiceDeletionRequest, 0, len(retriedSubrequests)),
	}
	// The first run already sent the confirmation mail, so a retry never mails the requester again.
	state.Record.RecipientEmail = ""
	for _, sub := range retriedSubrequests {
		retry := pendingServiceDeletionRequest(sub)
		if sub.SourceName == coreDeletionSource {
			state.CoreDeletion = &retry
			continue
		}
		state.ExternalDeletions = append(state.ExternalDeletions, retry)
	}
	return state, nil
}
