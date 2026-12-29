package gateway

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	"github.com/prompt-edu/prompt-sdk/ai"
	"github.com/prompt-edu/prompt-sdk/keycloakTokenVerifier"
	"github.com/prompt-edu/prompt-sdk/serviceAuth"
	sdkUtils "github.com/prompt-edu/prompt-sdk/utils"
	"github.com/prompt-edu/prompt/servers/ai/bodyLimit"
	"github.com/prompt-edu/prompt/servers/ai/calls"
	"github.com/prompt-edu/prompt/servers/ai/feature"
	log "github.com/sirupsen/logrus"
)

const (
	maxRequestBytes   = 4 << 20
	totalTimeout      = 10 * time.Minute
	idleTimeout       = 2 * time.Minute
	completionTimeout = 10 * time.Second
)

var errMissingKey = errors.New("the request must carry the phase's Logos key in " + ai.ProviderKeyHeader)

type Gateway struct {
	providerURL    *url.URL
	allowedModels  map[string]bool
	phaseTypes     *phaseTypes
	participations *phaseParticipations
	calls          *calls.Service
	modelsClient   *http.Client
	totalTimeout   time.Duration
	idleTimeout    time.Duration
}

func New(providerURL *url.URL, allowedModels []string, coreURL string, callService *calls.Service) *Gateway {
	allowed := make(map[string]bool, len(allowedModels))
	for _, model := range allowedModels {
		allowed[model] = true
	}
	return &Gateway{
		providerURL:    providerURL,
		allowedModels:  allowed,
		phaseTypes:     &phaseTypes{coreURL: coreURL},
		participations: &phaseParticipations{coreURL: coreURL},
		calls:          callService,
		modelsClient:   &http.Client{Timeout: 10 * time.Second},
		totalTimeout:   totalTimeout,
		idleTimeout:    idleTimeout,
	}
}

// Only phase services reach these routes, and PromptLecturer never: the SDK admits it for every course phase.
func RegisterRoutes(coursePhaseAPI *gin.RouterGroup, gateway *Gateway, serviceKeys serviceAuth.Keys) {
	v1 := coursePhaseAPI.Group("/v1",
		serviceAuth.Middleware(serviceKeys, ai.ServiceHeader, ai.ServiceTokenHeader),
		promptSDK.AuthenticationMiddleware(promptSDK.PromptAdmin, promptSDK.CourseLecturer, promptSDK.CourseEditor))
	v1.POST("/chat/completions", bodyLimit.WithLimit(maxRequestBytes), gateway.chatCompletions)
	v1.GET("/models", gateway.listModels)
}

func (g *Gateway) chatCompletions(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		c.JSON(http.StatusBadRequest, sdkUtils.ErrorResponse{Error: "invalid course phase id"})
		return
	}
	service, ok := serviceAuth.ServiceName(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, sdkUtils.ErrorResponse{Error: "invalid service credentials"})
		return
	}
	user, _ := keycloakTokenVerifier.GetTokenUser(c)
	request := calls.Request{
		CoursePhaseID:   coursePhaseID,
		ActorID:         user.ID,
		ActorRole:       actorRole(user),
		Issuer:          tokenIssuer(c.GetHeader("Authorization")),
		CallerService:   service,
		Feature:         c.GetHeader(ai.FeatureHeader),
		Template:        c.GetHeader(ai.TemplateHeader),
		TemplateVersion: c.GetHeader(ai.TemplateVersionHeader),
	}
	if !dropInvalidLabels(&request.Feature, &request.Template, &request.TemplateVersion) {
		g.deny(c, request, http.StatusBadRequest, "invalid_label",
			ai.FeatureHeader+", "+ai.TemplateHeader+" and "+ai.TemplateVersionHeader+" take letters, digits, '.', '_' and '-', at most 128")
		return
	}

	body, err := io.ReadAll(c.Request.Body)
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		g.deny(c, request, http.StatusRequestEntityTooLarge, "request_too_large", "the request body is larger than 4 MiB")
		return
	}
	if err != nil {
		g.deny(c, request, http.StatusBadRequest, "invalid_request", "the request body could not be read")
		return
	}
	prepared, err := prepare(body)
	if err != nil {
		g.deny(c, request, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	request.Model, request.Params, request.Streamed, request.Body = prepared.model, prepared.params, prepared.streamed, prepared.body
	if !g.allowedModels[request.Model] {
		g.deny(c, request, http.StatusBadRequest, "model_not_allowed", "the model is not allowed")
		return
	}
	if request.Subjects, err = parseSubjects(c.GetHeader(ai.SubjectsHeader)); err != nil {
		g.deny(c, request, http.StatusBadRequest, "invalid_subjects", fmt.Sprintf("%s must list at most %d course participation ids", ai.SubjectsHeader, ai.MaxSubjects))
		return
	}
	logosKey, err := providerKey(c)
	if err != nil {
		g.deny(c, request, http.StatusBadRequest, "provider_key_missing", err.Error())
		return
	}
	phaseType, err := g.phaseTypes.resolve(c.Request.Context(), coursePhaseID, c.GetHeader("Authorization"))
	if err != nil {
		log.WithError(err).Error("Could not resolve the phase type")
		c.JSON(http.StatusBadGateway, sdkUtils.ErrorResponse{Error: "could not resolve the course phase"})
		return
	}
	if err := feature.CheckFor(request.Feature, phaseType, request.CallerService); err != nil {
		g.deny(c, request, http.StatusBadRequest, "feature_not_allowed", err.Error())
		return
	}
	if len(request.Subjects) > 0 {
		inPhase, err := g.participations.containsAll(c.Request.Context(), coursePhaseID, c.GetHeader("Authorization"), request.Subjects)
		if err != nil {
			log.WithError(err).Error("Could not resolve the participations of the course phase")
			c.JSON(http.StatusBadGateway, sdkUtils.ErrorResponse{Error: "could not resolve the participations of the course phase"})
			return
		}
		if !inPhase {
			g.deny(c, request, http.StatusBadRequest, "invalid_subjects", ai.SubjectsHeader+" must only name course participations of the course phase")
			return
		}
	}

	callID, err := g.calls.Begin(c.Request.Context(), request)
	if err != nil {
		log.WithError(err).Error("Could not record the AI call, so it is not forwarded")
		c.JSON(http.StatusServiceUnavailable, sdkUtils.ErrorResponse{Error: "the AI call could not be recorded"})
		return
	}
	c.Header(ai.CallIDHeader, callID.String())
	g.forward(c, callID, logosKey, request)
}

func (g *Gateway) deny(c *gin.Context, request calls.Request, status int, errorCode, message string) {
	callID, err := g.calls.Deny(c.Request.Context(), request, status, errorCode)
	if err != nil {
		log.WithError(err).Error("Could not record the denied AI call")
		c.JSON(http.StatusServiceUnavailable, sdkUtils.ErrorResponse{Error: "the AI call could not be recorded"})
		return
	}
	c.Header(ai.CallIDHeader, callID.String())
	c.JSON(status, sdkUtils.ErrorResponse{Error: message})
}

func (g *Gateway) listModels(c *gin.Context) {
	if _, err := uuid.Parse(c.Param("coursePhaseID")); err != nil {
		c.JSON(http.StatusBadRequest, sdkUtils.ErrorResponse{Error: "invalid course phase id"})
		return
	}
	logosKey, err := providerKey(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, sdkUtils.ErrorResponse{Error: err.Error()})
		return
	}

	available, err := g.providerModels(c, logosKey)
	if err != nil {
		log.WithError(err).Warn("Could not list the provider's models")
		c.JSON(http.StatusBadGateway, sdkUtils.ErrorResponse{Error: "the AI provider did not list its models"})
		return
	}
	models := make([]json.RawMessage, 0, len(available))
	for _, model := range available {
		var entry struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(model, &entry) == nil && g.allowedModels[entry.ID] {
			models = append(models, model)
		}
	}
	c.JSON(http.StatusOK, gin.H{"object": "list", "data": models})
}

func (g *Gateway) providerModels(c *gin.Context, logosKey string) ([]json.RawMessage, error) {
	request, err := http.NewRequestWithContext(c.Request.Context(), http.MethodGet, g.providerURL.JoinPath("models").String(), nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+logosKey)
	response, err := g.modelsClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return nil, errors.New("the provider answered " + response.Status)
	}
	var listing struct {
		Data []json.RawMessage `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&listing); err != nil {
		return nil, err
	}
	return listing.Data, nil
}

func providerKey(c *gin.Context) (string, error) {
	logosKey := strings.TrimSpace(c.GetHeader(ai.ProviderKeyHeader))
	// Removed so gin's panic recovery, which masks only Authorization, cannot print it.
	c.Request.Header.Del(ai.ProviderKeyHeader)
	if !ai.ValidProviderKey(logosKey) {
		return "", errMissingKey
	}
	return logosKey, nil
}

// dropInvalidLabels clears every label the contract does not accept, so a refused value is never stored.
func dropInvalidLabels(labels ...*string) bool {
	valid := true
	for _, label := range labels {
		if *label != "" && !ai.ValidLabel(*label) {
			*label, valid = "", false
		}
	}
	return valid
}

func actorRole(user keycloakTokenVerifier.TokenUser) string {
	switch {
	case user.Roles[promptSDK.PromptAdmin]:
		return promptSDK.PromptAdmin
	case user.IsLecturer:
		return promptSDK.CourseLecturer
	default:
		return promptSDK.CourseEditor
	}
}
