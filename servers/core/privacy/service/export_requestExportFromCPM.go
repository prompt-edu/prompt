package service

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/prompt-edu/prompt-sdk/tracing"
	"io"
	"net/http"
	"time"

	sdk "github.com/prompt-edu/prompt-sdk/promptTypes"
	log "github.com/sirupsen/logrus"
)

const cpmExportRequestTimeout = 5 * time.Minute

func RequestExportFromCPM(ctx context.Context, exportDoc ServiceExportRequest, authHeader string) ExportResult {
	requestBody := sdk.PrivacyDataExportRequest{
		PreSignedURL: exportDoc.PresignedUploadURL,
	}

	marshalledBody, err := json.Marshal(requestBody)
	if err != nil {
		log.WithError(err).Error("failed to marshal export request")
		return Failed
	}

	req, err := http.NewRequestWithContext(ctx, "POST", exportDoc.APIURL, bytes.NewBuffer(marshalledBody))
	if err != nil {
		log.WithError(err).Error("failed to create export request")
		return Failed
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", authHeader)

	client := tracing.NewHTTPClient(cpmExportRequestTimeout)
	resp, err := client.Do(req)
	if err != nil {
		log.WithError(err).WithField("target", exportDoc.APIURL).Error("failed to call CPM export endpoint")
		return Failed
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			log.Error(err)
		}
	}()

	switch resp.StatusCode {
	case http.StatusOK:
		return Successful
	case http.StatusNoContent:
		return SuccessfulNoData
	default:
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		log.WithField("target", exportDoc.APIURL).Errorf("CPM export endpoint returned unexpected status %d: %s", resp.StatusCode, string(body))
		return Failed
	}
}
