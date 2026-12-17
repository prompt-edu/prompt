package matching

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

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
	AnswerKeyPrefix = "answer:"
)

// staticAttributeKeys are always valid constraint keys, even before any student data exists.
var staticAttributeKeys = map[string]bool{
	keyGender: true, keyNationality: true, keyStudyProgram: true, keyStudyDegree: true,
	keySemester: true, keyDevice: true, keyLevel: true, keyTeamSize: true,
}

// Text answers longer than this stay on the students but are not offered as catalog values.
const maxListedTextLength = 100

const studyProgramOther = "Other"

var levelLabels = []string{"Very bad", "Bad", "OK", "Good", "Very good"}

var scoreLevels = map[string]int{"veryBad": 1, "bad": 2, "ok": 3, "good": 4, "veryGood": 5}

var skillLevels = map[db.SkillLevel]int{
	db.SkillLevelVeryBad: 1, db.SkillLevelBad: 2, db.SkillLevelOk: 3, db.SkillLevelGood: 4, db.SkillLevelVeryGood: 5,
}

var genderLabels = map[string]string{
	"male": "Male", "female": "Female", "diverse": "Diverse", "prefer_not_to_say": "Prefer not to say",
}

// loadStudents reads the phase's participants from core (with the data of earlier phases), the
// exported application questions and the survey answers, and turns them into matching students and
// the attribute catalog.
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
	questions, err := s.core.exportedQuestions(authHeader, coursePhaseID)
	if err != nil {
		log.WithError(err).Warn("could not load the exported application questions, listing only the answered ones")
	}
	students, attributes, renames := buildStudents(participations, config, skills, preferences, skillResponses, s.studyProgramNames(authHeader), questions)
	if err := s.moveAnswerKeys(ctx, coursePhaseID, renames); err != nil {
		return nil, nil, err
	}
	return students, attributes, nil
}

// studyProgramNames maps the lower case names and short names of core's study programs to their
// names. It is nil when core does not answer or lists none, and the students keep their own values.
func (s *MatchingService) studyProgramNames(authHeader string) map[string]string {
	programs, err := s.core.studyPrograms(authHeader)
	if err != nil {
		log.WithError(err).Warn("could not load the study programs, keeping the students' own values")
		return nil
	}
	names := make(map[string]string, 2*len(programs))
	for _, program := range programs {
		names[strings.ToLower(strings.TrimSpace(program.Name))] = program.Name
	}
	for _, program := range programs {
		short := strings.ToLower(strings.TrimSpace(program.ShortName))
		if _, taken := names[short]; short != "" && !taken {
			names[short] = program.Name
		}
	}
	delete(names, "")
	if len(names) == 0 {
		return nil
	}
	return names
}

func canonicalStudyProgram(names map[string]string, value string) string {
	trimmed := strings.TrimSpace(value)
	switch {
	case names == nil:
		return value
	case trimmed == "":
		return ""
	}
	if name, ok := names[strings.ToLower(trimmed)]; ok {
		return name
	}
	return studyProgramOther
}

// moveAnswerKeys points stored constraints and card attributes that name a question by its access
// key at the question's id, when core sends both.
func (s *MatchingService) moveAnswerKeys(ctx context.Context, coursePhaseID uuid.UUID, renames map[string]string) error {
	if len(renames) == 0 {
		return nil
	}
	params := db.RewriteMatchingAttributeKeysParams{CoursePhaseID: coursePhaseID}
	for oldKey, newKey := range renames {
		params.OldKeys = append(params.OldKeys, oldKey)
		params.NewKeys = append(params.NewKeys, newKey)
	}
	if err := s.queries.RewriteMatchingAttributeKeys(ctx, params); err != nil {
		return fmt.Errorf("could not point the constraints at the question ids: %w", err)
	}
	return nil
}

// CopiedAnswerKeys maps the answer keys of a phase to those of its copy. Core gives the questions of
// a copied application new ids, so a question is paired with the one of the same order, title and
// type. A question without exactly one such counterpart gets no entry.
func (s *MatchingService) CopiedAnswerKeys(authHeader string, sourceCoursePhaseID, targetCoursePhaseID uuid.UUID) (map[string]string, error) {
	source, err := s.core.exportedQuestions(authHeader, sourceCoursePhaseID)
	if err != nil {
		return nil, fmt.Errorf("could not load the questions of the source phase: %w", err)
	}
	target, err := s.core.exportedQuestions(authHeader, targetCoursePhaseID)
	if err != nil {
		return nil, fmt.Errorf("could not load the questions of the target phase: %w", err)
	}
	return pairAnswerKeys(source, target), nil
}

func pairAnswerKeys(source, target []exportedQuestion) map[string]string {
	type look struct {
		order               int32
		title, questionType string
	}
	lookOf := func(question exportedQuestion) look {
		return look{question.OrderNum, question.Title, question.Type}
	}
	counterparts := make(map[look]uuid.UUID, len(target))
	for _, question := range target {
		if _, taken := counterparts[lookOf(question)]; taken {
			// Two questions that look the same cannot be told apart, so neither is a counterpart
			counterparts[lookOf(question)] = uuid.Nil
			continue
		}
		counterparts[lookOf(question)] = question.QuestionID
	}
	keys := make(map[string]string, len(source))
	for _, question := range source {
		if id := counterparts[lookOf(question)]; id != uuid.Nil {
			keys[AnswerKeyPrefix+question.QuestionID.String()] = AnswerKeyPrefix + id.String()
		}
	}
	return keys
}

type attributeCollector struct {
	defs   map[string]*matchingDTO.AttributeDef
	counts map[string]map[string]int
	labels map[string]map[string]string
	// renames maps answer keys by access key to answer keys by question id, "" when one access key
	// names two questions.
	renames map[string]string
}

func newAttributeCollector() *attributeCollector {
	return &attributeCollector{
		defs:    make(map[string]*matchingDTO.AttributeDef),
		counts:  make(map[string]map[string]int),
		labels:  make(map[string]map[string]string),
		renames: make(map[string]string),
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
	// The first spelling names the value, like the first "Munich" of "munich" and "MUNICH".
	if _, ok := a.labels[key][value]; !ok {
		a.labels[key][value] = label
	}
}

func (a *attributeCollector) catalog() []matchingDTO.AttributeDef {
	defs := make([]matchingDTO.AttributeDef, 0, len(a.defs))
	for key, def := range a.defs {
		values := make([]matchingDTO.AttributeValue, 0, len(a.counts[key]))
		for value, count := range a.counts[key] {
			// Free text like a motivation would flood the value picker.
			if isTextAnswer(*def) && utf8.RuneCountInString(value) > maxListedTextLength {
				continue
			}
			values = append(values, matchingDTO.AttributeValue{Value: value, Label: a.labels[key][value], Count: count})
		}
		if def.Type == "level" {
			for i, label := range levelLabels {
				if value := strconv.Itoa(i + 1); a.counts[key][value] == 0 {
					values = append(values, matchingDTO.AttributeValue{Value: value, Label: label})
				}
			}
		}
		numeric := def.Type == "level" || def.Type == "number" || def.Type == "language"
		sort.Slice(values, func(i, j int) bool {
			if numeric {
				x, _ := strconv.ParseFloat(values[i].Value, 64)
				y, _ := strconv.ParseFloat(values[j].Value, 64)
				return x < y
			}
			return values[i].Label < values[j].Label
		})
		def.Values = values
		// Keys exist when data exists, except team size, levels and application questions: a project can
		// ask for a skill level or an answer before any student gave one.
		if len(a.counts[key]) > 0 || key == keyTeamSize || def.Type == "level" || def.Source == "application" {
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

// buildStudents also returns the answer keys to move from access keys to question ids. Without
// studyPrograms the students keep their own study program values. The questions put the exported
// application questions into the catalog before any student answered them.
func buildStudents(
	participations []promptTypes.CoursePhaseParticipationWithStudent,
	config db.MatchingConfig,
	skills []db.Skill,
	preferences []db.StudentTeamPreferenceResponse,
	skillResponses []db.StudentSkillResponse,
	studyPrograms map[string]string,
	questions []exportedQuestion,
) ([]matchingDTO.MatchingStudent, []matchingDTO.AttributeDef, map[string]string) {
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
	for _, question := range questions {
		collector.defineQuestion(question)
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
		studyProgram := canonicalStudyProgram(studyPrograms, profile.StudyProgram)
		student := matchingDTO.MatchingStudent{
			CourseParticipationID: participation.CourseParticipationID,
			StudentID:             profile.ID,
			FirstName:             profile.FirstName,
			LastName:              profile.LastName,
			Email:                 profile.Email,
			Gender:                optionalString(string(profile.Gender)),
			Nationality:           optionalString(profile.Nationality),
			StudyProgram:          optionalString(studyProgram),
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
		collector.add(&student, keyStudyProgram, studyProgram, studyProgram)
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
	collector.detectLanguageQuestions(students)

	catalog := collector.catalog()
	// Every student carries every key of the catalog, so the client never has to check for a key.
	for i := range students {
		for _, def := range catalog {
			if def.Key != keyTeamSize && students[i].Attributes[def.Key] == nil {
				students[i].Attributes[def.Key] = []string{}
			}
		}
	}
	renames := make(map[string]string, len(collector.renames))
	for oldKey, newKey := range collector.renames {
		if newKey != "" {
			renames[oldKey] = newKey
		}
	}
	return students, catalog, renames
}

func addApplicationAnswers(collector *attributeCollector, student *matchingDTO.MatchingStudent, participation promptTypes.CoursePhaseParticipationWithStudent) {
	rawAnswers, ok := participation.PrevData["applicationAnswers"]
	if !ok || rawAnswers == nil {
		return
	}
	texts, multiSelect, err := promptTypes.ReadApplicationAnswersFromMetaData(rawAnswers)
	if err != nil {
		log.WithError(err).WithField("courseParticipationID", participation.CourseParticipationID).
			Warn("could not read the application answers, skipping them for matching")
		return
	}
	for _, answer := range multiSelect {
		key, title := collector.answerAttribute(answer.QuestionID, answer.Key, answer.Title)
		if key == "" {
			continue
		}
		collector.define(key, title, "multi", "application")
		for _, value := range answer.Answer {
			collector.add(student, key, value, value)
		}
	}
	for _, answer := range texts {
		key, title := collector.answerAttribute(answer.QuestionID, answer.Key, answer.Title)
		value := strings.TrimSpace(answer.Answer)
		if key == "" || value == "" {
			continue
		}
		collector.define(key, title, "category", "application")
		// Matching compares the lower case form, so "Munich" and "munich" are one value.
		collector.add(student, key, strings.ToLower(value), value)
	}
}

// defineQuestion adds an exported application question with the options core lists for it, so it
// is a catalog attribute before any student answered it.
func (a *attributeCollector) defineQuestion(question exportedQuestion) {
	// A question without a title takes its label from the access key of its answers
	if question.Title == "" {
		return
	}
	key := AnswerKeyPrefix + question.QuestionID.String()
	if question.Type != "multiselect" {
		a.define(key, question.Title, "category", "application")
		return
	}
	a.define(key, question.Title, "multi", "application")
	for _, option := range question.Options {
		a.counts[key][option], a.labels[key][option] = 0, option
	}
}

// answerAttribute returns the key and label of an application question. The question id is the
// reference. An answer from a core that exports no id falls back to the access key, and the pair is
// kept to move stored keys over.
func (a *attributeCollector) answerAttribute(questionID uuid.UUID, accessKey, title string) (string, string) {
	ref := accessKey
	if questionID != uuid.Nil {
		ref = questionID.String()
		if accessKey != "" {
			oldKey, newKey := AnswerKeyPrefix+accessKey, AnswerKeyPrefix+ref
			if known, ok := a.renames[oldKey]; ok && known != newKey {
				newKey = ""
			}
			a.renames[oldKey] = newKey
		}
	}
	if ref == "" {
		return "", ""
	}
	if title == "" {
		title = accessKey
	}
	return AnswerKeyPrefix + ref, title
}

func isTextAnswer(def matchingDTO.AttributeDef) bool {
	return def.Type == "category" && def.Source == "application"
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
