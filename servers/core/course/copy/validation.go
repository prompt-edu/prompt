package copy

import (
	"errors"

	"github.com/prompt-edu/prompt/servers/core/course"
	"github.com/prompt-edu/prompt/servers/core/course/copy/courseCopyDTO"
	db "github.com/prompt-edu/prompt/servers/core/db/sqlc"
)

func validateCopyCourseRequest(c courseCopyDTO.CopyCourseRequest) error {
	if err := course.ValidateCourseIdentifier(c.Name, c.SemesterTag.String); err != nil {
		return err
	}
	switch c.CourseType {
	case "", db.CourseTypeLecture, db.CourseTypeSeminar, db.CourseTypePracticalcourse:
		return nil
	default:
		errorMessage := "invalid course type"
		return errors.New(errorMessage)
	}
}
