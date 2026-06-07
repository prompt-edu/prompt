package service

import (
	"context"
	"fmt"
	"net/url"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	sdk "github.com/prompt-edu/prompt-sdk/keycloakTokenVerifier"
	sdkTypes "github.com/prompt-edu/prompt-sdk/promptTypes"
	authService "github.com/prompt-edu/prompt/servers/core/auth/service"
	"github.com/prompt-edu/prompt/servers/core/coursePhaseType"
	db "github.com/prompt-edu/prompt/servers/core/db/sqlc"
	"github.com/prompt-edu/prompt/servers/core/privacy/privacyDTO"
	coreutils "github.com/prompt-edu/prompt/servers/core/utils"
	log "github.com/sirupsen/logrus"
)

const DeletionRunTimeout = 30 * time.Minute

type ServiceDeletionRequest struct {
	APIURL     string
	Subrequest privacyDTO.PrivacyDeletionSubrequest
	Result     db.PrivacyDeletionSubrequestState
}

type Deletion struct {
	Record            privacyDTO.PrivacyDeletionRequest
	Subject           sdk.SubjectIdentifiers
	CoreDeletion      ServiceDeletionRequest
	ExternalDeletions []ServiceDeletionRequest
}

func PrepareDataDeletion(c *gin.Context, requestID uuid.UUID, note string) (Deletion, error) {
	auditorID, err := coreutils.GetUserUUIDFromContext(c)
	if err != nil {
		return Deletion{}, fmt.Errorf("failed to resolve auditor identity: %w", err)
	}

	coursePhaseTypes, err := coursePhaseType.GetAllCoursePhaseTypes(c)
	if err != nil {
		return Deletion{}, fmt.Errorf("failed to load course phase types: %w", err)
	}

	tx, err := PrivacyServiceSingleton.conn.Begin(c)
	if err != nil {
		return Deletion{}, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(c) }()
	txQueries := PrivacyServiceSingleton.queries.WithTx(tx)

	if err := txQueries.SetDeletionRequestAuditor(c, db.SetDeletionRequestAuditorParams{
		ID:           requestID,
		AuditorID:    auditorID.String(),
		AuditorName:  coreutils.GetUserNameFromContext(c),
		AuditorEmail: coreutils.GetUserEmailFromContext(c),
		AuditorNote:  note,
	}); err != nil {
		return Deletion{}, fmt.Errorf("failed to set auditor: %w", err)
	}

	record, err := txQueries.SetDeletionRequestState(c, db.SetDeletionRequestStateParams{
		ID:    requestID,
		State: db.PrivacyDeletionRequestStateInProgress,
	})
	if err != nil {
		return Deletion{}, fmt.Errorf("failed to set state: %w", err)
	}

	dto := privacyDTO.GetPrivacyDeletionRequestDTOFromDBModel(record)

	coreReq, err := insertDeletionSubrequest(c, txQueries, dto.ID, "Core", "")
	if err != nil {
		return Deletion{}, err
	}

	externalDeletions := make([]ServiceDeletionRequest, 0)
	for _, cpt := range coursePhaseTypes {
		if _, err := url.ParseRequestURI(cpt.BaseUrl); err != nil {
			continue
		}
		sub, err := insertDeletionSubrequest(c, txQueries, dto.ID, cpt.Name, cpt.BaseUrl+sdkTypes.PrivacyRouteDataDeletion)
		if err != nil {
			return Deletion{}, err
		}
		externalDeletions = append(externalDeletions, sub)
	}

	if err := tx.Commit(c); err != nil {
		return Deletion{}, fmt.Errorf("failed to commit transaction: %w", err)
	}

	subject, err := authService.AssembleSubjectIdentifiers(c, dto.UserID, dto.StudentID)
	if err != nil {
		return Deletion{}, fmt.Errorf("failed to assemble subject identifiers: %w", err)
	}

	return Deletion{
		Record:            dto,
		Subject:           subject,
		CoreDeletion:      coreReq,
		ExternalDeletions: externalDeletions,
	}, nil
}

func insertDeletionSubrequest(ctx context.Context, q *db.Queries, deletionRequestID uuid.UUID, sourceName string, apiURL string) (ServiceDeletionRequest, error) {
	sub, err := q.CreateNewDeletionSubrequest(ctx, db.CreateNewDeletionSubrequestParams{
		ID:                uuid.New(),
		DeletionRequestID: deletionRequestID,
		SourceName:        sourceName,
		State:             db.PrivacyDeletionSubrequestStatePending,
	})
	if err != nil {
		return ServiceDeletionRequest{}, fmt.Errorf("failed to create deletion subrequest: %w", err)
	}
	return ServiceDeletionRequest{
		APIURL:     apiURL,
		Subrequest: privacyDTO.GetPrivacyDeletionSubrequestDTOFromDBModel(sub),
		Result:     db.PrivacyDeletionSubrequestStatePending,
	}, nil
}

func RunDataDeletion(ctx context.Context, authHeader string, state Deletion) {
	var wg sync.WaitGroup
	var mu sync.Mutex

	wg.Go(func() {
		err := ExecuteCoreDeletion(ctx, state.Subject)
		persistSubrequestOutcome(context.WithoutCancel(ctx), state.CoreDeletion.Subrequest.ID, err)
		mu.Lock()
		state.CoreDeletion.Result = subrequestResultFromError(err)
		mu.Unlock()
	})

	for i := range state.ExternalDeletions {
		i := i
		wg.Go(func() {
			err := RequestDeletionFromCPM(ctx, state.ExternalDeletions[i].APIURL, state.Subject, authHeader)
			persistSubrequestOutcome(context.WithoutCancel(ctx), state.ExternalDeletions[i].Subrequest.ID, err)
			mu.Lock()
			state.ExternalDeletions[i].Result = subrequestResultFromError(err)
			mu.Unlock()
		})
	}

	wg.Wait()

	finalizeDeletionState(ctx, &state)
}

func subrequestResultFromError(err error) db.PrivacyDeletionSubrequestState {
	if err != nil {
		return db.PrivacyDeletionSubrequestStateFailed
	}
	return db.PrivacyDeletionSubrequestStateSucceeded
}

func persistSubrequestOutcome(ctx context.Context, subrequestID uuid.UUID, callErr error) {
	errMsg := ""
	if callErr != nil {
		errMsg = callErr.Error()
	}
	if _, err := PrivacyServiceSingleton.queries.SetDeletionSubrequestState(ctx, db.SetDeletionSubrequestStateParams{
		ID:           subrequestID,
		State:        subrequestResultFromError(callErr),
		ErrorMessage: errMsg,
	}); err != nil {
		log.WithError(err).Error("failed to persist deletion subrequest outcome")
	}
}

func finalizeDeletionState(ctx context.Context, state *Deletion) {
	statusCtx := context.WithoutCancel(ctx)
	succeeded := 0
	failed := 0

	count := func(r db.PrivacyDeletionSubrequestState) {
		switch r {
		case db.PrivacyDeletionSubrequestStateSucceeded:
			succeeded++
		case db.PrivacyDeletionSubrequestStateFailed:
			failed++
		}
	}
	count(state.CoreDeletion.Result)
	for _, sub := range state.ExternalDeletions {
		count(sub.Result)
	}

	total := 1 + len(state.ExternalDeletions)
	var finalState db.PrivacyDeletionRequestState
	switch {
	case succeeded == total:
		finalState = db.PrivacyDeletionRequestStateSucceeded
	case failed == total:
		finalState = db.PrivacyDeletionRequestStateFailed
	default:
		finalState = db.PrivacyDeletionRequestStatePartiallyFailed
	}

	if _, err := PrivacyServiceSingleton.queries.SetDeletionRequestState(statusCtx, db.SetDeletionRequestStateParams{
		ID:    state.Record.ID,
		State: finalState,
	}); err != nil {
		log.WithError(err).Error("failed to set deletion request final state")
	}
}
