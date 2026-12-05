package teams

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching/matchingDTO"
	"github.com/prompt-edu/prompt/servers/team_allocation/team/teamDTO"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
)

// The CSV format is documented for lecturers in docs/user/team_allocation_projects.md.

// Soft constraints from a CSV get the same default weight as the database column.
const importedConstraintWeight = 10

// A skill in the skills column without a level means at least Good.
const defaultSkillLevel = 4

// Messages list at most this many valid values.
const maxListedValues = 12

// The size of the file and of the answer is bounded, whatever the file holds.
const (
	maxImportColumns  = 100
	maxImportItems    = 200 // values in the cells of one column group, as many as an "in" constraint takes
	maxImportProblems = 100 // errors, and separately warnings
	maxEchoedLength   = 100 // characters of a header or cell quoted in a message
)

type columnKind int

const (
	kindAttribute columnKind = iota
	kindCountryList
	kindSkills
)

// importGroup is one constraint column, or several columns with the same header merged into a list.
type importGroup struct {
	header    string // as written in the file, for messages
	kind      columnKind
	soft      bool
	attribute matchingDTO.AttributeDef
	// open attributes, like devices or answers, may name a value no student has yet
	open  bool
	cells []int
	count int // the count column, -1 without one
}

type importLayout struct {
	name, description, minSize, maxSize int // -1 without the column
	groups                              []*importGroup
}

type importRow struct {
	line        int
	name        string
	description *string // nil keeps the current one
	minSize     *int
	maxSize     *int
	constraints []matchingDTO.ConstraintInput
}

// importContext resolves names in the file. The catalog comes from core, so it is read only when a
// column needs it.
type importContext struct {
	ctx           context.Context
	service       *TeamsService
	authHeader    string
	coursePhaseID uuid.UUID
	skills        []db.Skill
	lists         []matchingDTO.ValueList
	catalog       *matching.ImportCatalog
}

func (c *importContext) loadCatalog() (matching.ImportCatalog, error) {
	if c.catalog == nil {
		catalog, err := c.service.matching.ImportCatalog(c.ctx, c.authHeader, c.coursePhaseID)
		if err != nil {
			return matching.ImportCatalog{}, err
		}
		c.catalog = &catalog
	}
	return *c.catalog, nil
}

// catalogAttribute returns the catalog's definition of a key, or the given fallback when no student
// has a value for it yet.
func (c *importContext) catalogAttribute(fallback matchingDTO.AttributeDef) (matchingDTO.AttributeDef, error) {
	catalog, err := c.loadCatalog()
	if err != nil {
		return fallback, err
	}
	for _, attribute := range catalog.Attributes {
		if attribute.Key == fallback.Key {
			return attribute, nil
		}
	}
	return fallback, nil
}

// lineError is a problem with the file, reported with its line.
type lineError struct {
	line    int
	message string
}

func (e lineError) Error() string { return e.message }

func lineErrorf(line int, format string, args ...any) error {
	return lineError{line: line, message: fmt.Sprintf(format, args...)}
}

// clip shortens text from the file before a message quotes it.
func clip(text string) string {
	runes := []rune(text)
	if len(runes) <= maxEchoedLength {
		return text
	}
	return string(runes[:maxEchoedLength]) + "..."
}

// ImportTeams creates or updates projects from a CSV file. It writes nothing when any row has an
// error, or on a dry run. A failed lookup in the database or in core is returned as an error.
func (s *TeamsService) ImportTeams(ctx context.Context, authHeader string, coursePhaseID uuid.UUID, content string, dryRun bool) (result teamDTO.TeamImportResult, err error) {
	result = teamDTO.TeamImportResult{
		Errors: []teamDTO.TeamImportError{}, Warnings: []teamDTO.TeamImportError{}, Projects: []teamDTO.TeamImportProject{},
	}
	var errorsLeftOut, warningsLeftOut bool
	add := func(target *[]teamDTO.TeamImportError, leftOut *bool, line int, message string) {
		if len(*target) >= maxImportProblems {
			*leftOut = true
			return
		}
		*target = append(*target, teamDTO.TeamImportError{Line: line, Message: message})
	}
	report := func(err error) error {
		var problem lineError
		if !errors.As(err, &problem) {
			return err
		}
		add(&result.Errors, &errorsLeftOut, problem.line, problem.message)
		return nil
	}
	warn := func(line int, format string, args ...any) {
		add(&result.Warnings, &warningsLeftOut, line, fmt.Sprintf(format, args...))
	}
	// The closing entry takes the line of the last one shown, so the list stays in file order. It is
	// deferred so that every return gets it, which needs the named result.
	closeLists := func() {
		for _, list := range []struct {
			target  *[]teamDTO.TeamImportError
			leftOut bool
			what    string
		}{{&result.Errors, errorsLeftOut, "errors"}, {&result.Warnings, warningsLeftOut, "warnings"}} {
			if list.leftOut && len(*list.target) > 0 {
				last := (*list.target)[len(*list.target)-1].Line
				*list.target = append(*list.target, teamDTO.TeamImportError{
					Line: last, Message: fmt.Sprintf("only the first %d %s are shown, further ones are left out", maxImportProblems, list.what),
				})
			}
		}
	}
	defer closeLists()

	records, lines, err := readCSV(content)
	if err != nil {
		return result, report(err)
	}
	if len(records) == 0 {
		return result, report(lineErrorf(1, "the file is empty"))
	}

	skills, err := s.queries.GetSkillsByCoursePhase(ctx, coursePhaseID)
	if err != nil {
		return result, fmt.Errorf("could not load the skills: %w", err)
	}
	lists, err := s.matching.ListValueLists(ctx, coursePhaseID)
	if err != nil {
		return result, fmt.Errorf("could not load the value lists: %w", err)
	}
	ic := &importContext{ctx: ctx, service: s, authHeader: authHeader, coursePhaseID: coursePhaseID, skills: skills, lists: lists}

	layout, headerErrors, err := parseLayout(records[0], ic, warn)
	if err != nil {
		return result, err
	}
	for _, problem := range headerErrors {
		if err := report(problem); err != nil {
			return result, err
		}
	}
	if len(result.Errors) > 0 {
		return result, nil
	}

	tx, err := s.conn.Begin(ctx)
	if err != nil {
		return result, err
	}
	defer promptSDK.DeferDBRollback(tx, ctx)
	qtx := s.queries.WithTx(tx)

	existing, err := qtx.GetTeamsByCoursePhaseForUpdate(ctx, coursePhaseID)
	if err != nil {
		return result, fmt.Errorf("could not load the teams: %w", err)
	}
	teamsByName := make(map[string]db.Team, len(existing))
	for _, team := range existing {
		teamsByName[nameKey(team.Name)] = team
	}

	rows := make([]importRow, 0, len(records)-1)
	teamIDs := make(map[string]uuid.UUID)
	teamCount := len(existing)
	constraintCount := 0
	for index, record := range records[1:] {
		line := lines[index+1]
		if errorsLeftOut {
			break
		}
		if isBlank(record) {
			continue
		}
		row, rowErrors, err := parseRow(record, line, layout, ic, warn)
		if err != nil {
			return result, err
		}
		constraintCount += len(row.constraints)
		if constraintCount > matching.MaxConstraintsPerPhase {
			if err := report(lineErrorf(line, "a course phase has at most %d constraints, this file has more", matching.MaxConstraintsPerPhase)); err != nil {
				return result, err
			}
			break
		}
		if row.name != "" {
			key := nameKey(row.name)
			if _, seen := teamIDs[key]; seen {
				rowErrors = append(rowErrors, lineErrorf(line, "project %q is listed more than once", clip(row.name)))
			} else if team, ok := teamsByName[key]; ok {
				teamIDs[key] = team.ID
			} else {
				teamIDs[key] = uuid.New()
				teamCount++
				// Reported once, for the first new project over the limit
				if teamCount > matching.MaxTeamsPerPhase && (teamCount == matching.MaxTeamsPerPhase+1 || teamCount == len(existing)+1) {
					rowErrors = append(rowErrors, lineErrorf(line, "a course phase has at most %d projects, this one would get more", matching.MaxTeamsPerPhase))
				}
			}
		}
		for i := range row.constraints {
			row.constraints[i].TeamIDs = []uuid.UUID{teamIDs[nameKey(row.name)]}
			validated, err := validateImported(row.constraints[i], lists)
			if err != nil {
				rowErrors = append(rowErrors, lineErrorf(line, "%s", err.Error()))
				continue
			}
			row.constraints[i] = validated
		}
		for _, problem := range rowErrors {
			if err := report(problem); err != nil {
				return result, err
			}
		}
		if len(rowErrors) == 0 {
			rows = append(rows, row)
		}
	}
	if len(result.Errors) > 0 {
		return result, nil
	}
	if err := checkConstraintCount(ctx, qtx, coursePhaseID, rows, teamsByName); err != nil {
		return result, report(err)
	}

	for _, row := range rows {
		team, exists := teamsByName[nameKey(row.name)]
		if exists {
			result.Updated++
		} else {
			result.Created++
		}
		result.Constraints += len(row.constraints)
		result.Projects = append(result.Projects, teamDTO.TeamImportProject{
			Line: row.line, Name: row.name, Exists: exists, Constraints: row.constraints,
		})
		if dryRun {
			continue
		}
		if err := writeImportRow(ctx, qtx, coursePhaseID, teamIDs[nameKey(row.name)], row, team, exists, layout); err != nil {
			return teamDTO.TeamImportResult{}, err
		}
	}
	if dryRun {
		return result, nil
	}
	if err := tx.Commit(ctx); err != nil {
		return teamDTO.TeamImportResult{}, fmt.Errorf("failed to commit transaction: %w", err)
	}
	return result, s.matching.TeamsChanged(ctx, coursePhaseID, len(rows) > 0)
}

// checkConstraintCount refuses an import that would take the phase above the constraint limit. The
// constraints an earlier import set for a project in the file are replaced, so they do not count.
func checkConstraintCount(ctx context.Context, qtx *db.Queries, coursePhaseID uuid.UUID, rows []importRow, teamsByName map[string]db.Team) error {
	constraints, err := qtx.ListMatchingConstraints(ctx, coursePhaseID)
	if err != nil {
		return fmt.Errorf("could not load the constraints: %w", err)
	}
	replaced := make(map[uuid.UUID]bool, len(rows))
	for _, row := range rows {
		if team, ok := teamsByName[nameKey(row.name)]; ok {
			replaced[team.ID] = true
		}
	}
	count := 0
	for _, constraint := range constraints {
		if constraint.Origin != matchingDTO.OriginProject || constraint.Source != matchingDTO.SourceImport ||
			len(constraint.TeamIds) != 1 || !replaced[constraint.TeamIds[0]] {
			count++
		}
	}
	for _, row := range rows {
		count += len(row.constraints)
		if count > matching.MaxConstraintsPerPhase {
			return lineErrorf(row.line, "a course phase has at most %d constraints, this one would get more", matching.MaxConstraintsPerPhase)
		}
	}
	return nil
}

func nameKey(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func validateImported(input matchingDTO.ConstraintInput, lists []matchingDTO.ValueList) (matchingDTO.ConstraintInput, error) {
	phaseTeams := map[uuid.UUID]bool{input.TeamIDs[0]: true}
	validated, err := matching.ValidateConstraintInput(input, phaseTeams, func(string) error { return nil })
	if err == nil {
		err = matching.ValidateValueListRef(validated, lists)
	}
	if err != nil {
		return input, errors.New(strings.TrimPrefix(err.Error(), matching.ErrInvalidInput.Error()+": "))
	}
	validated.Source = matchingDTO.SourceImport
	return validated, nil
}

func writeImportRow(ctx context.Context, qtx *db.Queries, coursePhaseID, teamID uuid.UUID, row importRow, team db.Team, exists bool, layout importLayout) error {
	if exists {
		minSize, maxSize := team.MinSize, team.MaxSize
		if layout.minSize >= 0 {
			minSize = matching.Int4(row.minSize)
		}
		if layout.maxSize >= 0 {
			maxSize = matching.Int4(row.maxSize)
		}
		if err := qtx.UpdateTeam(ctx, db.UpdateTeamParams{
			ID: teamID, CoursePhaseID: coursePhaseID, Name: row.name, MinSize: minSize, MaxSize: maxSize,
			Description: pgtype.Text{String: ptrValue(row.description), Valid: row.description != nil},
		}); err != nil {
			return fmt.Errorf("could not update project %q: %w", row.name, err)
		}
		if _, err := qtx.DeleteImportedTeamConstraints(ctx, db.DeleteImportedTeamConstraintsParams{
			CoursePhaseID: coursePhaseID, TeamID: teamID,
		}); err != nil {
			return fmt.Errorf("could not replace the constraints of project %q: %w", row.name, err)
		}
	} else if err := qtx.CreateTeam(ctx, db.CreateTeamParams{
		ID: teamID, Name: row.name, CoursePhaseID: coursePhaseID, MinSize: matching.Int4(row.minSize),
		MaxSize: matching.Int4(row.maxSize), Description: ptrValue(row.description),
	}); err != nil {
		return fmt.Errorf("could not create project %q: %w", row.name, err)
	}
	for _, input := range row.constraints {
		if _, err := qtx.CreateMatchingConstraint(ctx, db.CreateMatchingConstraintParams{
			ID:              uuid.New(),
			CoursePhaseID:   coursePhaseID,
			TeamIds:         input.TeamIDs,
			AttributeKey:    input.AttributeKey,
			Operator:        input.Operator,
			AttributeValue:  input.Value,
			AttributeValues: input.Values,
			MinCount:        matching.Int4(input.Min),
			MaxCount:        matching.Int4(input.Max),
			Every:           input.Every,
			Hard:            input.Hard,
			Weight:          int32(input.Weight),
			Origin:          input.Origin,
			Source:          input.Source,
			Active:          input.Active,
		}); err != nil {
			return fmt.Errorf("could not create a constraint of project %q: %w", row.name, err)
		}
	}
	return nil
}

// readCSV reads the records and the line each starts on. The separator is a comma, or a semicolon
// when the header has more of those, the way spreadsheets export in some locales.
func readCSV(content string) ([][]string, []int, error) {
	content = strings.TrimPrefix(content, "\uFEFF")
	header, _, _ := strings.Cut(content, "\n")
	reader := csv.NewReader(strings.NewReader(content))
	if strings.Count(header, ";") > strings.Count(header, ",") {
		reader.Comma = ';'
	}
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	var records [][]string
	var lines []int
	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return records, lines, nil
		}
		if err != nil {
			line := 1
			var parseError *csv.ParseError
			if errors.As(err, &parseError) {
				line = parseError.StartLine
				err = parseError.Err
			}
			return nil, nil, lineErrorf(line, "the file cannot be read: %v", err)
		}
		line, _ := reader.FieldPos(0)
		if len(record) > maxImportColumns {
			return nil, nil, lineErrorf(line, "the file has %d columns, an import takes at most %d", len(record), maxImportColumns)
		}
		// One more than the limit, for the header
		if len(records) > matching.MaxTeamsPerPhase {
			return nil, nil, lineErrorf(line, "the file has more than %d projects, a course phase has at most %d", matching.MaxTeamsPerPhase, matching.MaxTeamsPerPhase)
		}
		records = append(records, record)
		lines = append(lines, line)
	}
}

func isBlank(record []string) bool {
	for _, cell := range record {
		if strings.TrimSpace(cell) != "" {
			return false
		}
	}
	return true
}

// normalize lower-cases a header or value and collapses its spaces.
func normalize(value string) string {
	return strings.ToLower(strings.Join(strings.Fields(value), " "))
}

// compact also drops underscores, spaces and dashes, so min_size, "min size" and minSize match.
func compact(value string) string {
	return strings.NewReplacer("_", "", " ", "", "-", "").Replace(normalize(value))
}

// The attributes a header names directly. Values of open attributes come from the students, so a
// value no student has yet is a warning, not an error.
var headerAttributes = map[string]struct {
	attribute matchingDTO.AttributeDef
	open      bool
}{
	"gender":       {attribute: matchingDTO.AttributeDef{Key: "gender", Label: "Gender", Type: "category"}},
	"nationality":  {attribute: matchingDTO.AttributeDef{Key: "nationality", Label: "Nationality", Type: "category"}},
	"studyprogram": {attribute: matchingDTO.AttributeDef{Key: "studyProgram", Label: "Study program", Type: "category"}},
	"studydegree":  {attribute: matchingDTO.AttributeDef{Key: "studyDegree", Label: "Study degree", Type: "category"}},
	"semester":     {attribute: matchingDTO.AttributeDef{Key: "semester", Label: "Semester", Type: "number"}},
	"device":       {attribute: matchingDTO.AttributeDef{Key: "device", Label: "Device", Type: "multi"}, open: true},
	"level":        {attribute: matchingDTO.AttributeDef{Key: "level", Label: "Level", Type: "level"}},
}

func parseLayout(header []string, ic *importContext, warn func(int, string, ...any)) (importLayout, []error, error) {
	layout := importLayout{name: -1, description: -1, minSize: -1, maxSize: -1}
	var problems []error
	groups := make(map[string]*importGroup)
	counts := make(map[string]int)
	countHeaders := make(map[string]string)
	projectColumns := map[string]*int{
		"name": &layout.name, "description": &layout.description, "minsize": &layout.minSize, "maxsize": &layout.maxSize,
	}

	for index, cell := range header {
		raw := strings.TrimSpace(cell)
		if raw == "" {
			continue
		}
		shown := clip(raw)
		base, soft := strings.CutPrefix(raw, "~")
		base = strings.TrimSpace(base)
		isCount := false
		if lower := normalize(base); strings.HasSuffix(lower, " count") {
			isCount = true
			base = strings.TrimSpace(base[:len(base)-len(" count")])
		}
		key := fmt.Sprintf("%t|%s", soft, normalize(base))

		if target, ok := projectColumns[compact(base)]; ok {
			switch {
			case soft || isCount:
				problems = append(problems, lineErrorf(1, "column %s: %s takes no ~ and no count column", shown, clip(base)))
			case *target >= 0:
				problems = append(problems, lineErrorf(1, "column %s appears twice", shown))
			default:
				*target = index
			}
			continue
		}
		if isCount {
			if _, seen := counts[key]; seen {
				problems = append(problems, lineErrorf(1, "column %s appears twice", shown))
			}
			counts[key], countHeaders[key] = index, shown
			continue
		}
		if group, ok := groups[key]; ok {
			group.cells = append(group.cells, index)
			continue
		}
		group, err := newGroup(raw, base, soft, ic)
		if err != nil {
			var problem lineError
			if !errors.As(err, &problem) {
				return layout, nil, err
			}
			problems = append(problems, err)
			continue
		}
		if group == nil {
			warn(1, "column %s is not part of the format and is ignored", shown)
			continue
		}
		group.cells = []int{index}
		groups[key] = group
		layout.groups = append(layout.groups, group)
	}

	for key, index := range counts {
		group, ok := groups[key]
		switch {
		case !ok:
			problems = append(problems, lineErrorf(1, "column %s has no column it counts", countHeaders[key]))
		case group.kind == kindCountryList:
			problems = append(problems, lineErrorf(1, "column %s: a country list takes no count, it allows no member from the list", countHeaders[key]))
		default:
			group.count = index
		}
	}
	if layout.name < 0 {
		problems = append(problems, lineErrorf(1, "the header needs a name column"))
	}
	sort.SliceStable(problems, func(i, j int) bool { return problems[i].Error() < problems[j].Error() })
	return layout, problems, nil
}

// newGroup resolves a constraint header. It returns nil for a column that is not part of the format.
func newGroup(raw, base string, soft bool, ic *importContext) (*importGroup, error) {
	group := &importGroup{header: clip(raw), soft: soft, count: -1}
	lower := normalize(base)
	switch compact(base) {
	case "countrylist":
		group.kind = kindCountryList
		return group, nil
	case "skills":
		group.kind = kindSkills
		return group, nil
	}
	if known, ok := headerAttributes[compact(base)]; ok {
		group.attribute, group.open = known.attribute, known.open
		if known.open {
			attribute, err := ic.catalogAttribute(known.attribute)
			if err != nil {
				return nil, err
			}
			group.attribute = attribute
		}
		return group, nil
	}
	if name, ok := strings.CutPrefix(lower, "skill:"); ok {
		name = strings.TrimSpace(name)
		for _, skill := range ic.skills {
			if normalize(skill.Name) == name {
				group.attribute = matchingDTO.AttributeDef{Key: matching.SkillKeyPrefix + skill.ID.String(), Label: skill.Name, Type: "level"}
				return group, nil
			}
		}
		names := make([]string, 0, len(ic.skills))
		for _, skill := range ic.skills {
			names = append(names, skill.Name)
		}
		return nil, lineErrorf(1, "column %s: the survey has no skill %q%s", group.header, clip(strings.TrimSpace(base[len("skill:"):])), validList("skills", names))
	}
	if title, ok := strings.CutPrefix(lower, "question:"); ok {
		title = strings.TrimSpace(title)
		catalog, err := ic.loadCatalog()
		if err != nil {
			return nil, err
		}
		// Core exports only the access key of most questions, so that works as well as the title
		var matches []matchingDTO.AttributeDef
		for _, attribute := range catalog.Attributes {
			accessKey := normalize(strings.TrimPrefix(attribute.Key, matching.AnswerKeyPrefix))
			if attribute.Source == "application" && (normalize(attribute.Label) == title || accessKey == title) {
				matches = append(matches, attribute)
			}
		}
		switch len(matches) {
		case 0:
			return nil, lineErrorf(1, "column %s: no student of this phase answered a question with this title yet. Import it once the students are in the phase", group.header)
		case 1:
			group.attribute = matches[0]
			// Answers come from the students, a language scale has fixed steps
			group.open = matches[0].Type != "language"
			return group, nil
		default:
			return nil, lineErrorf(1, "column %s: several questions have this title", group.header)
		}
	}
	return nil, nil
}

func validList(what string, values []string) string {
	if len(values) == 0 {
		return ""
	}
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	if len(sorted) > maxListedValues {
		return fmt.Sprintf(". Valid %s include %s", what, strings.Join(sorted[:maxListedValues], ", "))
	}
	return fmt.Sprintf(". Valid %s are %s", what, strings.Join(sorted, ", "))
}

func parseRow(record []string, line int, layout importLayout, ic *importContext, warn func(int, string, ...any)) (importRow, []error, error) {
	cell := func(i int) string {
		if i >= 0 && i < len(record) {
			return strings.TrimSpace(record[i])
		}
		return ""
	}
	row := importRow{line: line, name: cell(layout.name), constraints: []matchingDTO.ConstraintInput{}}
	var problems []error
	if row.name == "" {
		problems = append(problems, lineErrorf(line, "the project name is missing"))
	} else if validateTeamName(row.name) != nil {
		problems = append(problems, lineErrorf(line, "the project name has more than %d characters", MaxTeamNameLength))
	}
	if layout.description >= 0 {
		description := cell(layout.description)
		if err := validateDescription(description); err != nil {
			problems = append(problems, lineErrorf(line, "description: %v", err))
		}
		row.description = &description
	}
	var err error
	if row.minSize, err = optionalInt(cell(layout.minSize)); err != nil {
		problems = append(problems, lineErrorf(line, "min_size: %v", err))
	}
	if row.maxSize, err = optionalInt(cell(layout.maxSize)); err != nil {
		problems = append(problems, lineErrorf(line, "max_size: %v", err))
	}
	if validateTeamSize(row.minSize, row.maxSize) != nil {
		problems = append(problems, lineErrorf(line, "min_size must be 0 or more, max_size 1 or more and not below min_size"))
	}

	for _, group := range layout.groups {
		var cells []string
		for _, index := range group.cells {
			if value := cell(index); value != "" {
				cells = append(cells, value)
			}
		}
		countCell := cell(group.count)
		if len(cells) == 0 {
			if countCell != "" {
				warn(line, "column %s count: there is no value to count, so the cell is ignored", group.header)
			}
			continue
		}
		constraints, err := group.constraints(cells, countCell, line, ic, warn)
		if err != nil {
			var problem lineError
			if !errors.As(err, &problem) {
				return row, nil, err
			}
			problems = append(problems, err)
			continue
		}
		row.constraints = append(row.constraints, constraints...)
	}
	return row, problems, nil
}

func optionalInt(value string) (*int, error) {
	if value == "" {
		return nil, nil
	}
	// 32 bits, because the number ends up in an INT column
	parsed, err := strconv.ParseInt(value, 10, 32)
	if err != nil {
		return nil, fmt.Errorf("%q is not a whole number", clip(value))
	}
	number := int(parsed)
	return &number, nil
}

// importCount is what a count cell says: bounds, every member, or no constraint at all.
type importCount struct {
	min, max *int
	every    bool
	skip     bool
}

var (
	countRange = regexp.MustCompile(`^(\d+)\s*-\s*(\d+)$`)
	countWords = map[string]importCount{
		"":                   {min: new(1)},
		"no preference":      {skip: true},
		"none":               {max: new(0)},
		"0":                  {max: new(0)},
		"all":                {every: true},
		"all of the members": {every: true},
		"every member":       {every: true},
	}
)

// parseCount reads a count cell: 2, 1-3, 2+, at least 2, -3, at most 3, none, all or no preference.
// An empty cell means at least 1.
func parseCount(cell string) (importCount, error) {
	value := normalize(cell)
	if count, ok := countWords[value]; ok {
		return count, nil
	}
	number := func(text string) (*int, error) {
		n, err := optionalInt(strings.TrimSpace(text))
		if err != nil || n == nil || *n < 0 {
			return nil, fmt.Errorf("%q is not a count. Use 2, 1-3, 2+, -3, none, all or no preference", clip(cell))
		}
		return n, nil
	}
	if match := countRange.FindStringSubmatch(value); match != nil {
		low, _ := number(match[1])
		high, _ := number(match[2])
		if *low > *high {
			return importCount{}, fmt.Errorf("%q counts from more to fewer", clip(cell))
		}
		return importCount{min: low, max: high}, nil
	}
	for _, form := range []struct {
		prefix, suffix string
		atLeast        bool
	}{{"at least ", "", true}, {"", "+", true}, {"at most ", "", false}, {"-", "", false}} {
		if !strings.HasPrefix(value, form.prefix) || !strings.HasSuffix(value, form.suffix) || len(value) <= len(form.prefix)+len(form.suffix) {
			continue
		}
		n, err := number(value[len(form.prefix) : len(value)-len(form.suffix)])
		if err != nil {
			return importCount{}, err
		}
		if form.atLeast {
			return importCount{min: n}, nil
		}
		return importCount{max: n}, nil
	}
	n, err := number(value)
	if err != nil {
		return importCount{}, err
	}
	return importCount{min: n, max: n}, nil
}

func (g *importGroup) newConstraint(key string, count importCount) matchingDTO.ConstraintInput {
	return matchingDTO.ConstraintInput{
		AttributeKey: key,
		Values:       []string{},
		Min:          count.min,
		Max:          count.max,
		Every:        count.every,
		Hard:         !g.soft,
		Weight:       importedConstraintWeight,
		Origin:       matchingDTO.OriginProject,
		Source:       matchingDTO.SourceImport,
		Active:       true,
	}
}

// constraints turns the non-empty cells of a group in one row into constraints.
func (g *importGroup) constraints(cells []string, countCell string, line int, ic *importContext, warn func(int, string, ...any)) ([]matchingDTO.ConstraintInput, error) {
	fail := func(format string, args ...any) error {
		return lineErrorf(line, "column %s: %s", g.header, fmt.Sprintf(format, args...))
	}
	items := 0
	for _, cell := range cells {
		items += len(splitList(cell))
	}
	if items > maxImportItems {
		return nil, fail("a cell lists at most %d values", maxImportItems)
	}
	if g.kind == kindCountryList {
		return g.countryListConstraint(strings.Join(cells, ","), ic.lists, fail)
	}
	count, err := parseCount(countCell)
	if err != nil {
		return nil, lineErrorf(line, "column %s count: %v", g.header, err)
	}
	if count.skip {
		return nil, nil
	}
	if g.kind == kindSkills {
		var result []matchingDTO.ConstraintInput
		for _, item := range splitList(strings.Join(cells, ",")) {
			constraint, err := g.skillConstraint(item, count, line, ic, warn, fail)
			if err != nil {
				return nil, err
			}
			result = append(result, constraint)
		}
		return result, nil
	}

	constraint := g.newConstraint(g.attribute.Key, count)
	switch g.attribute.Type {
	case "level", "number", "language":
		if len(cells) > 1 || len(splitList(cells[0])) > 1 {
			return nil, fail("an ordered attribute takes one value, like B2, <= B1 or = B2")
		}
		operator, value := orderedBound(cells[0])
		step, err := g.orderedValue(value, operator, line, warn)
		if err != nil {
			return nil, fail("%v", err)
		}
		constraint.Operator, constraint.Value = operator, step
	default:
		var values []string
		for _, cell := range cells {
			for _, item := range splitList(cell) {
				value, err := g.categoryValue(item, line, ic, warn)
				if err != nil {
					return nil, fail("%v", err)
				}
				if !slices.Contains(values, value) {
					values = append(values, value)
				}
			}
		}
		if len(values) == 1 {
			constraint.Operator, constraint.Value = "eq", values[0]
		} else {
			constraint.Operator, constraint.Values = "in", values
		}
	}
	return []matchingDTO.ConstraintInput{constraint}, nil
}

// orderedBound reads <= B1 (at most), = B2 (exactly), >= B2 or B2 (at least).
func orderedBound(cell string) (string, string) {
	for _, form := range []struct{ prefix, operator string }{{"<=", "lte"}, {">=", "gte"}, {"=", "eq"}} {
		if rest, ok := strings.CutPrefix(cell, form.prefix); ok {
			return form.operator, strings.TrimSpace(rest)
		}
	}
	return "gte", strings.TrimSpace(cell)
}

var levelSteps = map[string]int{"very bad": 1, "bad": 2, "ok": 3, "good": 4, "very good": 5}

func levelStep(value string) (int, bool) {
	if step, ok := levelSteps[normalize(value)]; ok {
		return step, true
	}
	step, err := strconv.Atoi(strings.TrimSpace(value))
	return step, err == nil && step >= 1 && step <= 5
}

func (g *importGroup) orderedValue(value, operator string, line int, warn func(int, string, ...any)) (string, error) {
	switch g.attribute.Type {
	case "level":
		step, ok := levelStep(value)
		if !ok {
			return "", fmt.Errorf("%q is not a level. Use Very bad, Bad, OK, Good, Very good or 1 to 5", clip(value))
		}
		return strconv.Itoa(step), nil
	case "number":
		number, err := optionalInt(value)
		if err != nil || number == nil {
			return "", fmt.Errorf("%q is not a whole number", clip(value))
		}
		return strconv.Itoa(*number), nil
	}
	step, ok := matching.LanguageThreshold(g.attribute, value)
	if !ok {
		return "", fmt.Errorf("%q is not a language level. Use A1 to C2 or Native", clip(value))
	}
	for _, option := range g.attribute.Values {
		if option.Value == strconv.Itoa(step) && normalize(option.Label) != normalize(value) {
			meaning := map[string]string{"gte": "%s or better", "lte": "at most %s", "eq": "exactly %s"}[operator]
			warn(line, "column %s: %s counts as %s, the question asks for %s", g.header, clip(value), fmt.Sprintf(meaning, option.Label), option.Label)
		}
	}
	return strconv.Itoa(step), nil
}

var genderValues = map[string]string{
	"male": "male", "female": "female", "diverse": "diverse", "prefer_not_to_say": "prefer_not_to_say", "prefer not to say": "prefer_not_to_say",
}

func (g *importGroup) categoryValue(item string, line int, ic *importContext, warn func(int, string, ...any)) (string, error) {
	switch g.attribute.Key {
	case "gender":
		if value, ok := genderValues[normalize(item)]; ok {
			return value, nil
		}
		return "", fmt.Errorf("%q is not a gender. Use male, female, diverse or prefer_not_to_say", clip(item))
	case "studyDegree":
		if value := normalize(item); value == "bachelor" || value == "master" {
			return value, nil
		}
		return "", fmt.Errorf("%q is not a study degree. Use bachelor or master", clip(item))
	case "nationality":
		if code, ok := countryCode(item); ok {
			return code, nil
		}
		return "", fmt.Errorf("%q is not a country. Use an ISO code like DE or the English name", clip(item))
	case "studyProgram":
		catalog, err := ic.loadCatalog()
		if err != nil {
			return "", err
		}
		if normalize(item) == "other" {
			return "Other", nil
		}
		if catalog.StudyPrograms == nil {
			return item, nil
		}
		if name, ok := catalog.StudyPrograms[normalize(item)]; ok {
			return name, nil
		}
		names := make([]string, 0, len(catalog.StudyPrograms))
		for _, name := range catalog.StudyPrograms {
			if !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
		return "", fmt.Errorf("%q is not on the study program list%s, or Other", clip(item), validList("names", names))
	}
	for _, option := range g.attribute.Values {
		if normalize(option.Value) == normalize(item) || normalize(option.Label) == normalize(item) {
			return option.Value, nil
		}
	}
	// Text answers are stored in lower case, so a value matches however a student wrote it
	value := item
	if g.attribute.Type == "category" && g.attribute.Source == "application" {
		value = normalize(item)
	}
	if g.open {
		warn(line, "column %s: no student has %q yet", g.header, clip(item))
		return value, nil
	}
	labels := make([]string, 0, len(g.attribute.Values))
	for _, option := range g.attribute.Values {
		labels = append(labels, option.Label)
	}
	return "", fmt.Errorf("%q is not a value of %s%s", clip(item), g.attribute.Label, validList("values", labels))
}

func (g *importGroup) countryListConstraint(cell string, lists []matchingDTO.ValueList, fail func(string, ...any) error) ([]matchingDTO.ConstraintInput, error) {
	value := normalize(cell)
	if value == "no" {
		return nil, nil
	}
	var chosen *matchingDTO.ValueList
	for i, list := range lists {
		if normalize(list.Name) == value {
			chosen = &lists[i]
		}
	}
	if chosen == nil && value == "yes" {
		if len(lists) != 1 {
			return nil, fail("yes needs exactly one country list in Settings, the phase has %d. Name the list instead", len(lists))
		}
		chosen = &lists[0]
	}
	if chosen == nil {
		names := make([]string, 0, len(lists))
		for _, list := range lists {
			names = append(names, list.Name)
		}
		return nil, fail("there is no country list %q%s", clip(cell), validList("lists", names))
	}
	constraint := g.newConstraint("nationality", importCount{max: new(0)})
	constraint.Operator, constraint.Value = "inList", chosen.ID.String()
	return []matchingDTO.ConstraintInput{constraint}, nil
}

var skillItem = regexp.MustCompile(`^(.*?)\s*(?:\(([^()]*)\))?$`)

// skillConstraint resolves "Python (Good)": a survey skill first, then an answer option of an
// exported application question, which has no level.
func (g *importGroup) skillConstraint(item string, count importCount, line int, ic *importContext, warn func(int, string, ...any), fail func(string, ...any) error) (matchingDTO.ConstraintInput, error) {
	match := skillItem.FindStringSubmatch(item)
	name, levelText := strings.TrimSpace(match[1]), strings.TrimSpace(match[2])
	if name == "" {
		return matchingDTO.ConstraintInput{}, fail("%q names no skill", clip(item))
	}
	for _, skill := range ic.skills {
		if normalize(skill.Name) != normalize(name) {
			continue
		}
		level := defaultSkillLevel
		if levelText != "" {
			step, ok := levelStep(levelText)
			if !ok {
				return matchingDTO.ConstraintInput{}, fail("%q is not a level. Use Very bad, Bad, OK, Good, Very good or 1 to 5", clip(levelText))
			}
			level = step
		}
		constraint := g.newConstraint(matching.SkillKeyPrefix+skill.ID.String(), count)
		constraint.Operator, constraint.Value = "gte", strconv.Itoa(level)
		return constraint, nil
	}

	catalog, err := ic.loadCatalog()
	if err != nil {
		return matchingDTO.ConstraintInput{}, err
	}
	type answer struct{ key, value, question string }
	var answers []answer
	for _, attribute := range catalog.Attributes {
		if attribute.Source != "application" || attribute.Type == "language" {
			continue
		}
		for _, option := range attribute.Values {
			if normalize(option.Label) == normalize(name) || normalize(option.Value) == normalize(name) {
				answers = append(answers, answer{attribute.Key, option.Value, attribute.Label})
			}
		}
	}
	switch len(answers) {
	case 0:
		names := make([]string, 0, len(ic.skills))
		for _, skill := range ic.skills {
			names = append(names, skill.Name)
		}
		return matchingDTO.ConstraintInput{}, fail("%q is neither a survey skill nor an answer of the application%s", clip(name), validList("skills", names))
	case 1:
		if levelText != "" {
			warn(line, "column %s: %s is an answer of %q, which has no level, so (%s) is ignored", g.header, clip(name), answers[0].question, clip(levelText))
		}
		constraint := g.newConstraint(answers[0].key, count)
		constraint.Operator, constraint.Value = "eq", answers[0].value
		return constraint, nil
	default:
		questions := make([]string, 0, len(answers))
		for _, a := range answers {
			questions = append(questions, fmt.Sprintf("%q", a.question))
		}
		return matchingDTO.ConstraintInput{}, fail("%s is an answer of several questions (%s). Use a question: column instead", clip(name), strings.Join(questions, ", "))
	}
}

// splitList splits at commas outside parentheses and drops empty items.
func splitList(value string) []string {
	var items []string
	depth, start := 0, 0
	for i, r := range value {
		switch r {
		case '(':
			depth++
		case ')':
			depth = max(0, depth-1)
		case ',':
			if depth == 0 {
				items = append(items, value[start:i])
				start = i + 1
			}
		}
	}
	items = append(items, value[start:])
	result := items[:0]
	for _, item := range items {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

var (
	countryNamesOnce sync.Once
	countryNames     map[string]string // lower-case English name -> ISO code
)

// countryCode reads an ISO 3166 code like DE or an English country name like Germany.
func countryCode(value string) (string, bool) {
	countryNamesOnce.Do(func() {
		countryNames = make(map[string]string)
		names := display.English.Regions()
		for a := 'A'; a <= 'Z'; a++ {
			for b := 'A'; b <= 'Z'; b++ {
				region, err := language.ParseRegion(string([]rune{a, b}))
				// Deprecated codes like FX share their name with the current one
				if err != nil || !region.IsCountry() || region.String() != string([]rune{a, b}) || region.Canonicalize() != region {
					continue
				}
				if name := normalize(names.Name(region)); name != "" {
					countryNames[name] = region.String()
				}
			}
		}
	})
	trimmed := strings.TrimSpace(value)
	if len(trimmed) == 2 {
		// A deprecated code like UK becomes the current one, GB
		if region, err := language.ParseRegion(strings.ToUpper(trimmed)); err == nil && region.IsCountry() {
			return region.Canonicalize().String(), true
		}
	}
	code, ok := countryNames[normalize(trimmed)]
	return code, ok && trimmed != ""
}
