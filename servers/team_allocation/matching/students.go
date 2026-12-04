package matching

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/prompt-edu/prompt-sdk/promptTypes"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching/matchingDTO"
	log "github.com/sirupsen/logrus"
)

const (
	keyGender       = "gender"
	keyNationality  = "nationality"
	keyStudyProgram = "studyProgram"
	keyStudyDegree  = "studyDegree"
	keySemester     = "semester"
	keyDevice       = "device"
	keyLevel        = "level"
	keyTeamSize     = "teamSize"
	SkillKeyPrefix  = "skill:"
	answerKeyPrefix = "answer:"
)

// staticAttributeKeys are always valid constraint keys, even before any student data exists.
var staticAttributeKeys = map[string]bool{
	keyGender: true, keyNationality: true, keyStudyProgram: true, keyStudyDegree: true,
	keySemester: true, keyDevice: true, keyLevel: true, keyTeamSize: true,
}

var levelLabels = []string{"Very bad", "Bad", "OK", "Good", "Very good"}

var scoreLevels = map[string]int{"veryBad": 1, "bad": 2, "ok": 3, "good": 4, "veryGood": 5}

var skillLevels = map[db.SkillLevel]int{
	db.SkillLevelVeryBad: 1, db.SkillLevelBad: 2, db.SkillLevelOk: 3, db.SkillLevelGood: 4, db.SkillLevelVeryGood: 5,
}

var genderLabels = map[string]string{
	"male": "Male", "female": "Female", "diverse": "Diverse", "prefer_not_to_say": "Prefer not to say",
}

// loadStudents reads the phase's participants from core (with the data of earlier phases) and the
// survey answers, and turns them into matching students and the attribute catalog.
func (s *MatchingService) loadStudents(ctx context.Context, authHeader string, coursePhaseID uuid.UUID, config db.MatchingConfig) ([]matchingDTO.MatchingStudent, []matchingDTO.AttributeDef, error) {
	participations, err := s.core.participationsWithResolutions(authHeader, coursePhaseID)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: could not load the participants: %w", ErrCore, err)
	}
	skills, err := s.queries.GetSkillsByCoursePhase(ctx, coursePhaseID)
	if err != nil {
		return nil, nil, fmt.Errorf("could not load the skills: %w", err)
	}
	preferences, err := s.queries.GetTeamPreferencesByCoursePhase(ctx, coursePhaseID)
	if err != nil {
		return nil, nil, fmt.Errorf("could not load the team preferences: %w", err)
	}
	skillResponses, err := s.queries.GetSkillResponsesByCoursePhase(ctx, coursePhaseID)
	if err != nil {
		return nil, nil, fmt.Errorf("could not load the skill responses: %w", err)
	}
	students, attributes := buildStudents(participations, config, skills, preferences, skillResponses)
	return students, attributes, nil
}

type attributeCollector struct {
	defs   map[string]*matchingDTO.AttributeDef
	counts map[string]map[string]int
	labels map[string]map[string]string
}

func newAttributeCollector() *attributeCollector {
	return &attributeCollector{
		defs:   make(map[string]*matchingDTO.AttributeDef),
		counts: make(map[string]map[string]int),
		labels: make(map[string]map[string]string),
	}
}

func (a *attributeCollector) define(key, label, attributeType, source string) {
	if _, ok := a.defs[key]; ok {
		return
	}
	a.defs[key] = &matchingDTO.AttributeDef{Key: key, Label: label, Type: attributeType, Source: source}
	a.counts[key] = make(map[string]int)
	a.labels[key] = make(map[string]string)
}

func (a *attributeCollector) add(student *matchingDTO.MatchingStudent, key, value, label string) {
	if value == "" {
		return
	}
	if !slices.Contains(student.Attributes[key], value) {
		student.Attributes[key] = append(student.Attributes[key], value)
		a.counts[key][value]++
	}
	a.labels[key][value] = label
}

func (a *attributeCollector) catalog() []matchingDTO.AttributeDef {
	defs := make([]matchingDTO.AttributeDef, 0, len(a.defs))
	for key, def := range a.defs {
		values := make([]matchingDTO.AttributeValue, 0, len(a.counts[key]))
		for value, count := range a.counts[key] {
			values = append(values, matchingDTO.AttributeValue{Value: value, Label: a.labels[key][value], Count: count})
		}
		if def.Type == "level" {
			for i, label := range levelLabels {
				if value := strconv.Itoa(i + 1); a.counts[key][value] == 0 {
					values = append(values, matchingDTO.AttributeValue{Value: value, Label: label})
				}
			}
		}
		numeric := def.Type == "level" || def.Type == "number"
		sort.Slice(values, func(i, j int) bool {
			if numeric {
				x, _ := strconv.ParseFloat(values[i].Value, 64)
				y, _ := strconv.ParseFloat(values[j].Value, 64)
				return x < y
			}
			return values[i].Label < values[j].Label
		})
		def.Values = values
		// Keys exist when data exists, except team size and levels: a project can ask for a skill level
		// before any student answered the survey.
		if len(values) > 0 || key == keyTeamSize || def.Type == "level" {
			defs = append(defs, *def)
		}
	}
	sort.Slice(defs, func(i, j int) bool { return attributeOrder(defs[i]) < attributeOrder(defs[j]) })
	return defs
}

func attributeOrder(def matchingDTO.AttributeDef) string {
	rank := map[string]string{keyLevel: "0", keyGender: "1", keyNationality: "2", keyStudyProgram: "3",
		keyStudyDegree: "4", keySemester: "5", keyDevice: "6", keyTeamSize: "9"}
	if r, ok := rank[def.Key]; ok {
		return r
	}
	if strings.HasPrefix(def.Key, SkillKeyPrefix) {
		return "7" + def.Label
	}
	return "8" + def.Label
}

func buildStudents(
	participations []promptTypes.CoursePhaseParticipationWithStudent,
	config db.MatchingConfig,
	skills []db.Skill,
	preferences []db.StudentTeamPreferenceResponse,
	skillResponses []db.StudentSkillResponse,
) ([]matchingDTO.MatchingStudent, []matchingDTO.AttributeDef) {
	collector := newAttributeCollector()
	collector.define(keyGender, "Gender", "category", "profile")
	collector.define(keyNationality, "Nationality", "category", "profile")
	collector.define(keyStudyProgram, "Study program", "category", "profile")
	collector.define(keyStudyDegree, "Study degree", "category", "profile")
	collector.define(keySemester, "Semester", "number", "profile")
	collector.define(keyDevice, "Devices", "multi", "phase")
	levelSource := "phase"
	if config.LevelSource == levelSourceApplication {
		levelSource = "application"
	}
	if config.LevelSource != levelSourceNone {
		collector.define(keyLevel, "Level", "level", levelSource)
	}
	collector.define(keyTeamSize, "Team size", "number", "phase")

	skillsActive := config.SurveyEnabled && config.SkillsEnabled
	if skillsActive {
		for _, skill := range skills {
			collector.define(SkillKeyPrefix+skill.ID.String(), skill.Name, "level", "survey")
		}
	}

	preferencesByStudent := make(map[uuid.UUID][]matchingDTO.TeamPreference)
	submitted := make(map[uuid.UUID]bool)
	for _, preference := range preferences {
		submitted[preference.CourseParticipationID] = true
		preferencesByStudent[preference.CourseParticipationID] = append(preferencesByStudent[preference.CourseParticipationID],
			matchingDTO.TeamPreference{TeamID: preference.TeamID, Rank: int(preference.Preference)})
	}
	skillsByStudent := make(map[uuid.UUID][]db.StudentSkillResponse)
	for _, response := range skillResponses {
		submitted[response.CourseParticipationID] = true
		skillsByStudent[response.CourseParticipationID] = append(skillsByStudent[response.CourseParticipationID], response)
	}
	usePreferences := config.SurveyEnabled && config.PreferenceMode != PreferenceNone

	levels := computeLevels(participations, config.LevelSource)

	students := make([]matchingDTO.MatchingStudent, 0, len(participations))
	for _, participation := range participations {
		profile := participation.Student
		student := matchingDTO.MatchingStudent{
			CourseParticipationID: participation.CourseParticipationID,
			StudentID:             profile.ID,
			FirstName:             profile.FirstName,
			LastName:              profile.LastName,
			Email:                 profile.Email,
			Gender:                optionalString(string(profile.Gender)),
			Nationality:           optionalString(profile.Nationality),
			StudyProgram:          optionalString(profile.StudyProgram),
			StudyDegree:           optionalString(string(profile.StudyDegree)),
			Level:                 levels[participation.CourseParticipationID],
			SurveySubmitted:       submitted[participation.CourseParticipationID],
			Preferences:           []matchingDTO.TeamPreference{},
			Attributes:            make(map[string][]string),
		}
		if profile.CurrentSemester.Valid {
			semester := int(profile.CurrentSemester.Int32)
			student.Semester = &semester
		}
		if usePreferences && preferencesByStudent[student.CourseParticipationID] != nil {
			student.Preferences = preferencesByStudent[student.CourseParticipationID]
		}

		gender := string(profile.Gender)
		collector.add(&student, keyGender, gender, labelOr(genderLabels[gender], gender))
		collector.add(&student, keyNationality, profile.Nationality, profile.Nationality)
		collector.add(&student, keyStudyProgram, profile.StudyProgram, profile.StudyProgram)
		degree := string(profile.StudyDegree)
		collector.add(&student, keyStudyDegree, degree, capitalize(degree))
		if student.Semester != nil {
			semester := strconv.Itoa(*student.Semester)
			collector.add(&student, keySemester, semester, semester)
		}
		for _, device := range stringList(participation.PrevData["devices"]) {
			collector.add(&student, keyDevice, device, device)
		}
		if student.Level > 0 {
			collector.add(&student, keyLevel, strconv.Itoa(student.Level), levelLabels[student.Level-1])
		}
		if skillsActive {
			for _, response := range skillsByStudent[student.CourseParticipationID] {
				if level := skillLevels[response.SkillLevel]; level > 0 {
					collector.add(&student, SkillKeyPrefix+response.SkillID.String(), strconv.Itoa(level), levelLabels[level-1])
				}
			}
		}
		addApplicationAnswers(collector, &student, participation)

		students = append(students, student)
	}

	catalog := collector.catalog()
	// Every student carries every key of the catalog, so the client never has to check for a key.
	for i := range students {
		for _, def := range catalog {
			if def.Key != keyTeamSize && students[i].Attributes[def.Key] == nil {
				students[i].Attributes[def.Key] = []string{}
			}
		}
	}
	return students, catalog
}

func addApplicationAnswers(collector *attributeCollector, student *matchingDTO.MatchingStudent, participation promptTypes.CoursePhaseParticipationWithStudent) {
	rawAnswers, ok := participation.PrevData["applicationAnswers"]
	if !ok || rawAnswers == nil {
		return
	}
	_, multiSelect, err := promptTypes.ReadApplicationAnswersFromMetaData(rawAnswers)
	if err != nil {
		log.WithError(err).WithField("courseParticipationID", participation.CourseParticipationID).
			Warn("could not read the application answers, skipping them for matching")
		return
	}
	for _, answer := range multiSelect {
		// Core exports only the question's access key today; prefer the id once core sends it.
		ref := answer.Key
		if answer.QuestionID != uuid.Nil {
			ref = answer.QuestionID.String()
		}
		if ref == "" {
			continue
		}
		key := answerKeyPrefix + ref
		title := answer.Title
		if title == "" {
			title = answer.Key
		}
		collector.define(key, title, "multi", "application")
		for _, value := range answer.Answer {
			collector.add(student, key, value, value)
		}
	}
}

// computeLevels gives every student a level from 1 (very bad) to 5 (very good), or 0 when unknown.
// For the application score it is the cohort quintile, so the levels spread over the whole scale
// whatever range the scores use.
func computeLevels(participations []promptTypes.CoursePhaseParticipationWithStudent, levelSource string) map[uuid.UUID]int {
	levels := make(map[uuid.UUID]int, len(participations))
	switch levelSource {
	case levelSourceAssessment:
		for _, participation := range participations {
			if value, ok := participation.PrevData["scoreLevel"].(string); ok {
				levels[participation.CourseParticipationID] = scoreLevels[value]
			}
		}
	case levelSourceApplication:
		scores := make(map[uuid.UUID]float64)
		sorted := make([]float64, 0, len(participations))
		for _, participation := range participations {
			if score, ok := number(participation.PrevData["score"]); ok {
				scores[participation.CourseParticipationID] = score
				sorted = append(sorted, score)
			}
		}
		sort.Float64s(sorted)
		for id, score := range scores {
			below := sort.SearchFloat64s(sorted, score)
			levels[id] = 1 + below*5/len(sorted)
		}
	}
	return levels
}

func number(value any) (float64, bool) {
	switch v := value.(type) {
	case float64:
		return v, !math.IsNaN(v)
	case int:
		return float64(v), true
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		return parsed, err == nil && !math.IsNaN(parsed)
	}
	return 0, false
}

func stringList(value any) []string {
	items, ok := value.([]any)
	if !ok {
		return nil
	}
	result := make([]string, 0, len(items))
	for _, item := range items {
		if s, ok := item.(string); ok && s != "" {
			result = append(result, s)
		}
	}
	return result
}

func optionalString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func labelOr(label, fallback string) string {
	if label == "" {
		return fallback
	}
	return label
}

func capitalize(value string) string {
	if value == "" {
		return value
	}
	return strings.ToUpper(value[:1]) + value[1:]
}
