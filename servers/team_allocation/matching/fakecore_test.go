package matching

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
)

type fakeParticipant struct {
	id           uuid.UUID
	firstName    string
	lastName     string
	email        string
	passStatus   string
	studyProgram string         // "Informatics" when empty
	prevData     map[string]any // the data of earlier phases, empty when nil
}

// fakeCore answers the core routes the matching calls and records the mails and pass status
// changes it receives.
type fakeCore struct {
	mu            sync.Mutex
	participants  map[uuid.UUID][]fakeParticipant
	mails         []manualMailRequest
	passStatus    []passStatusUpdate
	failingEmails map[string]bool
	rejectMails   bool
	studyPrograms []studyProgram                   // nil answers 404
	questions     map[uuid.UUID][]exportedQuestion // a phase without an entry answers 404
	server        *httptest.Server
}

func newFakeCore(t *testing.T) *fakeCore {
	core := &fakeCore{participants: make(map[uuid.UUID][]fakeParticipant), failingEmails: make(map[string]bool), questions: make(map[uuid.UUID][]exportedQuestion)}
	core.server = httptest.NewServer(http.HandlerFunc(core.handle))
	t.Cleanup(core.server.Close)
	return core
}

func (f *fakeCore) setParticipants(coursePhaseID uuid.UUID, participants ...fakeParticipant) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.participants[coursePhaseID] = participants
}

func (f *fakeCore) recordedMails() []manualMailRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]manualMailRequest(nil), f.mails...)
}

func (f *fakeCore) recordedPassStatus() []passStatusUpdate {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]passStatusUpdate(nil), f.passStatus...)
}

func (f *fakeCore) reset() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.mails, f.passStatus = nil, nil
	f.failingEmails = make(map[string]bool)
	f.rejectMails = false
	f.studyPrograms = nil
}

func (f *fakeCore) setStudyPrograms(programs ...studyProgram) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.studyPrograms = programs
}

func (f *fakeCore) setQuestions(coursePhaseID uuid.UUID, questions ...exportedQuestion) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.questions[coursePhaseID] = questions
}

func (f *fakeCore) handle(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	switch {
	case r.Method == http.MethodGet && len(parts) == 4 && parts[1] == "course_phases" && parts[3] == "participations":
		phaseID := uuid.MustParse(parts[2])
		participations := make([]map[string]any, 0)
		for _, p := range f.participants[phaseID] {
			studyProgram, prevData := p.studyProgram, p.prevData
			if studyProgram == "" {
				studyProgram = "Informatics"
			}
			if prevData == nil {
				prevData = map[string]any{}
			}
			participations = append(participations, map[string]any{
				"coursePhaseID":         phaseID,
				"courseParticipationID": p.id,
				"passStatus":            p.passStatus,
				"student": map[string]any{
					"id": uuid.New(), "firstName": p.firstName, "lastName": p.lastName, "email": p.email,
					"gender": "female", "nationality": "DE", "studyProgram": studyProgram, "studyDegree": "bachelor",
				},
				"prevData": prevData,
			})
		}
		writeJSON(w, map[string]any{"participations": participations, "resolutions": []any{}})
	case r.Method == http.MethodGet && len(parts) == 4 && parts[1] == "course_phases" && parts[3] == "exported_application_questions":
		questions, ok := f.questions[uuid.MustParse(parts[2])]
		if !ok {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, map[string]any{"applicationCoursePhaseID": uuid.New(), "questions": questions})
	case r.Method == http.MethodGet && len(parts) == 2 && parts[1] == "study-programs":
		if f.studyPrograms == nil {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, f.studyPrograms)
	case r.Method == http.MethodGet && len(parts) == 3 && parts[1] == "course_phases":
		writeJSON(w, map[string]any{"id": parts[2], "name": "Team Phase"})
	case r.Method == http.MethodPost && len(parts) == 4 && parts[1] == "mailing" && parts[3] == "manual":
		if f.rejectMails {
			http.Error(w, "mailing is off", http.StatusBadRequest)
			return
		}
		var request manualMailRequest
		_ = json.NewDecoder(r.Body).Decode(&request)
		f.mails = append(f.mails, request)
		report := manualMailReport{SuccessfulEmails: []string{}, FailedEmails: []string{}}
		for _, id := range request.RecipientCourseParticipationIDs {
			for _, p := range f.participants[uuid.MustParse(parts[2])] {
				if p.id != id {
					continue
				}
				if f.failingEmails[p.email] {
					report.FailedEmails = append(report.FailedEmails, p.email)
				} else {
					report.SuccessfulEmails = append(report.SuccessfulEmails, p.email)
				}
			}
		}
		writeJSON(w, report)
	case r.Method == http.MethodPut && len(parts) == 4 && parts[1] == "course_phases" && parts[3] == "participations":
		var updates []passStatusUpdate
		_ = json.NewDecoder(r.Body).Decode(&updates)
		f.passStatus = append(f.passStatus, updates...)
		writeJSON(w, map[string]any{})
	default:
		http.NotFound(w, r)
	}
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}
