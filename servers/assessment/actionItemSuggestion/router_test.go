package actionItemSuggestion

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	"github.com/prompt-edu/prompt-sdk/ai"
	sdkTestUtils "github.com/prompt-edu/prompt-sdk/testutils"
	"github.com/prompt-edu/prompt/servers/assessment/aiGateway"
	"github.com/prompt-edu/prompt/servers/assessment/aiProviderKey"
	db "github.com/prompt-edu/prompt/servers/assessment/db/sqlc"
	"github.com/prompt-edu/prompt/servers/assessment/testutils"
	"github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/suite"
)

const (
	testServiceKey  = "assessment-service-key"
	testModel       = "test-model"
	testProviderKey = "logos-test-key-abcd"
	testEncryption  = "1:ZTJlLWFzc2Vzc21lbnQta2V5LW5vdC1hLXNlY3JldCE="
	streamedAnswer  = "data: {\"choices\":[{\"delta\":{\"content\":\"- Attend every standup [F2]\"}}]}\n\ndata: [DONE]\n\n"
)

// recordedRequest is what the fake AI server saw.
type recordedRequest struct {
	path   string
	header http.Header
	body   []byte
}

// fakeAIServer stands in for the AI server: it records every request and answers the chat
// completion with a fixed stream, or with errorStatus when set.
type fakeAIServer struct {
	server      *httptest.Server
	callID      uuid.UUID
	mu          sync.Mutex
	requests    []recordedRequest
	errorStatus int
	eventStatus int
	// streamEnd, when set, replaces the end of the stream: the fake sends the first chunk, then
	// waits for the client to go away ("hang") or drops the connection ("break").
	streamEnd string
}

func newFakeAIServer() *fakeAIServer {
	fake := &fakeAIServer{callID: uuid.New(), eventStatus: http.StatusCreated}
	fake.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		fake.mu.Lock()
		fake.requests = append(fake.requests, recordedRequest{path: r.URL.Path, header: r.Header.Clone(), body: body})
		errorStatus, eventStatus, streamEnd := fake.errorStatus, fake.eventStatus, fake.streamEnd
		fake.mu.Unlock()

		switch {
		case strings.HasSuffix(r.URL.Path, "/v1/chat/completions"):
			if errorStatus != 0 {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(errorStatus)
				_, _ = w.Write([]byte(`{"error":"model not allowed"}`))
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			w.Header().Set(ai.CallIDHeader, fake.callID.String())
			if streamEnd == "" {
				_, _ = w.Write([]byte(streamedAnswer))
				return
			}
			_, _ = w.Write([]byte(streamedAnswer[:20]))
			w.(http.Flusher).Flush()
			if streamEnd == "hang" {
				<-r.Context().Done()
				return
			}
			connection, _, err := w.(http.Hijacker).Hijack()
			if err == nil {
				_ = connection.Close()
			}
		case strings.HasSuffix(r.URL.Path, "/events"):
			w.WriteHeader(eventStatus)
		default:
			http.NotFound(w, r)
		}
	}))
	return fake
}

func (f *fakeAIServer) reset() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = nil
	f.errorStatus = 0
	f.eventStatus = http.StatusCreated
	f.streamEnd = ""
}

func (f *fakeAIServer) recorded() []recordedRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]recordedRequest(nil), f.requests...)
}

type SuggestionRouterTestSuite struct {
	suite.Suite
	ctx      context.Context
	cleanups []func()
	conn     *pgxpool.Pool
	queries  *db.Queries
	box      *aiProviderKey.Box
	identity *testutils.Identity
	ai       *fakeAIServer
	router   *gin.Engine

	peopleErr   error
	peopleCalls *int
	// people, when set, replaces the fixed directory with a real fetcher.
	people PeopleFetcher
}

func (s *SuggestionRouterTestSuite) SetupSuite() {
	s.ctx = context.Background()
	gin.SetMode(gin.TestMode)

	testDB, stopDB, err := sdkTestUtils.SetupTestDBWithMigrations(s.ctx, "../db/migration", func(conn *pgxpool.Pool) *db.Queries { return db.New(conn) })
	s.Require().NoError(err)
	s.cleanups = append(s.cleanups, stopDB)
	s.conn, s.queries = testDB.Conn, testDB.Queries

	identity, stopIdentity, err := testutils.StartIdentity()
	s.Require().NoError(err)
	s.cleanups = append(s.cleanups, stopIdentity)
	s.identity = identity

	s.ai = newFakeAIServer()
	s.cleanups = append(s.cleanups, s.ai.server.Close)

	s.T().Setenv("ASSESSMENT_PROVIDER_KEY_ENCRYPTION_KEYS", testEncryption)
	s.box, err = aiProviderKey.NewBox()
	s.Require().NoError(err)
	client, err := ai.NewClient(s.ai.server.URL, ai.Service{Name: aiGateway.ServiceName, Key: testServiceKey})
	s.Require().NoError(err)
	gateway := aiGateway.New(client, testModel, *testDB.Queries, s.box)

	people := func(ctx context.Context, authHeader string, coursePhaseID uuid.UUID) ([]Person, error) {
		if s.peopleCalls != nil {
			*s.peopleCalls++
		}
		if s.peopleErr != nil {
			return nil, s.peopleErr
		}
		if s.people != nil {
			return s.people(ctx, authHeader, coursePhaseID)
		}
		return testPeople(), nil
	}
	s.router = gin.New()
	RegisterRoutes(s.router.Group("/assessment/api/course_phase/:coursePhaseID"), NewActionItemSuggestionService(*testDB.Queries, gateway, people), promptSDK.AuthenticationMiddleware)
}

func (s *SuggestionRouterTestSuite) TearDownSuite() {
	for i := len(s.cleanups) - 1; i >= 0; i-- {
		s.cleanups[i]()
	}
}

func (s *SuggestionRouterTestSuite) SetupTest() {
	s.ai.reset()
	s.peopleErr = nil
	s.peopleCalls = nil
	s.people = nil
}

func TestSuggestionRouterTestSuite(t *testing.T) {
	suite.Run(t, new(SuggestionRouterTestSuite))
}

type phaseOptions struct {
	completed bool
	feedback  bool
	key       bool
}

// newPhase sets up a course phase with subjectID as its student and returns the ids of the
// feedback items in citation order.
func (s *SuggestionRouterTestSuite) newPhase(options phaseOptions) (uuid.UUID, []uuid.UUID) {
	phaseID := uuid.New()
	_, err := s.conn.Exec(s.ctx, `INSERT INTO assessment_completion (course_participation_id, course_phase_id, completed_at, author, completed)
		VALUES ($1, $2, now(), 'Lecturer', $3)`, subjectID, phaseID, options.completed)
	s.Require().NoError(err)

	var itemIDs []uuid.UUID
	if options.feedback {
		// Inserted out of order: the suggestions cite self before peer, whatever the creation order.
		// The tutor item is a student's rating of their tutor, keyed by the tutor's participation, so
		// it is never cited even if it shares the participation id.
		for _, item := range []struct {
			kind, tone, text string
			author           uuid.UUID
		}{
			{"tutor", "positive", "Explains the tutor's tasks well", teammateID},
			{"peer", "negative", "Ada Lovelace missed two standups, Grace covered for her", teammateID},
			{"self", "positive", "I kept the board tidy", subjectID},
		} {
			var id uuid.UUID
			s.Require().NoError(s.conn.QueryRow(s.ctx, `INSERT INTO feedback_items (feedback_type, feedback_text, course_participation_id, course_phase_id, author_course_participation_id, type)
				VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`, item.tone, item.text, subjectID, phaseID, item.author, item.kind).Scan(&id))
			if item.kind != "tutor" {
				itemIDs = append([]uuid.UUID{id}, itemIDs...)
			}
		}
	}

	if options.key {
		sealed, err := s.box.Seal(phaseID, testProviderKey)
		s.Require().NoError(err)
		_, err = s.queries.UpsertAIProviderKey(s.ctx, db.UpsertAIProviderKeyParams{CoursePhaseID: phaseID, EncryptedKey: sealed, KeySuffix: "abcd", SetBy: "Lecturer"})
		s.Require().NoError(err)
	}
	return phaseID, itemIDs
}

func (s *SuggestionRouterTestSuite) post(path, token, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.Header.Set("Authorization", token)
	}
	response := httptest.NewRecorder()
	s.router.ServeHTTP(response, request)
	return response
}

func suggestionPath(phaseID, participationID uuid.UUID) string {
	return "/assessment/api/course_phase/" + phaseID.String() + "/ai/action-item-suggestions/course-participation/" + participationID.String()
}

func eventPath(phaseID, callID uuid.UUID) string {
	return "/assessment/api/course_phase/" + phaseID.String() + "/ai/calls/" + callID.String() + "/events"
}

func (s *SuggestionRouterTestSuite) lecturer(phaseID uuid.UUID) string {
	return s.identity.Token(uuid.NewString(), testutils.LecturerRole(phaseID.String()))
}

func (s *SuggestionRouterTestSuite) TestStreamsTheAnswerThroughWithTheCitedItems() {
	phaseID, itemIDs := s.newPhase(phaseOptions{completed: true, feedback: true, key: true})

	response := s.post(suggestionPath(phaseID, subjectID), s.lecturer(phaseID), "")

	s.Require().Equal(http.StatusOK, response.Code, response.Body.String())
	s.Equal(streamedAnswer, response.Body.String())
	s.Equal("text/event-stream", response.Header().Get("Content-Type"))
	s.Equal(s.ai.callID.String(), response.Header().Get(ai.CallIDHeader))
	s.Equal(itemIDs[0].String()+","+itemIDs[1].String(), response.Header().Get(FeedbackItemsHeader))
	s.Contains(response.Header().Get("Access-Control-Expose-Headers"), ai.CallIDHeader)
	s.Contains(response.Header().Get("Access-Control-Expose-Headers"), FeedbackItemsHeader)
}

func (s *SuggestionRouterTestSuite) TestSendsARedactedCallWithThePhaseKey() {
	phaseID, _ := s.newPhase(phaseOptions{completed: true, feedback: true, key: true})
	token := s.lecturer(phaseID)

	s.Require().Equal(http.StatusOK, s.post(suggestionPath(phaseID, subjectID), token, "").Code)

	requests := s.ai.recorded()
	s.Require().Len(requests, 1)
	request := requests[0]
	s.Equal("/ai/api/course_phase/"+phaseID.String()+"/v1/chat/completions", request.path)
	s.Equal(token, request.header.Get("Authorization"), "the AI server checks the user's own role")
	s.Equal(aiGateway.ServiceName, request.header.Get(ai.ServiceHeader))
	s.Equal(testServiceKey, request.header.Get(ai.ServiceTokenHeader))
	s.Equal(testProviderKey, request.header.Get(ai.ProviderKeyHeader))
	s.Equal(Feature, request.header.Get(ai.FeatureHeader))
	s.Equal(Template, request.header.Get(ai.TemplateHeader))
	s.Equal(TemplateVersion, request.header.Get(ai.TemplateVersionHeader))
	s.Equal(subjectID.String(), request.header.Get(ai.SubjectsHeader))

	chat := decodeChatBody(s.T(), request.body)
	s.Equal(testModel, chat.Model)
	user := chat.Messages[1].Content
	s.Contains(user, "[F1] self-evaluation, positive, by the student: I kept the board tidy")
	s.Contains(user, "[F2] peer evaluation, negative, by Peer 1: [the student] missed two standups, [another person] covered for her")
	s.NotContains(user, "tutor", "tutor items rate the tutor, not the student")
	s.NotContains(user, "[F3]")
	for _, identifier := range []string{"Ada", "Lovelace", "Grace", teammateID.String(), subjectID.String()} {
		s.NotContains(string(request.body), identifier)
	}
}

func (s *SuggestionRouterTestSuite) TestRefusesWithoutWhatTheCallNeeds() {
	tests := map[string]phaseOptions{
		"assessment not complete": {completed: false, feedback: true, key: true},
		"no feedback":             {completed: true, feedback: false, key: true},
		"no Logos key":            {completed: true, feedback: true, key: false},
	}
	for name, options := range tests {
		phaseID, _ := s.newPhase(options)
		response := s.post(suggestionPath(phaseID, subjectID), s.lecturer(phaseID), "")
		s.Equal(http.StatusConflict, response.Code, name)
	}

	phaseID, _ := s.newPhase(phaseOptions{completed: true, feedback: true, key: true})
	s.Equal(http.StatusConflict, s.post(suggestionPath(phaseID, uuid.New()), s.lecturer(phaseID), "").Code, "a student without an assessment")
	s.Empty(s.ai.recorded(), "no refused request may reach the AI server")
}

func (s *SuggestionRouterTestSuite) TestFailsClosedWithoutThePeopleToRedact() {
	phaseID, _ := s.newPhase(phaseOptions{completed: true, feedback: true, key: true})
	s.peopleErr = errors.New("core is down")

	s.Equal(http.StatusBadGateway, s.post(suggestionPath(phaseID, subjectID), s.lecturer(phaseID), "").Code)
	s.Empty(s.ai.recorded())
}

func (s *SuggestionRouterTestSuite) TestPassesTheAIServersRefusalOn() {
	phaseID, _ := s.newPhase(phaseOptions{completed: true, feedback: true, key: true})
	s.ai.errorStatus = http.StatusForbidden

	response := s.post(suggestionPath(phaseID, subjectID), s.lecturer(phaseID), "")

	s.Equal(http.StatusForbidden, response.Code)
	s.JSONEq(`{"error":"model not allowed"}`, response.Body.String())
}

// firstWrite closes started when the handler writes its first streamed bytes.
type firstWrite struct {
	*httptest.ResponseRecorder
	once    sync.Once
	started chan struct{}
}

func (w *firstWrite) Write(body []byte) (int, error) {
	w.once.Do(func() { close(w.started) })
	return w.ResponseRecorder.Write(body)
}

// streamWarnings runs a suggestion request whose stream ends as streamEnd says, cancels the request
// once the stream has started when abort is set, and returns the warnings logged.
func (s *SuggestionRouterTestSuite) streamWarnings(streamEnd string, abort bool) []*logrus.Entry {
	phaseID, _ := s.newPhase(phaseOptions{completed: true, feedback: true, key: true})
	s.ai.mu.Lock()
	s.ai.streamEnd = streamEnd
	s.ai.mu.Unlock()
	hook := logtest.NewGlobal()
	defer hook.Reset()

	ctx, cancel := context.WithCancel(s.ctx)
	defer cancel()
	recorder := &firstWrite{ResponseRecorder: httptest.NewRecorder(), started: make(chan struct{})}
	if abort {
		go func() {
			select {
			case <-recorder.started:
			case <-time.After(10 * time.Second):
			}
			cancel()
		}()
	}
	request := httptest.NewRequestWithContext(ctx, http.MethodPost, suggestionPath(phaseID, subjectID), nil)
	request.Header.Set("Authorization", s.lecturer(phaseID))
	s.router.ServeHTTP(recorder, request)

	select {
	case <-recorder.started:
	default:
		s.Fail("the stream never started")
	}
	var warnings []*logrus.Entry
	for _, entry := range hook.AllEntries() {
		if entry.Level == logrus.WarnLevel {
			warnings = append(warnings, entry)
		}
	}
	return warnings
}

func (s *SuggestionRouterTestSuite) TestStaysQuietWhenTheReviewerAborts() {
	s.Empty(s.streamWarnings("hang", true))
}

func (s *SuggestionRouterTestSuite) TestWarnsWhenTheAIServerBreaksOffTheStream() {
	warnings := s.streamWarnings("break", false)

	s.Require().Len(warnings, 1)
	s.Equal("The AI server's stream ended early", warnings[0].Message)
}

func (s *SuggestionRouterTestSuite) TestAuthorizationMatrix() {
	phaseID, _ := s.newPhase(phaseOptions{completed: true, feedback: true, key: true})
	phase := phaseID.String()

	s.Equal(http.StatusOK, s.post(suggestionPath(phaseID, subjectID), s.identity.Token(uuid.NewString(), promptSDK.PromptAdmin), "").Code, "PromptAdmin")
	s.Equal(http.StatusOK, s.post(suggestionPath(phaseID, subjectID), s.lecturer(phaseID), "").Code, "CourseLecturer")

	refused := map[string]string{
		"no token":                           "",
		"PromptLecturer without course role": s.identity.Token(uuid.NewString(), promptSDK.PromptLecturer),
		"student":                            s.identity.Token(uuid.NewString(), phase+"-Student"),
		"lecturer of another phase":          s.lecturer(uuid.New()),
	}
	before := len(s.ai.recorded())
	for name, token := range refused {
		expected := http.StatusForbidden
		if token == "" {
			expected = http.StatusUnauthorized
		}
		s.Equal(expected, s.post(suggestionPath(phaseID, subjectID), token, "").Code, "suggestions: %s", name)
		s.Equal(expected, s.post(eventPath(phaseID, uuid.New()), token, `{"type":"shown"}`).Code, "events: %s", name)
	}
	s.Len(s.ai.recorded(), before, "no refused request may reach the AI server")
}

// A tutor gets suggestions for a student of a team they lead. Their own token cannot read the
// tutors' logins or the course staff, so both directory routes get it together with the service key.
func (s *SuggestionRouterTestSuite) TestTutorGetsSuggestionsForAStudentOfTheirOwnTeam() {
	phaseID, _ := s.newPhase(phaseOptions{completed: true, feedback: true, key: true})
	var directoryCallers []string
	startDirectorySources(s.T(), directorySources{hasTeams: true, directoryStatus: http.StatusOK, staffStatus: http.StatusOK, directoryCallers: &directoryCallers})
	s.people = NewPeopleFetcher(testDirectoryKey)
	token := s.identity.Token(uuid.NewString(), testutils.EditorRole(phaseID.String()))

	response := s.post(suggestionPath(phaseID, subjectID), token, "")

	s.Require().Equal(http.StatusOK, response.Code, response.Body.String())
	s.Equal(streamedAnswer, response.Body.String())
	s.Equal([]string{token, token}, directoryCallers, "the team phase and core each answered the tutor's token")
	requests := s.ai.recorded()
	s.Require().Len(requests, 1)
	for _, identifier := range []string{"Ada", "Lovelace", "Grace", teammateID.String(), subjectID.String()} {
		s.NotContains(string(requests[0].body), identifier)
	}
}

// The team scope confines a tutor to the students of their own teams before anything is loaded or
// sent. A lecturer asking for the same unknown student gets 409 instead.
func (s *SuggestionRouterTestSuite) TestRefusesATutorForAStudentOutsideTheirTeams() {
	phaseID, _ := s.newPhase(phaseOptions{completed: true, feedback: true, key: true})
	startDirectorySources(s.T(), directorySources{hasTeams: true, directoryStatus: http.StatusOK, staffStatus: http.StatusOK})
	peopleCalls := 0
	s.peopleCalls = &peopleCalls

	response := s.post(suggestionPath(phaseID, uuid.New()), s.identity.Token(uuid.NewString(), testutils.EditorRole(phaseID.String())), "")

	s.Equal(http.StatusForbidden, response.Code)
	s.JSONEq(`{"error":"access restricted to assigned team"}`, response.Body.String())
	s.Zero(peopleCalls, "the directory is not even loaded")
	s.Empty(s.ai.recorded(), "no request reaches the AI server")
}

// With a source of the directory down the tutor's request fails closed, like a lecturer's.
func (s *SuggestionRouterTestSuite) TestTutorRequestFailsClosedWithoutACompleteDirectory() {
	phaseID, _ := s.newPhase(phaseOptions{completed: true, feedback: true, key: true})
	startDirectorySources(s.T(), directorySources{hasTeams: true, directoryStatus: http.StatusOK, staffStatus: http.StatusServiceUnavailable})
	s.people = NewPeopleFetcher(testDirectoryKey)

	response := s.post(suggestionPath(phaseID, subjectID), s.identity.Token(uuid.NewString(), testutils.EditorRole(phaseID.String())), "")

	s.Equal(http.StatusBadGateway, response.Code)
	s.Empty(s.ai.recorded(), "nothing is sent without the complete directory")
}

func (s *SuggestionRouterTestSuite) TestForwardsOversightEvents() {
	phaseID, _ := s.newPhase(phaseOptions{key: true})
	callID, targetID := uuid.New(), uuid.New()
	token := s.lecturer(phaseID)

	response := s.post(eventPath(phaseID, callID), token, `{"type":"edited","editDistance":7,"targetId":"`+targetID.String()+`"}`)

	s.Require().Equal(http.StatusCreated, response.Code, response.Body.String())
	requests := s.ai.recorded()
	s.Require().Len(requests, 1)
	s.Equal("/ai/api/course_phase/"+phaseID.String()+"/calls/"+callID.String()+"/events", requests[0].path)
	s.Equal(token, requests[0].header.Get("Authorization"))
	s.Equal(testServiceKey, requests[0].header.Get(ai.ServiceTokenHeader))
	var event ai.EventRequest
	s.Require().NoError(json.Unmarshal(requests[0].body, &event))
	s.Equal(ai.EventEdited, event.Type)
	s.Equal(7, *event.EditDistance)
	s.Equal(targetID, *event.TargetID)
}

func (s *SuggestionRouterTestSuite) TestRefusesInvalidAndUnknownEvents() {
	phaseID, _ := s.newPhase(phaseOptions{key: true})
	token := s.lecturer(phaseID)

	for _, body := range []string{`{"type":"edited"}`, `{"type":"liked"}`, `{}`, `not json`} {
		s.Equal(http.StatusBadRequest, s.post(eventPath(phaseID, uuid.New()), token, body).Code, body)
	}
	s.Empty(s.ai.recorded(), "an invalid event never reaches the AI server")

	s.ai.eventStatus = http.StatusNotFound
	s.Equal(http.StatusNotFound, s.post(eventPath(phaseID, uuid.New()), token, `{"type":"rejected"}`).Code)
}
