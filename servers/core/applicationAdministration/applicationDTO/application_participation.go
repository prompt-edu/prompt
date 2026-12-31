package applicationDTO

import (
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/prompt-edu/prompt/servers/core/coursePhase/coursePhaseParticipation/coursePhaseParticipationDTO"
	db "github.com/prompt-edu/prompt/servers/core/db/sqlc"
	"github.com/prompt-edu/prompt/servers/core/meta"
	"github.com/prompt-edu/prompt/servers/core/student/studentDTO"
)

type ApplicationParticipation struct {
	CoursePhaseID         uuid.UUID          `json:"coursePhaseID"`
	CourseParticipationID uuid.UUID          `json:"courseParticipationID"`
	PassStatus            string             `json:"passStatus"`
	RestrictedData        meta.MetaData      `json:"restrictedData"`
	Student               studentDTO.Student `json:"student"`
	Score                 pgtype.Int4        `json:"score" swaggertype:"integer"`
}

func GetAllCPPsForCoursePhaseDTOFromDBModel(model db.GetAllApplicationParticipationsRow) (ApplicationParticipation, error) {
	restrictedData, err := meta.GetMetaDataDTOFromDBModel(model.RestrictedData)
	if err != nil {
		return ApplicationParticipation{}, fmt.Errorf("failed to create Application DTO from DB model: %w", err)
	}

	return ApplicationParticipation{
		CoursePhaseID:         model.CoursePhaseID,
		CourseParticipationID: model.CourseParticipationID,
		PassStatus:            coursePhaseParticipationDTO.GetPassStatusString(model.PassStatus),
		RestrictedData:        restrictedData,
		Student:               studentDTO.GetStudentDTOFromApplicationParticipation(model),
		Score:                 model.Score,
	}, nil
}
