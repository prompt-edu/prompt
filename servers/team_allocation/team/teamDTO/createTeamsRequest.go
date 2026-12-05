package teamDTO

// CreateTeamsRequest creates one team per name. The sizes and the description, when given, apply to
// every created team.
type CreateTeamsRequest struct {
	TeamNames   []string `json:"teamNames"`
	MinSize     *int     `json:"minSize"`
	MaxSize     *int     `json:"maxSize"`
	Description string   `json:"description"`
}
