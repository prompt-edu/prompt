package teamDTO

type TeamImportRequest struct {
	CSV string `json:"csv"`
}

type TeamImportError struct {
	Line    int    `json:"line"`
	Message string `json:"message"`
}

type TeamImportResult struct {
	Created     int               `json:"created"`
	Updated     int               `json:"updated"`
	Constraints int               `json:"constraints"`
	Errors      []TeamImportError `json:"errors"`
}
