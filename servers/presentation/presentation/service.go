package presentation

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	db "github.com/prompt-edu/prompt/servers/presentation/db/sqlc"
	"github.com/prompt-edu/prompt/servers/presentation/storage"
	log "github.com/sirupsen/logrus"
)

const (
	targetModeIndividual = "individual"
	targetModeTeam       = "team"
	feedbackIndependent  = "independent"
	feedbackShared       = "shared"

	// How long a pending upload row survives before the reaper reclaims it. Deliberately
	// far longer than the presigned URL's own TTL, which only has to cover the PUT.
	materialReclaimAfter = 24 * time.Hour
)

type User struct {
	ID                    string
	Email                 string
	Name                  string
	CourseParticipationID uuid.UUID
	Staff                 bool
	CanRelease            bool
}

type Service struct {
	queries          *db.Queries
	conn             *pgxpool.Pool
	storage          storage.Adapter
	coreURL          string
	hub              *EventHub
	uploadTTLSeconds int
	downloadTTL      int
	maxUploadBytes   int64
	allowedTypes     []string
	now              func() time.Time
}

func NewService(
	queries *db.Queries,
	conn *pgxpool.Pool,
	storageAdapter storage.Adapter,
	coreURL string,
	uploadTTLSeconds int,
	downloadTTLSeconds int,
	maxUploadBytes int64,
	allowedTypes []string,
) *Service {
	return &Service{
		queries:          queries,
		conn:             conn,
		storage:          storageAdapter,
		coreURL:          strings.TrimRight(coreURL, "/"),
		hub:              NewEventHub(),
		uploadTTLSeconds: uploadTTLSeconds,
		downloadTTL:      downloadTTLSeconds,
		maxUploadBytes:   maxUploadBytes,
		allowedTypes:     allowedTypes,
		now:              time.Now,
	}
}

// An empty allow-list means unrestricted, matching core's file storage behaviour.
func (s *Service) ensureAllowedType(contentType string) error {
	if len(s.allowedTypes) == 0 {
		return nil
	}
	if slices.ContainsFunc(s.allowedTypes, func(allowed string) bool {
		return strings.EqualFold(mediaType(allowed), mediaType(contentType))
	}) {
		return nil
	}
	return apiError(415, "material_type_not_allowed",
		fmt.Sprintf("Material type %q is not allowed", contentType), nil)
}

func mediaType(value string) string {
	parsed, _, err := mime.ParseMediaType(strings.TrimSpace(value))
	if err != nil {
		return strings.TrimSpace(strings.Split(value, ";")[0])
	}
	return parsed
}

func (s *Service) configResponse(config db.CoursePhaseConfig) SettingsResponse {
	return SettingsResponse{
		CoursePhaseID:         config.CoursePhaseID,
		TargetMode:            config.TargetMode,
		FeedbackMode:          config.FeedbackMode,
		MaxUploadBytes:        s.maxUploadBytes,
		RequiredMaterialTypes: config.RequiredMaterialTypes,
	}
}

func categoryResponse(category db.FeedbackCategory) CategoryResponse {
	return CategoryResponse{
		ID:            category.ID,
		CoursePhaseID: category.CoursePhaseID,
		Name:          category.Name,
		Description:   category.Description,
		Position:      category.Position,
	}
}

func materialResponse(material db.PresentationMaterial) MaterialResponse {
	return MaterialResponse{
		ID:             material.ID,
		PresentationID: material.PresentationID,
		MaterialType:   material.MaterialType,
		FileName:       material.OriginalFilename,
		ContentType:    material.ContentType,
		SizeBytes:      material.SizeBytes,
		UploadedByName: material.UploaderName,
		UploadedAt:     material.CreatedAt.Time,
	}
}

// Read-only: a phase with no config row yet simply reports the defaults, rather than
// making every page load write one.
func (s *Service) GetConfig(ctx context.Context, coursePhaseID uuid.UUID) (SettingsResponse, error) {
	config, err := s.queries.GetCoursePhaseConfig(ctx, coursePhaseID)
	if errors.Is(err, pgx.ErrNoRows) {
		return SettingsResponse{
			CoursePhaseID:         coursePhaseID,
			TargetMode:            targetModeIndividual,
			FeedbackMode:          feedbackIndependent,
			MaxUploadBytes:        s.maxUploadBytes,
			RequiredMaterialTypes: defaultRequiredMaterialTypes,
		}, nil
	}
	if err != nil {
		return SettingsResponse{}, fmt.Errorf("get presentation config: %w", err)
	}
	return s.configResponse(config), nil
}

func (s *Service) UpdateConfig(ctx context.Context, coursePhaseID uuid.UUID, request UpdateSettingsRequest) (SettingsResponse, error) {
	current, err := s.queries.EnsureCoursePhaseConfig(ctx, coursePhaseID)
	if err != nil {
		return SettingsResponse{}, fmt.Errorf("ensure presentation config: %w", err)
	}
	requiredMaterialTypes, err := normalizeMaterialTypes(request.RequiredMaterialTypes)
	if err != nil {
		return SettingsResponse{}, err
	}
	modesChanged := current.TargetMode != request.TargetMode || current.FeedbackMode != request.FeedbackMode
	if !modesChanged && slices.Equal(current.RequiredMaterialTypes, requiredMaterialTypes) {
		return s.configResponse(current), nil
	}

	// Only the modes invalidate existing presentations. Asking for a different set of
	// uploads leaves every schedule assignment and evaluation intact, so it is never
	// gated behind a destructive reset.
	resetExistingData := request.ResetExistingData && modesChanged
	if modesChanged {
		presentationCount, countErr := s.queries.CountPresentationsByPhase(ctx, coursePhaseID)
		if countErr != nil {
			return SettingsResponse{}, fmt.Errorf("count presentations: %w", countErr)
		}
		feedbackCount, countErr := s.queries.CountFeedbackFormsByPhase(ctx, coursePhaseID)
		if countErr != nil {
			return SettingsResponse{}, fmt.Errorf("count feedback forms: %w", countErr)
		}
		if (presentationCount > 0 || feedbackCount > 0) && !resetExistingData {
			return SettingsResponse{}, apiError(
				409,
				"config_locked",
				"Changing target or feedback mode requires explicitly resetting existing presentation data",
				nil,
			)
		}
	}
	var storageKeys []string
	if resetExistingData {
		storageKeys, err = s.queries.ListMaterialStorageKeysByPhase(ctx, coursePhaseID)
		if err != nil {
			return SettingsResponse{}, fmt.Errorf("list materials during config reset: %w", err)
		}
	}

	tx, err := s.conn.Begin(ctx)
	if err != nil {
		return SettingsResponse{}, fmt.Errorf("begin config update: %w", err)
	}
	defer promptSDK.DeferDBRollback(tx, ctx)
	qtx := s.queries.WithTx(tx)
	if resetExistingData {
		if err := qtx.DeletePresentationsByPhase(ctx, coursePhaseID); err != nil {
			return SettingsResponse{}, fmt.Errorf("delete presentations during config reset: %w", err)
		}
		if err := qtx.DeletePresentationSlotsByPhase(ctx, coursePhaseID); err != nil {
			return SettingsResponse{}, fmt.Errorf("delete slots during config reset: %w", err)
		}
	}
	config, err := qtx.UpdateCoursePhaseConfig(ctx, db.UpdateCoursePhaseConfigParams{
		CoursePhaseID:         coursePhaseID,
		TargetMode:            request.TargetMode,
		FeedbackMode:          request.FeedbackMode,
		RequiredMaterialTypes: requiredMaterialTypes,
	})
	if err != nil {
		return SettingsResponse{}, fmt.Errorf("update presentation config: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return SettingsResponse{}, fmt.Errorf("commit presentation config: %w", err)
	}
	for _, storageKey := range storageKeys {
		if err := s.storage.Delete(ctx, storageKey); err != nil {
			log.WithError(err).WithField("storageKey", storageKey).Warn("Failed to delete material object during presentation config reset")
		}
	}
	return s.configResponse(config), nil
}

func (s *Service) ListCategories(ctx context.Context, coursePhaseID uuid.UUID) ([]CategoryResponse, error) {
	categories, err := s.queries.ListFeedbackCategories(ctx, coursePhaseID)
	if err != nil {
		return nil, fmt.Errorf("list feedback categories: %w", err)
	}
	result := make([]CategoryResponse, 0, len(categories))
	for _, category := range categories {
		result = append(result, categoryResponse(category))
	}
	return result, nil
}

func (s *Service) CreateCategory(
	ctx context.Context,
	coursePhaseID uuid.UUID,
	request CategoryRequest,
	resetExistingData bool,
) (CategoryResponse, error) {
	if strings.TrimSpace(request.Name) == "" {
		return CategoryResponse{}, apiError(400, "invalid_category", "Category name must not be empty", nil)
	}
	if _, err := s.queries.EnsureCoursePhaseConfig(ctx, coursePhaseID); err != nil {
		return CategoryResponse{}, fmt.Errorf("ensure presentation config: %w", err)
	}
	var category db.FeedbackCategory
	err := s.withCategoryMutation(ctx, coursePhaseID, resetExistingData, func(queries *db.Queries) error {
		var mutationErr error
		category, mutationErr = queries.CreateFeedbackCategory(ctx, db.CreateFeedbackCategoryParams{
			CoursePhaseID: coursePhaseID,
			Name:          strings.TrimSpace(request.Name),
			Description:   strings.TrimSpace(request.Description),
			Position:      request.Position,
		})
		return mutationErr
	})
	if err != nil {
		return CategoryResponse{}, fmt.Errorf("create feedback category: %w", categoryConflict(err))
	}
	return categoryResponse(category), nil
}

// Reordering and renaming both collide with the per-phase unique constraints, which
// callers can resolve; without this they surface as an unexplained 500.
func categoryConflict(err error) error {
	return conflictOnUniqueViolation(err, map[string]*APIError{
		"feedback_category_phase_position_key": apiError(409, "category_position_taken",
			"Another feedback category already uses this position", nil),
		"feedback_category_phase_name_key": apiError(409, "category_name_taken",
			"Another feedback category already uses this name", nil),
	})
}

func (s *Service) UpdateCategory(
	ctx context.Context,
	coursePhaseID, categoryID uuid.UUID,
	request CategoryRequest,
	resetExistingData bool,
) (CategoryResponse, error) {
	if strings.TrimSpace(request.Name) == "" {
		return CategoryResponse{}, apiError(400, "invalid_category", "Category name must not be empty", nil)
	}
	var category db.FeedbackCategory
	err := s.withCategoryMutation(ctx, coursePhaseID, resetExistingData, func(queries *db.Queries) error {
		var mutationErr error
		category, mutationErr = queries.UpdateFeedbackCategory(ctx, db.UpdateFeedbackCategoryParams{
			ID:            categoryID,
			CoursePhaseID: coursePhaseID,
			Name:          strings.TrimSpace(request.Name),
			Description:   strings.TrimSpace(request.Description),
			Position:      request.Position,
		})
		return mutationErr
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return CategoryResponse{}, apiError(404, "category_not_found", "Feedback category not found", err)
	}
	if err != nil {
		return CategoryResponse{}, fmt.Errorf("update feedback category: %w", categoryConflict(err))
	}
	return categoryResponse(category), nil
}

func (s *Service) DeleteCategory(
	ctx context.Context,
	coursePhaseID, categoryID uuid.UUID,
	resetExistingData bool,
) error {
	// The 404 has to come out of the closure: reporting it afterwards would let the
	// reset that withCategoryMutation performs commit for a category that never existed.
	return s.withCategoryMutation(ctx, coursePhaseID, resetExistingData, func(queries *db.Queries) error {
		deleted, mutationErr := queries.DeleteFeedbackCategory(ctx, db.DeleteFeedbackCategoryParams{
			ID:            categoryID,
			CoursePhaseID: coursePhaseID,
		})
		if mutationErr != nil {
			return fmt.Errorf("delete feedback category: %w", mutationErr)
		}
		if deleted == 0 {
			return apiError(404, "category_not_found", "Feedback category not found", nil)
		}
		return nil
	})
}

func (s *Service) withCategoryMutation(
	ctx context.Context,
	coursePhaseID uuid.UUID,
	resetExistingData bool,
	mutate func(*db.Queries) error,
) error {
	tx, err := s.conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin category mutation: %w", err)
	}
	defer promptSDK.DeferDBRollback(tx, ctx)
	qtx := s.queries.WithTx(tx)
	// Presentation rows first, matching withFeedbackMutation's lock order. The lock is what
	// makes the count below meaningful: without it feedback can arrive between the count and
	// the category change, and the delete then fails the answer foreign key.
	if _, err := qtx.LockPresentationsByPhase(ctx, coursePhaseID); err != nil {
		return fmt.Errorf("lock phase presentations: %w", err)
	}
	count, err := qtx.CountFeedbackFormsByPhase(ctx, coursePhaseID)
	if err != nil {
		return fmt.Errorf("count feedback forms: %w", err)
	}
	if count > 0 {
		if !resetExistingData {
			return apiError(409, "categories_locked", "Feedback categories cannot change after feedback has been started", nil)
		}
		if err := qtx.DeleteFeedbackFormsByPhase(ctx, coursePhaseID); err != nil {
			return fmt.Errorf("delete phase feedback forms: %w", err)
		}
		if err := qtx.ClearFeedbackReleasesByPhase(ctx, coursePhaseID); err != nil {
			return fmt.Errorf("clear phase feedback releases: %w", err)
		}
	}
	if err := mutate(qtx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit category mutation: %w", err)
	}
	return nil
}

func validateSlot(request SlotRequest) error {
	if !request.EndTime.After(request.StartTime) {
		return apiError(400, "invalid_slot", "Slot end time must be after its start time", nil)
	}
	return nil
}

func slotResponse(slot db.PresentationSlot, presentation *PresentationResponse) SlotResponse {
	location := ""
	if slot.Location.Valid {
		location = slot.Location.String
	}
	return SlotResponse{
		ID:            slot.ID,
		CoursePhaseID: slot.CoursePhaseID,
		StartTime:     slot.StartTime.Time,
		EndTime:       slot.EndTime.Time,
		Location:      location,
		Presentation:  presentation,
	}
}

func (s *Service) CreateSlot(ctx context.Context, coursePhaseID uuid.UUID, request SlotRequest) (SlotResponse, error) {
	if err := validateSlot(request); err != nil {
		return SlotResponse{}, err
	}
	slot, err := s.queries.CreatePresentationSlot(ctx, db.CreatePresentationSlotParams{
		CoursePhaseID: coursePhaseID,
		StartTime:     pgtype.Timestamptz{Time: request.StartTime, Valid: true},
		EndTime:       pgtype.Timestamptz{Time: request.EndTime, Valid: true},
		Location:      pgtype.Text{String: strings.TrimSpace(request.Location), Valid: strings.TrimSpace(request.Location) != ""},
	})
	if err != nil {
		return SlotResponse{}, fmt.Errorf("create presentation slot: %w", err)
	}
	return slotResponse(slot, nil), nil
}

// CreateSlots creates a whole series in one transaction, so a rejected slot never leaves a
// partial series behind for the lecturer to clean up.
func (s *Service) CreateSlots(ctx context.Context, coursePhaseID uuid.UUID, requests []SlotRequest) ([]SlotResponse, error) {
	if len(requests) == 0 {
		return nil, apiError(400, "invalid_slot", "A batch must contain at least one slot", nil)
	}
	if len(requests) > MaxBatchSlots {
		return nil, apiError(400, "too_many_slots",
			fmt.Sprintf("A batch may contain at most %d slots", MaxBatchSlots), nil)
	}
	for index, request := range requests {
		if err := validateSlot(request); err != nil {
			return nil, fmt.Errorf("slot %d: %w", index+1, err)
		}
	}

	tx, err := s.conn.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin slot batch: %w", err)
	}
	defer promptSDK.DeferDBRollback(tx, ctx)
	qtx := s.queries.WithTx(tx)

	responses := make([]SlotResponse, 0, len(requests))
	for _, request := range requests {
		location := strings.TrimSpace(request.Location)
		slot, createErr := qtx.CreatePresentationSlot(ctx, db.CreatePresentationSlotParams{
			CoursePhaseID: coursePhaseID,
			StartTime:     pgtype.Timestamptz{Time: request.StartTime, Valid: true},
			EndTime:       pgtype.Timestamptz{Time: request.EndTime, Valid: true},
			Location:      pgtype.Text{String: location, Valid: location != ""},
		})
		if createErr != nil {
			return nil, fmt.Errorf("create presentation slot in batch: %w", createErr)
		}
		responses = append(responses, slotResponse(slot, nil))
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit slot batch: %w", err)
	}
	return responses, nil
}

func (s *Service) UpdateSlot(ctx context.Context, coursePhaseID, slotID uuid.UUID, request SlotRequest) (SlotResponse, error) {
	if err := validateSlot(request); err != nil {
		return SlotResponse{}, err
	}
	slot, err := s.queries.UpdatePresentationSlot(ctx, db.UpdatePresentationSlotParams{
		ID:            slotID,
		CoursePhaseID: coursePhaseID,
		StartTime:     pgtype.Timestamptz{Time: request.StartTime, Valid: true},
		EndTime:       pgtype.Timestamptz{Time: request.EndTime, Valid: true},
		Location:      pgtype.Text{String: strings.TrimSpace(request.Location), Valid: strings.TrimSpace(request.Location) != ""},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return SlotResponse{}, apiError(404, "slot_not_found", "Presentation slot not found", err)
	}
	if err != nil {
		return SlotResponse{}, fmt.Errorf("update presentation slot: %w", err)
	}
	var presentationResponse *PresentationResponse
	presentation, err := s.queries.GetPresentationBySlot(ctx, db.GetPresentationBySlotParams{
		CoursePhaseID: coursePhaseID,
		SlotID:        slotID,
	})
	if err == nil {
		response, responseErr := s.presentationResponse(ctx, presentation, slot)
		if responseErr != nil {
			return SlotResponse{}, responseErr
		}
		presentationResponse = &response
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return SlotResponse{}, fmt.Errorf("get slot assignment: %w", err)
	}
	return slotResponse(slot, presentationResponse), nil
}

func (s *Service) DeleteSlot(ctx context.Context, coursePhaseID, slotID uuid.UUID) error {
	deleted, err := s.queries.DeletePresentationSlot(ctx, db.DeletePresentationSlotParams{
		ID:            slotID,
		CoursePhaseID: coursePhaseID,
	})
	if err != nil {
		return fmt.Errorf("delete presentation slot: %w", err)
	}
	if deleted == 0 {
		// Zero rows means either the slot is not there or it still carries a presentation.
		if _, err := s.queries.GetPresentationSlot(ctx, db.GetPresentationSlotParams{
			ID:            slotID,
			CoursePhaseID: coursePhaseID,
		}); errors.Is(err, pgx.ErrNoRows) {
			return apiError(404, "slot_not_found", "Presentation slot not found", err)
		} else if err != nil {
			return fmt.Errorf("get presentation slot: %w", err)
		}
		return apiError(409, "slot_assigned", "Unassign the presentation before deleting this slot", nil)
	}
	return nil
}

func (s *Service) ListSlots(ctx context.Context, coursePhaseID uuid.UUID) ([]SlotResponse, error) {
	slots, err := s.queries.ListPresentationSlots(ctx, coursePhaseID)
	if err != nil {
		return nil, fmt.Errorf("list presentation slots: %w", err)
	}
	presentations, err := s.queries.ListPresentations(ctx, coursePhaseID)
	if err != nil {
		return nil, fmt.Errorf("list slot assignments: %w", err)
	}
	bySlot := make(map[uuid.UUID]PresentationResponse, len(presentations))
	for _, presentation := range presentations {
		bySlot[presentation.SlotID] = listPresentationResponse(presentation)
	}
	result := make([]SlotResponse, 0, len(slots))
	for _, slot := range slots {
		var assignment *PresentationResponse
		if presentation, exists := bySlot[slot.ID]; exists {
			presentationCopy := presentation
			assignment = &presentationCopy
		}
		result = append(result, slotResponse(slot, assignment))
	}
	return result, nil
}

func (s *Service) ListTargets(ctx context.Context, authHeader string, coursePhaseID uuid.UUID) ([]TargetResponse, error) {
	config, err := s.GetConfig(ctx, coursePhaseID)
	if err != nil {
		return nil, err
	}
	var targets []TargetResponse
	if config.TargetMode == targetModeTeam {
		targets, err = s.fetchTeamTargets(ctx, authHeader, coursePhaseID)
	} else {
		targets, err = s.fetchIndividualTargets(ctx, authHeader, coursePhaseID)
	}
	if err != nil {
		return nil, err
	}
	presentations, err := s.queries.ListPresentations(ctx, coursePhaseID)
	if err != nil {
		return nil, fmt.Errorf("list assigned presentation targets: %w", err)
	}
	assigned := make(map[uuid.UUID]uuid.UUID, len(presentations))
	for _, presentation := range presentations {
		assigned[presentation.TargetID] = presentation.ID
	}
	for index := range targets {
		if presentationID, exists := assigned[targets[index].ID]; exists {
			presentationIDCopy := presentationID
			targets[index].AssignedPresentationID = &presentationIDCopy
		}
	}
	return targets, nil
}

func (s *Service) AssignTarget(
	ctx context.Context,
	authHeader string,
	coursePhaseID, slotID uuid.UUID,
	request AssignmentRequest,
) (PresentationResponse, error) {
	config, err := s.GetConfig(ctx, coursePhaseID)
	if err != nil {
		return PresentationResponse{}, err
	}
	if request.TargetType != config.TargetMode {
		return PresentationResponse{}, apiError(400, "target_mode_mismatch", "Assignment target does not match the configured target mode", nil)
	}
	targets, err := s.ListTargets(ctx, authHeader, coursePhaseID)
	if err != nil {
		return PresentationResponse{}, err
	}
	targetName := ""
	for _, target := range targets {
		if target.ID == request.TargetID {
			targetName = target.Name
			break
		}
	}
	if targetName == "" {
		return PresentationResponse{}, apiError(400, "invalid_target", "The selected presentation target is not available", nil)
	}

	slot, err := s.queries.GetPresentationSlot(ctx, db.GetPresentationSlotParams{
		ID:            slotID,
		CoursePhaseID: coursePhaseID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return PresentationResponse{}, apiError(404, "slot_not_found", "Presentation slot not found", err)
	}
	if err != nil {
		return PresentationResponse{}, fmt.Errorf("get presentation slot: %w", err)
	}
	if _, err := s.queries.GetPresentationBySlot(ctx, db.GetPresentationBySlotParams{
		CoursePhaseID: coursePhaseID,
		SlotID:        slotID,
	}); err == nil {
		return PresentationResponse{}, apiError(409, "slot_assigned", "This slot already has a presentation assigned", nil)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return PresentationResponse{}, fmt.Errorf("check slot assignment: %w", err)
	}
	if _, err := s.queries.GetPresentationByTarget(ctx, db.GetPresentationByTargetParams{
		CoursePhaseID: coursePhaseID,
		TargetType:    request.TargetType,
		TargetID:      request.TargetID,
	}); err == nil {
		return PresentationResponse{}, apiError(409, "target_assigned", "This target already has a presentation slot", nil)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return PresentationResponse{}, fmt.Errorf("check target assignment: %w", err)
	}

	presentation, err := s.queries.CreatePresentation(ctx, db.CreatePresentationParams{
		CoursePhaseID: coursePhaseID,
		SlotID:        slotID,
		TargetType:    request.TargetType,
		TargetID:      request.TargetID,
		TargetName:    targetName,
	})
	if err != nil {
		// The checks above are read-before-write, so a concurrent assignment can still
		// reach the constraints first.
		return PresentationResponse{}, fmt.Errorf("assign presentation target: %w",
			conflictOnUniqueViolation(err, map[string]*APIError{
				"presentation_slot_key": apiError(409, "slot_assigned",
					"This slot was assigned by someone else", nil),
				"presentation_phase_target_key": apiError(409, "target_assigned",
					"This target was assigned to another slot by someone else", nil),
			}))
	}
	return s.presentationResponse(ctx, presentation, slot)
}

func (s *Service) UnassignTarget(ctx context.Context, coursePhaseID, slotID uuid.UUID) error {
	presentation, err := s.queries.GetPresentationBySlot(ctx, db.GetPresentationBySlotParams{
		CoursePhaseID: coursePhaseID,
		SlotID:        slotID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return apiError(404, "assignment_not_found", "Presentation assignment not found", err)
	}
	if err != nil {
		return fmt.Errorf("get presentation assignment: %w", err)
	}
	dependencies, err := s.queries.CountPresentationDependencies(ctx, presentation.ID)
	if err != nil {
		return fmt.Errorf("count presentation dependencies: %w", err)
	}
	if dependencies.MaterialCount > 0 || dependencies.FeedbackCount > 0 {
		return apiError(409, "presentation_has_data", "Delete presentation materials and feedback before unassigning it", nil)
	}
	// Deleting the presentation cascades any still-pending material rows, taking their
	// storage keys with them, so collect them while they are still readable.
	storageKeys, err := s.queries.ListMaterialStorageKeysByPresentation(ctx, presentation.ID)
	if err != nil {
		return fmt.Errorf("list presentation material keys: %w", err)
	}
	deleted, err := s.queries.DeletePresentation(ctx, db.DeletePresentationParams{
		ID:            presentation.ID,
		CoursePhaseID: coursePhaseID,
	})
	if err != nil {
		return fmt.Errorf("unassign presentation target: %w", err)
	}
	if deleted == 0 {
		return apiError(404, "assignment_not_found", "Presentation assignment not found", nil)
	}
	s.deleteStoredMaterials(ctx, storageKeys)
	return nil
}

// Best effort: the rows are already gone, so a failed object delete can only leak storage.
// S3 and Postgres cannot commit together, and the alternative is blocking the unassign.
func (s *Service) deleteStoredMaterials(ctx context.Context, storageKeys []string) {
	for _, key := range storageKeys {
		if err := s.storage.Delete(ctx, key); err != nil {
			log.WithError(err).WithField("storageKey", key).
				Warn("Could not delete presentation material object")
		}
	}
}

// ReclaimExpiredMaterials removes uploads that were presigned but never completed. The
// claim and delete happen in one statement, so a concurrent completion either wins the
// row outright or finds it already gone.
func (s *Service) ReclaimExpiredMaterials(ctx context.Context, limit int32) (int, error) {
	storageKeys, err := s.queries.ReclaimExpiredPendingMaterials(ctx, limit)
	if err != nil {
		return 0, fmt.Errorf("reclaim expired pending materials: %w", err)
	}
	s.deleteStoredMaterials(ctx, storageKeys)
	return len(storageKeys), nil
}

func (s *Service) ListPresentations(ctx context.Context, coursePhaseID uuid.UUID) ([]PresentationResponse, error) {
	presentations, err := s.queries.ListPresentations(ctx, coursePhaseID)
	if err != nil {
		return nil, fmt.Errorf("list presentations: %w", err)
	}
	result := make([]PresentationResponse, 0, len(presentations))
	for _, presentation := range presentations {
		result = append(result, listPresentationResponse(presentation))
	}
	return result, nil
}

func (s *Service) GetOwnPresentation(
	ctx context.Context,
	authHeader string,
	coursePhaseID uuid.UUID,
	user User,
) (*PresentationResponse, error) {
	config, err := s.GetConfig(ctx, coursePhaseID)
	if err != nil {
		return nil, err
	}
	targetID := user.CourseParticipationID
	if config.TargetMode == targetModeTeam {
		targetID, err = s.fetchOwnTeamID(ctx, authHeader, coursePhaseID, user.CourseParticipationID)
		if err != nil {
			return nil, err
		}
	}
	presentation, err := s.queries.GetPresentationByTarget(ctx, db.GetPresentationByTargetParams{
		CoursePhaseID: coursePhaseID,
		TargetType:    config.TargetMode,
		TargetID:      targetID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get own presentation: %w", err)
	}
	slot, err := s.queries.GetPresentationSlot(ctx, db.GetPresentationSlotParams{
		ID:            presentation.SlotID,
		CoursePhaseID: coursePhaseID,
	})
	if err != nil {
		return nil, fmt.Errorf("get own presentation slot: %w", err)
	}
	response, err := s.presentationResponse(ctx, presentation, slot)
	if err != nil {
		return nil, err
	}
	return &response, nil
}

func (s *Service) getPresentationAndAuthorize(
	ctx context.Context,
	authHeader string,
	coursePhaseID, presentationID uuid.UUID,
	user User,
) (db.Presentation, db.PresentationSlot, error) {
	presentation, err := s.queries.GetPresentation(ctx, db.GetPresentationParams{
		ID:            presentationID,
		CoursePhaseID: coursePhaseID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return db.Presentation{}, db.PresentationSlot{}, apiError(404, "presentation_not_found", "Presentation not found", err)
	}
	if err != nil {
		return db.Presentation{}, db.PresentationSlot{}, fmt.Errorf("get presentation: %w", err)
	}
	if !user.Staff {
		targetID := user.CourseParticipationID
		if presentation.TargetType == targetModeTeam {
			targetID, err = s.fetchOwnTeamID(ctx, authHeader, coursePhaseID, user.CourseParticipationID)
			if err != nil {
				return db.Presentation{}, db.PresentationSlot{}, err
			}
		}
		if presentation.TargetID != targetID {
			return db.Presentation{}, db.PresentationSlot{}, apiError(403, "presentation_forbidden", "You cannot access this presentation", nil)
		}
	}
	slot, err := s.queries.GetPresentationSlot(ctx, db.GetPresentationSlotParams{
		ID:            presentation.SlotID,
		CoursePhaseID: coursePhaseID,
	})
	if err != nil {
		return db.Presentation{}, db.PresentationSlot{}, fmt.Errorf("get presentation slot: %w", err)
	}
	return presentation, slot, nil
}

type presentationCounts struct {
	materials          int64
	feedbackForms      int64
	submittedFeedbacks int64
}

func (s *Service) presentationResponse(
	ctx context.Context,
	presentation db.Presentation,
	slot db.PresentationSlot,
) (PresentationResponse, error) {
	dependencies, err := s.queries.CountPresentationDependencies(ctx, presentation.ID)
	if err != nil {
		return PresentationResponse{}, fmt.Errorf("count presentation data: %w", err)
	}
	submittedCount, err := s.queries.CountSubmittedFeedbackForms(ctx, presentation.ID)
	if err != nil {
		return PresentationResponse{}, fmt.Errorf("count submitted feedback: %w", err)
	}
	return buildPresentationResponse(presentation, slot, presentationCounts{
		materials:          dependencies.MaterialCount,
		feedbackForms:      dependencies.FeedbackCount,
		submittedFeedbacks: submittedCount,
	}), nil
}

func buildPresentationResponse(
	presentation db.Presentation,
	slot db.PresentationSlot,
	counts presentationCounts,
) PresentationResponse {
	location := ""
	if slot.Location.Valid {
		location = slot.Location.String
	}
	response := PresentationResponse{
		ID:                     presentation.ID,
		CoursePhaseID:          presentation.CoursePhaseID,
		SlotID:                 presentation.SlotID,
		TargetType:             presentation.TargetType,
		TargetID:               presentation.TargetID,
		TargetName:             presentation.TargetName,
		StartTime:              slot.StartTime.Time,
		EndTime:                slot.EndTime.Time,
		Location:               location,
		MaterialCount:          counts.materials,
		FeedbackCount:          counts.feedbackForms,
		SubmittedFeedbackCount: counts.submittedFeedbacks,
	}
	if presentation.FeedbackReleasedAt.Valid {
		value := presentation.FeedbackReleasedAt.Time
		response.FeedbackReleasedAt = &value
	}
	if presentation.FeedbackReleaseName.Valid {
		value := presentation.FeedbackReleaseName.String
		response.FeedbackReleaseName = &value
	}
	if presentation.FeedbackReleasedByName.Valid {
		value := presentation.FeedbackReleasedByName.String
		response.FeedbackReleasedByName = &value
	}
	return response
}

// ListPresentations already carries the counts, so the listing pages do not fall back to
// two extra round trips per presentation.
func listPresentationResponse(presentation db.ListPresentationsRow) PresentationResponse {
	model := db.Presentation{
		ID:                       presentation.ID,
		CoursePhaseID:            presentation.CoursePhaseID,
		SlotID:                   presentation.SlotID,
		TargetType:               presentation.TargetType,
		TargetID:                 presentation.TargetID,
		TargetName:               presentation.TargetName,
		FeedbackReleaseName:      presentation.FeedbackReleaseName,
		FeedbackReleasedAt:       presentation.FeedbackReleasedAt,
		FeedbackReleasedByUserID: presentation.FeedbackReleasedByUserID,
		FeedbackReleasedByName:   presentation.FeedbackReleasedByName,
		CreatedAt:                presentation.CreatedAt,
		UpdatedAt:                presentation.UpdatedAt,
	}
	slot := db.PresentationSlot{
		ID:            presentation.SlotID,
		CoursePhaseID: presentation.CoursePhaseID,
		StartTime:     presentation.StartTime,
		EndTime:       presentation.EndTime,
		Location:      presentation.Location,
	}
	return buildPresentationResponse(model, slot, presentationCounts{
		materials:          presentation.MaterialCount,
		feedbackForms:      presentation.FeedbackCount,
		submittedFeedbacks: presentation.SubmittedFeedbackCount,
	})
}

func (s *Service) ensureMaterialMutationAllowed(user User, slot db.PresentationSlot) error {
	if user.Staff {
		return nil
	}
	if !s.now().Before(slot.StartTime.Time) {
		return apiError(409, "material_deadline_passed", "Students can only change materials before the presentation starts", nil)
	}
	return nil
}

func (s *Service) ListMaterials(
	ctx context.Context,
	authHeader string,
	coursePhaseID, presentationID uuid.UUID,
	user User,
) ([]MaterialResponse, error) {
	if _, _, err := s.getPresentationAndAuthorize(ctx, authHeader, coursePhaseID, presentationID, user); err != nil {
		return nil, err
	}
	materials, err := s.queries.ListPresentationMaterials(ctx, presentationID)
	if err != nil {
		return nil, fmt.Errorf("list presentation materials: %w", err)
	}
	result := make([]MaterialResponse, 0, len(materials))
	for _, material := range materials {
		result = append(result, materialResponse(material))
	}
	return result, nil
}

func (s *Service) CreateUploadIntent(
	ctx context.Context,
	authHeader string,
	coursePhaseID, presentationID uuid.UUID,
	user User,
	request PresignMaterialRequest,
) (PresignMaterialResponse, error) {
	_, slot, err := s.getPresentationAndAuthorize(ctx, authHeader, coursePhaseID, presentationID, user)
	if err != nil {
		return PresignMaterialResponse{}, err
	}
	if err := s.ensureMaterialMutationAllowed(user, slot); err != nil {
		return PresignMaterialResponse{}, err
	}
	if request.SizeBytes <= 0 || request.SizeBytes > s.maxUploadBytes {
		return PresignMaterialResponse{}, apiError(
			413,
			"material_too_large",
			fmt.Sprintf("Material must be at most %d bytes", s.maxUploadBytes),
			nil,
		)
	}
	fileName := filepath.Base(strings.TrimSpace(request.FileName))
	if fileName == "" || fileName == "." {
		return PresignMaterialResponse{}, apiError(400, "invalid_file_name", "Material file name is invalid", nil)
	}
	contentType := resolveContentType(fileName, request.ContentType)
	config, err := s.GetConfig(ctx, coursePhaseID)
	if err != nil {
		return PresignMaterialResponse{}, err
	}
	materialType := strings.TrimSpace(request.MaterialType)
	if err := ensureMaterialTypeRequested(config.RequiredMaterialTypes, materialType); err != nil {
		return PresignMaterialResponse{}, err
	}
	if err := s.ensureContentTypeForMaterial(materialType, contentType); err != nil {
		return PresignMaterialResponse{}, err
	}
	uploadID := uuid.New()
	presignExpiresAt := s.now().Add(time.Duration(s.uploadTTLSeconds) * time.Second)
	reclaimAt := s.now().Add(materialReclaimAfter)
	storageKey := storage.CoursePhasePrefix(coursePhaseID) + fmt.Sprintf(
		"%s/%s/%s",
		presentationID,
		uploadID,
		fileName,
	)
	material, err := s.queries.CreatePendingMaterial(ctx, db.CreatePendingMaterialParams{
		PresentationID:   presentationID,
		MaterialType:     materialType,
		OriginalFilename: fileName,
		ContentType:      contentType,
		StorageKey:       storageKey,
		UploaderUserID:   user.ID,
		UploaderName:     user.Name,
		UploaderEmail:    user.Email,
		ExpiresAt:        pgtype.Timestamptz{Time: reclaimAt, Valid: true},
	})
	if err != nil {
		return PresignMaterialResponse{}, fmt.Errorf("create pending presentation material: %w", err)
	}
	uploadURL, err := s.storage.GetUploadURL(ctx, storageKey, contentType, s.uploadTTLSeconds)
	if err != nil {
		_, _ = s.queries.DeletePresentationMaterial(ctx, db.DeletePresentationMaterialParams{
			ID:             material.ID,
			PresentationID: presentationID,
		})
		return PresignMaterialResponse{}, fmt.Errorf("create material upload URL: %w", err)
	}
	return PresignMaterialResponse{
		UploadID:  material.ID,
		UploadURL: uploadURL,
		Headers:   map[string]string{"Content-Type": contentType},
		ExpiresAt: presignExpiresAt,
	}, nil
}

func (s *Service) CompleteUpload(
	ctx context.Context,
	authHeader string,
	coursePhaseID, presentationID, uploadID uuid.UUID,
	user User,
) (MaterialResponse, error) {
	_, slot, err := s.getPresentationAndAuthorize(ctx, authHeader, coursePhaseID, presentationID, user)
	if err != nil {
		return MaterialResponse{}, err
	}
	if err := s.ensureMaterialMutationAllowed(user, slot); err != nil {
		return MaterialResponse{}, err
	}
	pending, err := s.queries.GetPresentationMaterial(ctx, db.GetPresentationMaterialParams{
		ID:            uploadID,
		CoursePhaseID: coursePhaseID,
	})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && pending.PresentationID != presentationID) {
		return MaterialResponse{}, apiError(404, "upload_not_found", "Pending material upload not found", err)
	}
	if err != nil {
		return MaterialResponse{}, fmt.Errorf("get pending material upload: %w", err)
	}
	if pending.State != "pending" {
		return MaterialResponse{}, apiError(409, "upload_already_completed", "Material upload has already been completed", nil)
	}
	metadata, err := s.storage.GetMetadata(ctx, pending.StorageKey)
	if errors.Is(err, storage.ErrObjectNotFound) {
		return MaterialResponse{}, apiError(409, "upload_incomplete", "The material object has not been uploaded yet", err)
	}
	if err != nil {
		return MaterialResponse{}, fmt.Errorf("read uploaded material metadata: %w", err)
	}
	if metadata.Size <= 0 || metadata.Size > s.maxUploadBytes {
		_ = s.storage.Delete(ctx, pending.StorageKey)
		_, _ = s.queries.DeletePresentationMaterial(ctx, db.DeletePresentationMaterialParams{
			ID:             pending.ID,
			PresentationID: presentationID,
		})
		return MaterialResponse{}, apiError(413, "material_too_large", "Uploaded material exceeds the configured size limit", nil)
	}
	contentType := metadata.ContentType
	if contentType == "" {
		contentType = pending.ContentType
	}
	contentType = resolveContentType(pending.OriginalFilename, contentType)
	// The stored object decides the type, not the presign request, so re-check it here.
	if err := s.ensureContentTypeForMaterial(pending.MaterialType, contentType); err != nil {
		_ = s.storage.Delete(ctx, pending.StorageKey)
		_, _ = s.queries.DeletePresentationMaterial(ctx, db.DeletePresentationMaterialParams{
			ID:             pending.ID,
			PresentationID: presentationID,
		})
		return MaterialResponse{}, err
	}
	material, err := s.queries.CompletePresentationMaterial(ctx, db.CompletePresentationMaterialParams{
		ID:             pending.ID,
		PresentationID: presentationID,
		SizeBytes:      metadata.Size,
		ContentType:    contentType,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return MaterialResponse{}, apiError(409, "upload_expired", "Pending material upload has expired", err)
	}
	if err != nil {
		return MaterialResponse{}, fmt.Errorf("complete presentation material: %w", err)
	}
	return materialResponse(material), nil
}

func (s *Service) GetMaterialDownload(
	ctx context.Context,
	authHeader string,
	coursePhaseID, presentationID, materialID uuid.UUID,
	user User,
) (MaterialDownloadResponse, error) {
	if _, _, err := s.getPresentationAndAuthorize(ctx, authHeader, coursePhaseID, presentationID, user); err != nil {
		return MaterialDownloadResponse{}, err
	}
	material, err := s.queries.GetPresentationMaterial(ctx, db.GetPresentationMaterialParams{
		ID:            materialID,
		CoursePhaseID: coursePhaseID,
	})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && material.PresentationID != presentationID) {
		return MaterialDownloadResponse{}, apiError(404, "material_not_found", "Presentation material not found", err)
	}
	if err != nil {
		return MaterialDownloadResponse{}, fmt.Errorf("get presentation material: %w", err)
	}
	if material.State != "ready" {
		return MaterialDownloadResponse{}, apiError(404, "material_not_found", "Presentation material not found", nil)
	}
	downloadURL, err := s.storage.GetDownloadURL(ctx, material.StorageKey, s.downloadTTL)
	if err != nil {
		return MaterialDownloadResponse{}, fmt.Errorf("create material download URL: %w", err)
	}
	return MaterialDownloadResponse{
		DownloadURL: downloadURL,
		FileName:    material.OriginalFilename,
		ExpiresAt:   s.now().Add(time.Duration(s.downloadTTL) * time.Second),
	}, nil
}

func (s *Service) DeleteMaterial(
	ctx context.Context,
	authHeader string,
	coursePhaseID, presentationID, materialID uuid.UUID,
	user User,
) error {
	_, slot, err := s.getPresentationAndAuthorize(ctx, authHeader, coursePhaseID, presentationID, user)
	if err != nil {
		return err
	}
	if err := s.ensureMaterialMutationAllowed(user, slot); err != nil {
		return err
	}
	material, err := s.queries.GetPresentationMaterial(ctx, db.GetPresentationMaterialParams{
		ID:            materialID,
		CoursePhaseID: coursePhaseID,
	})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && material.PresentationID != presentationID) {
		return apiError(404, "material_not_found", "Presentation material not found", err)
	}
	if err != nil {
		return fmt.Errorf("get presentation material: %w", err)
	}
	// Staff may curate anything on the presentation; a presenter only their own uploads,
	// so they cannot remove a rubric an instructor attached for them.
	if !user.Staff && material.UploaderUserID != user.ID {
		return apiError(403, "material_forbidden", "You can only delete materials you uploaded", nil)
	}
	deleted, err := s.queries.DeletePresentationMaterial(ctx, db.DeletePresentationMaterialParams{
		ID:             materialID,
		PresentationID: presentationID,
	})
	if err != nil {
		return fmt.Errorf("delete presentation material: %w", err)
	}
	if deleted == 0 {
		return apiError(404, "material_not_found", "Presentation material not found", nil)
	}
	s.deleteStoredMaterials(ctx, []string{material.StorageKey})
	return nil
}

func answerResponse(answer db.FeedbackAnswer) FeedbackAnswerResponse {
	return FeedbackAnswerResponse{
		CategoryID:    answer.CategoryID,
		Value:         answer.Value,
		Revision:      answer.Revision,
		UpdatedByName: answer.UpdatedByName,
		UpdatedAt:     answer.UpdatedAt.Time,
	}
}

func (s *Service) feedbackFormResponse(ctx context.Context, form db.FeedbackForm, ownUserID string) (FeedbackFormResponse, error) {
	answers, err := s.queries.ListFeedbackAnswers(ctx, form.ID)
	if err != nil {
		return FeedbackFormResponse{}, fmt.Errorf("list feedback answers: %w", err)
	}
	contributors, err := s.queries.ListFeedbackContributors(ctx, form.ID)
	if err != nil {
		return FeedbackFormResponse{}, fmt.Errorf("list feedback contributors: %w", err)
	}
	answerResponses := make([]FeedbackAnswerResponse, 0, len(answers))
	for _, answer := range answers {
		answerResponses = append(answerResponses, answerResponse(answer))
	}
	contributorResponses := make([]ContributorResponse, 0, len(contributors))
	for _, contributor := range contributors {
		contributorResponses = append(contributorResponses, ContributorResponse{
			UserID:             contributor.UserID,
			Name:               contributor.Name,
			FirstContributedAt: contributor.FirstContributedAt.Time,
			LastContributedAt:  contributor.LastContributedAt.Time,
		})
	}
	response := FeedbackFormResponse{
		ID:            form.ID,
		EvaluatorName: form.EvaluatorName,
		Status:        form.Status,
		Answers:       answerResponses,
		Contributors:  contributorResponses,
		IsOwn:         form.EvaluatorUserID.Valid && form.EvaluatorUserID.String == ownUserID,
	}
	if form.SubmittedAt.Valid {
		value := form.SubmittedAt.Time
		response.SubmittedAt = &value
	}
	return response, nil
}

func (s *Service) feedbackScope(config SettingsResponse, user User) (string, pgtype.Text, string) {
	if config.FeedbackMode == feedbackShared {
		return "shared", pgtype.Text{}, "Shared feedback"
	}
	return user.ID, pgtype.Text{String: user.ID, Valid: true}, user.Name
}

// Locks the presentation FOR SHARE so concurrent instructors coexist while still blocking
// ReleaseFeedback's FOR UPDATE. Every flow touching both release state and feedback rows
// must take the presentation lock first, or it deadlocks against this one.
func (s *Service) withFeedbackMutation(
	ctx context.Context,
	coursePhaseID, presentationID uuid.UUID,
	releasedMessage string,
	mutate func(queries *db.Queries) error,
) error {
	tx, err := s.conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin feedback mutation: %w", err)
	}
	defer promptSDK.DeferDBRollback(tx, ctx)
	qtx := s.queries.WithTx(tx)
	presentation, err := qtx.GetPresentationForShare(ctx, db.GetPresentationForShareParams{
		ID:            presentationID,
		CoursePhaseID: coursePhaseID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return apiError(404, "presentation_not_found", "Presentation not found", err)
	}
	if err != nil {
		return fmt.Errorf("lock presentation: %w", err)
	}
	if presentation.FeedbackReleasedAt.Valid {
		return apiError(409, "feedback_released", releasedMessage, nil)
	}
	if err := mutate(qtx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit feedback mutation: %w", err)
	}
	return nil
}

func (s *Service) getOrCreateFeedbackForm(
	ctx context.Context,
	queries *db.Queries,
	config SettingsResponse,
	presentationID uuid.UUID,
	user User,
) (db.FeedbackForm, error) {
	scope, evaluatorID, evaluatorName := s.feedbackScope(config, user)
	form, err := queries.GetFeedbackFormByScope(ctx, db.GetFeedbackFormByScopeParams{
		PresentationID: presentationID,
		ScopeKey:       scope,
	})
	if err == nil {
		return form, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return db.FeedbackForm{}, fmt.Errorf("get feedback form: %w", err)
	}
	form, err = queries.CreateFeedbackForm(ctx, db.CreateFeedbackFormParams{
		PresentationID:  presentationID,
		ScopeKey:        scope,
		EvaluatorUserID: evaluatorID,
		EvaluatorName:   evaluatorName,
		EvaluatorEmail:  user.Email,
	})
	if err != nil {
		return db.FeedbackForm{}, fmt.Errorf("create feedback form: %w", err)
	}
	return form, nil
}

func (s *Service) GetFeedback(
	ctx context.Context,
	authHeader string,
	coursePhaseID, presentationID uuid.UUID,
	user User,
) (FeedbackDocumentResponse, error) {
	presentation, slot, err := s.getPresentationAndAuthorize(ctx, authHeader, coursePhaseID, presentationID, user)
	if err != nil {
		return FeedbackDocumentResponse{}, err
	}
	if !user.Staff && !presentation.FeedbackReleasedAt.Valid {
		return FeedbackDocumentResponse{}, apiError(403, "feedback_not_released", "Feedback has not been released yet", nil)
	}
	config, err := s.GetConfig(ctx, coursePhaseID)
	if err != nil {
		return FeedbackDocumentResponse{}, err
	}
	categories, err := s.ListCategories(ctx, coursePhaseID)
	if err != nil {
		return FeedbackDocumentResponse{}, err
	}
	presentationResponse, err := s.presentationResponse(ctx, presentation, slot)
	if err != nil {
		return FeedbackDocumentResponse{}, err
	}

	document := FeedbackDocumentResponse{
		Presentation:  presentationResponse,
		Mode:          config.FeedbackMode,
		Categories:    categories,
		Forms:         []FeedbackFormResponse{},
		ActiveEditors: []ActiveEditorResponse{},
		CanEdit:       user.Staff && !presentation.FeedbackReleasedAt.Valid,
		CanRelease:    user.CanRelease && !presentation.FeedbackReleasedAt.Valid,
	}
	if config.FeedbackMode == feedbackShared {
		document.ActiveEditors = s.hub.ActiveEditors(presentationID)
	}

	// Drafts stay private to their author, who reads their own through ownForm below.
	forms, err := s.queries.ListSubmittedFeedbackForms(ctx, presentationID)
	if err != nil {
		return FeedbackDocumentResponse{}, fmt.Errorf("list visible feedback forms: %w", err)
	}
	for _, form := range forms {
		response, responseErr := s.feedbackFormResponse(ctx, form, user.ID)
		if responseErr != nil {
			return FeedbackDocumentResponse{}, responseErr
		}
		document.Forms = append(document.Forms, response)
	}

	if user.Staff {
		scope, _, _ := s.feedbackScope(config, user)
		ownForm, formErr := s.queries.GetFeedbackFormByScope(ctx, db.GetFeedbackFormByScopeParams{
			PresentationID: presentationID,
			ScopeKey:       scope,
		})
		if formErr == nil {
			response, responseErr := s.feedbackFormResponse(ctx, ownForm, user.ID)
			if responseErr != nil {
				return FeedbackDocumentResponse{}, responseErr
			}
			if config.FeedbackMode == feedbackShared {
				response.IsOwn = true
			}
			document.OwnForm = &response
			if config.FeedbackMode == feedbackShared && ownForm.Status == "draft" {
				document.Forms = []FeedbackFormResponse{response}
			}
		} else if !errors.Is(formErr, pgx.ErrNoRows) {
			return FeedbackDocumentResponse{}, fmt.Errorf("get own feedback form: %w", formErr)
		}
	}
	return document, nil
}

func (s *Service) PutFeedbackAnswer(
	ctx context.Context,
	coursePhaseID, presentationID, categoryID uuid.UUID,
	user User,
	request PutAnswerRequest,
) (FeedbackAnswerResponse, error) {
	if _, err := s.queries.GetFeedbackCategory(ctx, db.GetFeedbackCategoryParams{
		ID:            categoryID,
		CoursePhaseID: coursePhaseID,
	}); errors.Is(err, pgx.ErrNoRows) {
		return FeedbackAnswerResponse{}, apiError(404, "category_not_found", "Feedback category not found", err)
	} else if err != nil {
		return FeedbackAnswerResponse{}, fmt.Errorf("get feedback category: %w", err)
	}
	config, err := s.GetConfig(ctx, coursePhaseID)
	if err != nil {
		return FeedbackAnswerResponse{}, err
	}

	var answer db.FeedbackAnswer
	err = s.withFeedbackMutation(ctx, coursePhaseID, presentationID,
		"Unrelease feedback before editing it",
		func(queries *db.Queries) error {
			form, err := s.getOrCreateFeedbackForm(ctx, queries, config, presentationID, user)
			if err != nil {
				return err
			}
			if form.Status != "draft" {
				return apiError(409, "feedback_submitted", "Reopen submitted feedback before editing it", nil)
			}
			answer, err = s.writeFeedbackAnswer(ctx, queries, form.ID, categoryID, user, request)
			if err != nil {
				return err
			}
			if _, err := queries.UpsertFeedbackContributor(ctx, db.UpsertFeedbackContributorParams{
				FeedbackFormID: form.ID,
				UserID:         user.ID,
				Name:           user.Name,
				Email:          user.Email,
			}); err != nil {
				return fmt.Errorf("record feedback contributor: %w", err)
			}
			return nil
		})
	if err != nil {
		return FeedbackAnswerResponse{}, err
	}

	response := answerResponse(answer)
	if config.FeedbackMode == feedbackShared {
		s.hub.Publish(FeedbackEvent{
			Type:           "answer.updated",
			PresentationID: presentationID,
			Answer:         &response,
		})
	}
	return response, nil
}

// expectedRevision 0 means "this answer does not exist yet". Insert and update are separate
// statements because a single upsert cannot both refuse to insert for a nonzero expected
// revision and still run the guarded update.
func (s *Service) writeFeedbackAnswer(
	ctx context.Context,
	queries *db.Queries,
	formID, categoryID uuid.UUID,
	user User,
	request PutAnswerRequest,
) (db.FeedbackAnswer, error) {
	var answer db.FeedbackAnswer
	var err error
	if request.ExpectedRevision == 0 {
		answer, err = queries.InsertFeedbackAnswer(ctx, db.InsertFeedbackAnswerParams{
			FeedbackFormID:  formID,
			CategoryID:      categoryID,
			Value:           request.Value,
			UpdatedByUserID: user.ID,
			UpdatedByName:   user.Name,
		})
	} else {
		answer, err = queries.UpdateFeedbackAnswer(ctx, db.UpdateFeedbackAnswerParams{
			FeedbackFormID:   formID,
			CategoryID:       categoryID,
			Value:            request.Value,
			ExpectedRevision: request.ExpectedRevision,
			UpdatedByUserID:  user.ID,
			UpdatedByName:    user.Name,
		})
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return db.FeedbackAnswer{}, s.feedbackConflict(ctx, queries, formID, categoryID, err)
	}
	if err != nil {
		return db.FeedbackAnswer{}, fmt.Errorf("write feedback answer: %w", err)
	}
	return answer, nil
}

func (s *Service) feedbackConflict(
	ctx context.Context,
	queries *db.Queries,
	formID, categoryID uuid.UUID,
	cause error,
) error {
	conflict := &APIError{
		Status:  409,
		Code:    "feedback_conflict",
		Message: "Feedback was updated by another editor",
		Err:     cause,
	}
	current, err := queries.GetFeedbackAnswer(ctx, db.GetFeedbackAnswerParams{
		FeedbackFormID: formID,
		CategoryID:     categoryID,
	})
	if err == nil {
		conflict.Details = answerResponse(current)
	}
	return conflict
}

func (s *Service) setFeedbackStatus(
	ctx context.Context,
	coursePhaseID, presentationID uuid.UUID,
	user User,
	status string,
) error {
	config, err := s.GetConfig(ctx, coursePhaseID)
	if err != nil {
		return err
	}
	err = s.withFeedbackMutation(ctx, coursePhaseID, presentationID,
		"Unrelease feedback before changing its status",
		func(queries *db.Queries) error {
			form, err := s.getOrCreateFeedbackForm(ctx, queries, config, presentationID, user)
			if err != nil {
				return err
			}
			if _, err := queries.SetFeedbackFormStatus(ctx, db.SetFeedbackFormStatusParams{
				ID:             form.ID,
				PresentationID: presentationID,
				Status:         status,
			}); err != nil {
				return fmt.Errorf("set feedback status: %w", err)
			}
			return nil
		})
	if err != nil {
		return err
	}
	if config.FeedbackMode == feedbackShared {
		s.hub.Publish(FeedbackEvent{Type: "form.status.changed", PresentationID: presentationID})
	}
	return nil
}

func (s *Service) SubmitFeedback(ctx context.Context, coursePhaseID, presentationID uuid.UUID, user User) error {
	return s.setFeedbackStatus(ctx, coursePhaseID, presentationID, user, "submitted")
}

func (s *Service) ReopenFeedback(ctx context.Context, coursePhaseID, presentationID uuid.UUID, user User) error {
	return s.setFeedbackStatus(ctx, coursePhaseID, presentationID, user, "draft")
}

func (s *Service) DeleteDraft(ctx context.Context, coursePhaseID, presentationID uuid.UUID, user User) error {
	config, err := s.GetConfig(ctx, coursePhaseID)
	if err != nil {
		return err
	}
	// Shared mode has one form for the whole instructor group, so this deletes everyone's
	// work rather than the caller's own draft.
	if config.FeedbackMode == feedbackShared && !user.CanRelease {
		return apiError(403, "shared_feedback_forbidden",
			"Only lecturers can delete the shared evaluation", nil)
	}
	scope, _, _ := s.feedbackScope(config, user)
	err = s.withFeedbackMutation(ctx, coursePhaseID, presentationID,
		"Unrelease feedback before deleting drafts",
		func(queries *db.Queries) error {
			form, err := queries.GetFeedbackFormByScope(ctx, db.GetFeedbackFormByScopeParams{
				PresentationID: presentationID,
				ScopeKey:       scope,
			})
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			if err != nil {
				return fmt.Errorf("get feedback draft: %w", err)
			}
			deleted, err := queries.DeleteDraftFeedbackForm(ctx, db.DeleteDraftFeedbackFormParams{
				ID:             form.ID,
				PresentationID: presentationID,
			})
			if err != nil {
				return fmt.Errorf("delete feedback draft: %w", err)
			}
			if deleted == 0 {
				return apiError(409, "feedback_submitted", "Submitted feedback must be reopened before deletion", nil)
			}
			return nil
		})
	if err != nil {
		return err
	}
	if config.FeedbackMode == feedbackShared {
		s.hub.Publish(FeedbackEvent{Type: "form.status.changed", PresentationID: presentationID})
	}
	return nil
}

func (s *Service) ReleaseFeedback(
	ctx context.Context,
	coursePhaseID, presentationID uuid.UUID,
	user User,
	releaseName string,
) error {
	releaseName = strings.TrimSpace(releaseName)
	if releaseName == "" {
		return apiError(400, "invalid_release_name", "Feedback release name must not be empty", nil)
	}
	// The exclusive lock is what makes the draft check meaningful: it waits out any
	// in-flight feedback mutation holding the shared lock, and blocks later ones.
	tx, err := s.conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin feedback release: %w", err)
	}
	defer promptSDK.DeferDBRollback(tx, ctx)
	qtx := s.queries.WithTx(tx)

	presentation, err := qtx.GetPresentationForUpdate(ctx, db.GetPresentationForUpdateParams{
		ID:            presentationID,
		CoursePhaseID: coursePhaseID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return apiError(404, "presentation_not_found", "Presentation not found", err)
	}
	if err != nil {
		return fmt.Errorf("lock presentation: %w", err)
	}
	if presentation.FeedbackReleasedAt.Valid {
		// Answering 204 here would have the caller believe their release name was stored.
		return apiError(409, "feedback_already_released", "Feedback has already been released", nil)
	}
	draftCount, err := qtx.CountDraftFeedbackForms(ctx, presentationID)
	if err != nil {
		return fmt.Errorf("count feedback drafts: %w", err)
	}
	if draftCount > 0 {
		return apiError(409, "feedback_drafts_exist", "All instructor drafts must be submitted or deleted before release", nil)
	}
	submittedCount, err := qtx.CountSubmittedFeedbackForms(ctx, presentationID)
	if err != nil {
		return fmt.Errorf("count submitted feedback: %w", err)
	}
	if submittedCount == 0 {
		return apiError(409, "feedback_empty", "At least one submitted feedback form is required before release", nil)
	}
	if _, err := qtx.SetFeedbackRelease(ctx, db.SetFeedbackReleaseParams{
		ID:                       presentationID,
		CoursePhaseID:            coursePhaseID,
		FeedbackReleaseName:      pgtype.Text{String: releaseName, Valid: true},
		FeedbackReleasedByUserID: pgtype.Text{String: user.ID, Valid: true},
		FeedbackReleasedByName:   pgtype.Text{String: user.Name, Valid: true},
	}); err != nil {
		return fmt.Errorf("release presentation feedback: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit feedback release: %w", err)
	}
	s.hub.Publish(FeedbackEvent{Type: "released", PresentationID: presentationID})
	return nil
}

func (s *Service) UnreleaseFeedback(ctx context.Context, coursePhaseID, presentationID uuid.UUID) error {
	if _, err := s.queries.ClearFeedbackRelease(ctx, db.ClearFeedbackReleaseParams{
		ID:            presentationID,
		CoursePhaseID: coursePhaseID,
	}); errors.Is(err, pgx.ErrNoRows) {
		return apiError(404, "presentation_not_found", "Presentation not found", err)
	} else if err != nil {
		return fmt.Errorf("unrelease presentation feedback: %w", err)
	}
	s.hub.Publish(FeedbackEvent{Type: "released", PresentationID: presentationID})
	return nil
}

func (s *Service) ResetFeedback(ctx context.Context, coursePhaseID, presentationID uuid.UUID) error {
	tx, err := s.conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin feedback reset: %w", err)
	}
	defer promptSDK.DeferDBRollback(tx, ctx)
	qtx := s.queries.WithTx(tx)
	// Presentation before feedback rows, matching withFeedbackMutation's lock order.
	if _, err := qtx.GetPresentationForUpdate(ctx, db.GetPresentationForUpdateParams{
		ID:            presentationID,
		CoursePhaseID: coursePhaseID,
	}); errors.Is(err, pgx.ErrNoRows) {
		return apiError(404, "presentation_not_found", "Presentation not found", err)
	} else if err != nil {
		return fmt.Errorf("lock presentation: %w", err)
	}
	if err := qtx.ResetPresentationFeedback(ctx, presentationID); err != nil {
		return fmt.Errorf("reset presentation feedback: %w", err)
	}
	if _, err := qtx.ClearFeedbackRelease(ctx, db.ClearFeedbackReleaseParams{
		ID:            presentationID,
		CoursePhaseID: coursePhaseID,
	}); err != nil {
		return fmt.Errorf("clear feedback release: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit feedback reset: %w", err)
	}
	s.hub.Publish(FeedbackEvent{Type: "form.status.changed", PresentationID: presentationID})
	return nil
}
