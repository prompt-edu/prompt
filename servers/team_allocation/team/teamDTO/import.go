package teamDTO

import "github.com/prompt-edu/prompt/servers/team_allocation/matching/matchingDTO"

type TeamImportRequest struct {
	CSV string `json:"csv"`
}

// TeamImportError is an error or a warning about one line of the file, the header is line 1.
type TeamImportError struct {
	Line    int    `json:"line"`
	Message string `json:"message"`
}

// TeamImportProject is the preview of one row: the project and the constraints it gets.
type TeamImportProject struct {
	Line        int                           `json:"line"`
	Name        string                        `json:"name"`
	Exists      bool                          `json:"exists"`
	Constraints []matchingDTO.ConstraintInput `json:"constraints"`
}

type TeamImportResult struct {
	Created     int                 `json:"created"`
	Updated     int                 `json:"updated"`
	Constraints int                 `json:"constraints"`
	Errors      []TeamImportError   `json:"errors"`
	Warnings    []TeamImportError   `json:"warnings"`
	Projects    []TeamImportProject `json:"projects"`
}
