package coursePhaseParticipationDTO

import (
	"fmt"
	"github.com/google/uuid"
	db "github.com/prompt-edu/prompt/servers/core/db/sqlc"
	"github.com/prompt-edu/prompt/servers/core/meta"
)

type CreateCoursePhaseParticipation struct {
	CourseParticipationID uuid.UUID      `json:"courseParticipationID"`
	CoursePhaseID         uuid.UUID      `json:"coursePhaseID"`
	PassStatus            *db.PassStatus `json:"passStatus"`
	RestrictedData        meta.MetaData  `json:"restrictedData"`
	StudentReadableData   meta.MetaData  `json:"studentReadableData"`
}

func (c CreateCoursePhaseParticipation) GetDBModel() (db.CreateOrUpdateCoursePhaseParticipationParams, error) {
	restrictedDataBytes, err := c.RestrictedData.GetDBModel()
	if err != nil {
		return db.CreateOrUpdateCoursePhaseParticipationParams{}, fmt.Errorf("failed to create CoursePhaseParticipation DB model from DTO: %w", err)
	}

	studentReadableDataBytes, err := c.StudentReadableData.GetDBModel()
	if err != nil {
		return db.CreateOrUpdateCoursePhaseParticipationParams{}, fmt.Errorf("failed to create CoursePhaseParticipation DB model from DTO: %w", err)
	}

	return db.CreateOrUpdateCoursePhaseParticipationParams{
		CourseParticipationID: c.CourseParticipationID,
		CoursePhaseID:         c.CoursePhaseID,
		PassStatus:            GetPassStatusDBModel(c.PassStatus),
		RestrictedData:        restrictedDataBytes,
		StudentReadableData:   studentReadableDataBytes,
	}, nil

}
