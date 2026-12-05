package matchingDTO

import (
	"time"

	"github.com/google/uuid"
)

type SaveResult struct {
	SavedVersion int64     `json:"savedVersion"`
	LastSavedAt  time.Time `json:"lastSavedAt"`
	Allocations  int       `json:"allocations"`
	Waitlist     int       `json:"waitlist"`
}

type PublishPreview struct {
	FirstPublish   bool `json:"firstPublish"`
	UnsavedChanges int  `json:"unsavedChanges"`
	// Mails counts the emails a publish with mails on would send now, failed ones from before included.
	Mails            int         `json:"mails"`
	NewlyPlaced      int         `json:"newlyPlaced"`
	ChangedTeam      int         `json:"changedTeam"`
	Removed          int         `json:"removed"`
	Waitlisted       int         `json:"waitlisted"`
	Unchanged        int         `json:"unchanged"`
	Unplaced         int         `json:"unplaced"`
	RemovedButPassed []uuid.UUID `json:"removedButPassed"`
}

type PublishRequest struct {
	SendMail bool `json:"sendMail"`
}

type PublishResult struct {
	PublishedAt  time.Time `json:"publishedAt"`
	Mailed       int       `json:"mailed"`
	MailFailures int       `json:"mailFailures"`
	Passed       int       `json:"passed"`
}

type WaitlistCloseResult struct {
	Failed int `json:"failed"`
}

type WaitlistEntry struct {
	CourseParticipationID uuid.UUID `json:"courseParticipationId"`
	Position              int       `json:"position"`
	ManuallyMoved         bool      `json:"manuallyMoved"`
}

type PlacementMember struct {
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
}

type PlacementTeam struct {
	ID      uuid.UUID         `json:"id"`
	Name    string            `json:"name"`
	Members []PlacementMember `json:"members"`
}

type MyPlacement struct {
	Published     bool           `json:"published"`
	SurveyEnabled bool           `json:"surveyEnabled"`
	Status        string         `json:"status" enums:"team,waitlist,none"`
	Team          *PlacementTeam `json:"team"`
	// WaitlistPosition and WaitlistTotal are null when the phase hides waitlist positions.
	WaitlistPosition *int `json:"waitlistPosition"`
	WaitlistTotal    *int `json:"waitlistTotal"`
}
