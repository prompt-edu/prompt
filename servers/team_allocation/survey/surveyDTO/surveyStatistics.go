package surveyDTO

import (
	"github.com/google/uuid"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
)

type PreferenceCount struct {
	Rank  int32 `json:"rank"`
	Count int32 `json:"count"`
}

type TeamPopularityStats struct {
	TeamID           uuid.UUID         `json:"teamId"`
	TeamName         string            `json:"teamName"`
	AvgPreference    *float64          `json:"avgPreference"`
	ResponseCount    int64             `json:"responseCount"`
	PreferenceCounts []PreferenceCount `json:"preferenceCounts"`
}

type SkillDistributionStats struct {
	SkillID     uuid.UUID               `json:"skillId"`
	SkillName   string                  `json:"skillName"`
	LevelCounts map[db.SkillLevel]int64 `json:"levelCounts"`
}

type SurveyStatistics struct {
	// PreferenceMode and TopK tell how to read the team statistics: with top_k a team nobody ranked
	// has no average, and with none there are no preferences at all.
	PreferenceMode              string                   `json:"preferenceMode" enums:"none,top_k,all"`
	TopK                        int                      `json:"topK"`
	RespondentCount             int64                    `json:"respondentCount"`
	TeamPopularityStatistics    []TeamPopularityStats    `json:"teamPopularityStatistics"`
	SkillDistributionStatistics []SkillDistributionStats `json:"skillDistributionStatistics"`
}

func GetSurveyStatisticsDTOFromDBModels(
	respondentCount int64,
	teamAvgRows []db.GetTeamPopularityStatisticsRow,
	teamCountRows []db.GetTeamPreferenceCountsRow,
	skillRows []db.GetSkillDistributionStatisticsRow,
) SurveyStatistics {
	prefCountMap := make(map[uuid.UUID][]PreferenceCount)
	for _, row := range teamCountRows {
		prefCountMap[row.TeamID] = append(prefCountMap[row.TeamID], PreferenceCount{
			Rank:  row.Preference,
			Count: row.Count,
		})
	}

	teamStats := make([]TeamPopularityStats, 0, len(teamAvgRows))
	for _, row := range teamAvgRows {
		var avgPref *float64
		if row.ResponseCount > 0 {
			v := row.AvgPreference
			avgPref = &v
		}
		prefCounts := prefCountMap[row.TeamID]
		if prefCounts == nil {
			prefCounts = []PreferenceCount{}
		}
		teamStats = append(teamStats, TeamPopularityStats{
			TeamID:           row.TeamID,
			TeamName:         row.TeamName,
			AvgPreference:    avgPref,
			ResponseCount:    row.ResponseCount,
			PreferenceCounts: prefCounts,
		})
	}

	skillMap := make(map[uuid.UUID]*SkillDistributionStats)
	var skillOrder []uuid.UUID
	for _, row := range skillRows {
		if _, exists := skillMap[row.SkillID]; !exists {
			skillMap[row.SkillID] = &SkillDistributionStats{
				SkillID:     row.SkillID,
				SkillName:   row.SkillName,
				LevelCounts: make(map[db.SkillLevel]int64),
			}
			skillOrder = append(skillOrder, row.SkillID)
		}
		if row.SkillLevel.Valid {
			skillMap[row.SkillID].LevelCounts[row.SkillLevel.SkillLevel] = row.Count
		}
	}

	skillStats := make([]SkillDistributionStats, 0, len(skillOrder))
	for _, id := range skillOrder {
		skillStats = append(skillStats, *skillMap[id])
	}

	return SurveyStatistics{
		RespondentCount:             respondentCount,
		TeamPopularityStatistics:    teamStats,
		SkillDistributionStatistics: skillStats,
	}
}
