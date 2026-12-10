package teamDTO

// UpdateTeamRequest replaces the team's name and sizes. A missing size clears it, a missing
// description keeps it.
type UpdateTeamRequest struct {
	NewTeamName string  `json:"newTeamName"`
	MinSize     *int    `json:"minSize"`
	MaxSize     *int    `json:"maxSize"`
	Description *string `json:"description"`
}
