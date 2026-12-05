package matching

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching/engine"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching/matchingDTO"
)

func (suite *MatchingServiceTestSuite) constraintsChangedAt(p phase) pgtype.Timestamptz {
	workspace, err := suite.service.getWorkspaceRow(suite.ctx, p.id)
	suite.Require().NoError(err)
	return workspace.ConstraintsChangedAt
}

func (suite *MatchingServiceTestSuite) TestValueListsAndTheConstraintsUsingThem() {
	p := suite.newPhase(2, 0)
	other := suite.newPhase(0, 0)
	countries := func(name string, values ...string) matchingDTO.ValueListInput {
		return matchingDTO.ValueListInput{Name: name, AttributeKey: "nationality", Values: values}
	}

	embargo, err := suite.service.CreateValueList(suite.ctx, p.id, countries(" Embargo ", "ir", " KP"))
	suite.Require().NoError(err)
	suite.Equal("Embargo", embargo.Name)
	suite.Equal([]string{"IR", "KP"}, embargo.Values)
	_, err = suite.service.CreateValueList(suite.ctx, p.id, countries("EMBARGO"))
	suite.ErrorIs(err, ErrInvalidInput, "names are unique per phase without regard to case")
	_, err = suite.service.CreateValueList(suite.ctx, other.id, countries("Embargo"))
	suite.NoError(err, "another phase may use the name")

	noneFrom := func(listID string, key string) matchingDTO.ConstraintInput {
		return matchingDTO.ConstraintInput{
			TeamIDs: []uuid.UUID{p.teams[1]}, AttributeKey: key, Operator: "inList", Value: listID,
			Max: new(0), Hard: true, Weight: 10, Origin: matchingDTO.OriginProject, Active: true,
		}
	}
	_, err = suite.service.CreateConstraint(suite.ctx, testAuthHeader, p.id, noneFrom(uuid.NewString(), "nationality"))
	suite.ErrorIs(err, ErrInvalidInput, "an unknown list")
	_, err = suite.service.CreateConstraint(suite.ctx, testAuthHeader, p.id, noneFrom(embargo.ID.String(), "gender"))
	suite.ErrorIs(err, ErrInvalidInput, "a country list for another attribute")
	constraint, err := suite.service.CreateConstraint(suite.ctx, testAuthHeader, p.id, noneFrom(embargo.ID.String(), "nationality"))
	suite.Require().NoError(err)
	suite.Equal(matchingDTO.SourceManual, constraint.Source, "the source defaults to manual")

	workspace, err := suite.service.GetWorkspace(suite.ctx, testAuthHeader, p.id)
	suite.Require().NoError(err)
	suite.Equal([]matchingDTO.ValueList{embargo}, workspace.ValueLists)

	// A new name changes no constraint, new values change every one that uses the list.
	suite.exec(`UPDATE matching_workspace SET constraints_changed_at = NULL WHERE course_phase_id = $1`, p.id)
	_, err = suite.service.UpdateValueList(suite.ctx, p.id, embargo.ID, countries("Sanctions", "IR", "KP"))
	suite.Require().NoError(err)
	suite.False(suite.constraintsChangedAt(p).Valid)
	updated, err := suite.service.UpdateValueList(suite.ctx, p.id, embargo.ID, countries("Sanctions", "IR", "KP", "SY"))
	suite.Require().NoError(err)
	suite.Equal([]string{"IR", "KP", "SY"}, updated.Values)
	suite.True(suite.constraintsChangedAt(p).Valid)
	_, err = suite.service.UpdateValueList(suite.ctx, p.id, uuid.New(), countries("Missing"))
	suite.ErrorIs(err, ErrNotFound)

	err = suite.service.DeleteValueList(suite.ctx, p.id, embargo.ID)
	suite.Require().ErrorIs(err, ErrInUse)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	writeError(c, err)
	suite.Equal(http.StatusConflict, recorder.Code)
	var body conflictResponse
	suite.Require().NoError(json.Unmarshal(recorder.Body.Bytes(), &body))
	suite.Equal(conflictInUse, body.Code)
	suite.Equal(`The list "Sanctions" is used by constraints of B. Remove them first.`, body.Error)

	suite.Require().NoError(suite.service.DeleteConstraint(suite.ctx, p.id, constraint.ID))
	suite.Require().NoError(suite.service.DeleteValueList(suite.ctx, p.id, embargo.ID))
	suite.ErrorIs(suite.service.DeleteValueList(suite.ctx, p.id, embargo.ID), ErrNotFound)
	lists, err := suite.service.ListValueLists(suite.ctx, other.id)
	suite.Require().NoError(err)
	suite.Len(lists, 1, "the other phase keeps its list")
}

func (suite *MatchingServiceTestSuite) TestAListForEveryProjectNamesEveryProject() {
	p := suite.newPhase(1, 0)
	list, err := suite.service.CreateValueList(suite.ctx, p.id, matchingDTO.ValueListInput{Name: "Embargo", AttributeKey: "nationality", Values: []string{"KP"}})
	suite.Require().NoError(err)
	_, err = suite.service.CreateConstraint(suite.ctx, testAuthHeader, p.id, matchingDTO.ConstraintInput{
		AttributeKey: "nationality", Operator: "inList", Value: list.ID.String(), Max: new(0), Weight: 10, Origin: matchingDTO.OriginMatching, Active: true,
	})
	suite.Require().NoError(err)
	err = suite.service.DeleteValueList(suite.ctx, p.id, list.ID)
	suite.ErrorIs(err, ErrInUse)
	suite.Contains(err.Error(), "constraints of every project")
}

func (suite *MatchingServiceTestSuite) TestARunResolvesValueListsAndKeepsEveryAndIn() {
	p := suite.newPhase(1, 2)
	list, err := suite.service.CreateValueList(suite.ctx, p.id, matchingDTO.ValueListInput{Name: "Embargo", AttributeKey: "nationality", Values: []string{"DE", "KP"}})
	suite.Require().NoError(err)
	inputs := []matchingDTO.ConstraintInput{
		{AttributeKey: "nationality", Operator: "inList", Value: list.ID.String(), Max: new(0), Hard: true, Weight: 10},
		{AttributeKey: "studyProgram", Operator: "in", Values: []string{"Informatics", "Physics"}, Min: new(1), Weight: 10},
		{AttributeKey: "gender", Operator: "eq", Value: "female", Every: true, Weight: 10, Source: matchingDTO.SourceImport},
	}
	for i, input := range inputs {
		input.Origin, input.Active = matchingDTO.OriginMatching, true
		created, err := suite.service.CreateConstraint(suite.ctx, testAuthHeader, p.id, input)
		suite.Require().NoError(err, "constraint %d", i)
		suite.Equal(input.Every, created.Every)
		suite.ElementsMatch(input.Values, created.Values)
	}
	invalidSource := inputs[2]
	invalidSource.Origin, invalidSource.Source = matchingDTO.OriginMatching, "csv"
	_, err = suite.service.CreateConstraint(suite.ctx, testAuthHeader, p.id, invalidSource)
	suite.ErrorIs(err, ErrInvalidInput)

	problem, _, err := suite.service.buildProblem(suite.ctx, testAuthHeader, p.id)
	suite.Require().NoError(err)
	suite.Require().Len(problem.Constraints, 3)
	byOperator := make(map[engine.Operator]engine.Constraint)
	for _, c := range problem.Constraints {
		byOperator[c.Operator] = c
	}
	suite.Equal([]string{"DE", "KP"}, byOperator[engine.OpInList].Values, "the run reads the list's values")
	suite.Equal("Nationality in Embargo", byOperator[engine.OpInList].Label)
	suite.Equal("Study program one of Informatics, Physics", byOperator[engine.OpIn].Label)
	suite.True(byOperator[engine.OpEq].Every)
	for _, student := range problem.Students {
		suite.True(engine.Matches(student, byOperator[engine.OpInList]), "every fake student is from DE")
	}
}

func (suite *MatchingServiceTestSuite) TestStudyProgramsFollowTheCentralList() {
	p := suite.newPhase(0, 0)
	ids := []uuid.UUID{uuid.New(), uuid.New(), uuid.New()}
	suite.core.setParticipants(p.id,
		fakeParticipant{id: ids[0], studyProgram: " in "},
		fakeParticipant{id: ids[1], studyProgram: "Information systems"},
		fakeParticipant{id: ids[2], studyProgram: "Underwater Basket Weaving"},
	)
	config, err := suite.service.GetConfig(suite.ctx, p.id)
	suite.Require().NoError(err)

	programs := func() []string {
		students, _, err := suite.service.loadStudents(suite.ctx, testAuthHeader, p.id, config)
		suite.Require().NoError(err)
		result := make([]string, 0, len(students))
		for _, student := range students {
			result = append(result, student.Attributes[keyStudyProgram][0])
		}
		return result
	}
	suite.Equal([]string{" in ", "Information systems", "Underwater Basket Weaving"}, programs(), "without core's list the values stay")

	suite.core.setStudyPrograms(studyProgram{Name: "Informatics", ShortName: "IN"}, studyProgram{Name: "Information Systems"})
	suite.Equal([]string{"Informatics", "Information Systems", studyProgramOther}, programs())
}

func (suite *MatchingServiceTestSuite) TestLoadingTheCatalogMovesAccessKeysToQuestionIDs() {
	p := suite.newPhase(1, 0)
	other := suite.newPhase(0, 0)
	questionID := uuid.New()
	answers := func(withID bool) map[string]any {
		answer := map[string]any{"key": "german", "order_num": 1, "type": "multiselect", "answer": []any{"B1/B2"}}
		if withID {
			answer["questionID"], answer["title"] = questionID.String(), "German"
		}
		return map[string]any{"applicationAnswers": []any{answer}}
	}
	suite.core.setParticipants(p.id, fakeParticipant{id: uuid.New(), prevData: answers(false)})
	config, err := suite.service.GetConfig(suite.ctx, p.id)
	suite.Require().NoError(err)
	suite.exec(`UPDATE matching_config SET card_attributes = ARRAY['gender', 'answer:german'] WHERE course_phase_id = $1`, p.id)
	for _, phaseID := range []uuid.UUID{p.id, other.id} {
		suite.exec(`INSERT INTO matching_constraint (id, course_phase_id, attribute_key, operator, attribute_value, min_count, origin)
			VALUES (gen_random_uuid(), $1, 'answer:german', 'gte', '4', 1, 'project')`, phaseID)
	}
	keyOf := func(phaseID uuid.UUID) string {
		constraints, err := suite.service.ListConstraints(suite.ctx, phaseID)
		suite.Require().NoError(err)
		suite.Require().Len(constraints, 1)
		return constraints[0].AttributeKey
	}

	_, _, err = suite.service.loadStudents(suite.ctx, testAuthHeader, p.id, config)
	suite.Require().NoError(err)
	suite.Equal("answer:german", keyOf(p.id), "nothing moves while core sends only the access key")

	suite.core.setParticipants(p.id, fakeParticipant{id: uuid.New(), prevData: answers(true)})
	_, attributes, err := suite.service.loadStudents(suite.ctx, testAuthHeader, p.id, config)
	suite.Require().NoError(err)
	newKey := "answer:" + questionID.String()
	suite.Equal(newKey, keyOf(p.id))
	suite.Equal("answer:german", keyOf(other.id), "other phases keep their keys")
	config, err = suite.service.GetConfig(suite.ctx, p.id)
	suite.Require().NoError(err)
	suite.Equal([]string{"gender", newKey}, config.CardAttributes)
	suite.Equal("German at least B1/B2", ruleLabel(attributes, newKey, "gte", "4"))
}
