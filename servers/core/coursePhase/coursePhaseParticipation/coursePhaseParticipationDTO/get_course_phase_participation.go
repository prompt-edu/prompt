package coursePhaseParticipationDTO

import (
	"fmt"
	"github.com/google/uuid"
	db "github.com/prompt-edu/prompt/servers/core/db/sqlc"
	"github.com/prompt-edu/prompt/servers/core/meta"
)

type GetCoursePhaseParticipation struct {
	CourseParticipationID uuid.UUID     `json:"courseParticipationID"`
	CoursePhaseID         uuid.UUID     `json:"coursePhaseID"`
	PassStatus            string        `json:"passStatus"`
	RestrictedData        meta.MetaData `json:"restrictedData"`
	StudentReadableData   meta.MetaData `json:"studentReadableData"`
}

func GetCoursePhaseParticipationDTOFromDBModel(model db.CoursePhaseParticipation) (GetCoursePhaseParticipation, error) {
	restrictedData, err := meta.GetMetaDataDTOFromDBModel(model.RestrictedData)
	if err != nil {
		return GetCoursePhaseParticipation{}, fmt.Errorf("failed to create CoursePhaseParticipation DTO from DB model: %w", err)
	}

	studentReadableData, err := meta.GetMetaDataDTOFromDBModel(model.StudentReadableData)
	if err != nil {
		return GetCoursePhaseParticipation{}, fmt.Errorf("failed to create CoursePhaseParticipation DTO from DB model: %w", err)
	}

	return GetCoursePhaseParticipation{
		CourseParticipationID: model.CourseParticipationID,
		CoursePhaseID:         model.CoursePhaseID,
		PassStatus:            GetPassStatusString(model.PassStatus),
		RestrictedData:        restrictedData,
		StudentReadableData:   studentReadableData,
	}, nil
}
