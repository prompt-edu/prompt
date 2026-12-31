package actionItemDTO

import (
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

type PreviousAssessment struct {
	CoursePhaseID uuid.UUID          `json:"coursePhaseID"`
	CompletedAt   pgtype.Timestamptz `json:"completedAt" swaggertype:"string"`
	ActionItems   []ActionItem       `json:"actionItems"`
}
