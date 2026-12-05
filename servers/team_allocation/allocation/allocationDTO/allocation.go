package allocationDTO

import "github.com/google/uuid"

// Allocation is a participant's team. A participant without a team gets null, which
// promptSDK.ResolveParticipation treats as "no value" instead of failing like it does on a 404.
type Allocation struct {
	TeamAllocation *uuid.UUID `json:"teamAllocation"`
}
