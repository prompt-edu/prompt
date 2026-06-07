package service

import (
	"context"

	sdk "github.com/prompt-edu/prompt-sdk/keycloakTokenVerifier"
	log "github.com/sirupsen/logrus"
)

func ExecuteCoreDeletion(ctx context.Context, subject sdk.SubjectIdentifiers) error {
	// TODO: delete the subject's core-owned data: student row, course enrollments,
	// instructor notes, application data, uploaded application files in S3.
	log.WithField("user_id", subject.UserID).Warn("ExecuteCoreDeletion: not yet implemented")
	return nil
}
