package presentation

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFetchOwnTeamIDTellsUnplacedStudentsApartFromAMissingConnection(t *testing.T) {
	phaseID, participationID, teamID := uuid.New(), uuid.New(), uuid.New()
	tests := []struct {
		name       string
		allocation string
		connected  bool
		code       string
	}{
		{"placed", `{"teamAllocation":"` + teamID.String() + `"}`, true, ""},
		{"not placed yet", `{"teamAllocation":null}`, true, "team_not_assigned"},
		{"no allocation connected", "", false, "team_not_resolved"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var core *httptest.Server
			core = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path == "/api/course_phases/"+phaseID.String()+"/participations/self" {
					resolutions := `[]`
					if test.connected {
						resolutions = `[{"dtoName":"teamAllocation","baseURL":"` + core.URL + `","endpointPath":"allocation","coursePhaseID":"` + uuid.NewString() + `"}]`
					}
					_, _ = w.Write([]byte(`{"courseParticipationID":"` + participationID.String() + `","resolutions":` + resolutions + `}`))
					return
				}
				_, _ = w.Write([]byte(test.allocation))
			}))
			defer core.Close()

			service := &Service{coreURL: core.URL}
			got, err := service.fetchOwnTeamID("Bearer test", phaseID, participationID)
			if test.code == "" {
				require.NoError(t, err)
				assert.Equal(t, teamID, got)
				return
			}
			var apiErr *APIError
			require.True(t, errors.As(err, &apiErr), "got %v", err)
			assert.Equal(t, http.StatusConflict, apiErr.Status)
			assert.Equal(t, test.code, apiErr.Code)
		})
	}
}
