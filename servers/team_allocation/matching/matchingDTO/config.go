package matchingDTO

import (
	"time"

	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
)

type MailTemplate struct {
	Subject string `json:"subject"`
	Content string `json:"content"`
}

type MatchingConfigInput struct {
	SurveyEnabled        bool         `json:"surveyEnabled"`
	PreferenceMode       string       `json:"preferenceMode" enums:"none,top_k,all"`
	TopK                 int          `json:"topK"`
	SkillsEnabled        bool         `json:"skillsEnabled"`
	PreferenceWeight     int          `json:"preferenceWeight"`
	ConstraintWeight     int          `json:"constraintWeight"`
	WaitlistAllowed      bool         `json:"waitlistAllowed"`
	SeatPriority         string       `json:"seatPriority" enums:"level,lot"`
	ShowWaitlistPosition bool         `json:"showWaitlistPosition"`
	LevelSource          string       `json:"levelSource" enums:"assessment,application,none"`
	CardAttributes       []string     `json:"cardAttributes"`
	TimeLimitSeconds     int          `json:"timeLimitSeconds"`
	PublishMail          MailTemplate `json:"publishMail"`
	ChangeMail           MailTemplate `json:"changeMail"`
}

type MatchingConfig struct {
	MatchingConfigInput
	LotSeed   int64     `json:"lotSeed"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func MatchingConfigFromDB(c db.MatchingConfig) MatchingConfig {
	cardAttributes := c.CardAttributes
	if cardAttributes == nil {
		cardAttributes = []string{}
	}
	return MatchingConfig{
		MatchingConfigInput: MatchingConfigInput{
			SurveyEnabled:        c.SurveyEnabled,
			PreferenceMode:       c.PreferenceMode,
			TopK:                 int(c.TopK),
			SkillsEnabled:        c.SkillsEnabled,
			PreferenceWeight:     int(c.PreferenceWeight),
			ConstraintWeight:     int(c.ConstraintWeight),
			WaitlistAllowed:      c.WaitlistAllowed,
			SeatPriority:         c.SeatPriority,
			ShowWaitlistPosition: c.ShowWaitlistPosition,
			LevelSource:          c.LevelSource,
			CardAttributes:       cardAttributes,
			TimeLimitSeconds:     int(c.TimeLimitSeconds),
			PublishMail:          MailTemplate{Subject: c.PublishMailSubject, Content: c.PublishMailContent},
			ChangeMail:           MailTemplate{Subject: c.ChangeMailSubject, Content: c.ChangeMailContent},
		},
		LotSeed:   c.LotSeed,
		UpdatedAt: c.UpdatedAt.Time,
	}
}
