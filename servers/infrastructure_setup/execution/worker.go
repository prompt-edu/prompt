package execution

import (
	"context"
	"errors"
	"fmt"
	"github.com/prompt-edu/prompt-sdk/tracing"
	"math/rand"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	db "github.com/prompt-edu/prompt/servers/infrastructure_setup/db/sqlc"
	"github.com/prompt-edu/prompt/servers/infrastructure_setup/provider"
	log "github.com/sirupsen/logrus"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	maxWorkers  = 5
	maxRetries  = 3
	baseBackoff = time.Second

	// workerTimeout caps how long one run may keep its instances claimed.
	workerTimeout = 30 * time.Minute
	// staleClaimAge is how long an instance may stay claimed before a sweep treats it
	// as abandoned. It exceeds workerTimeout, so a sweep never takes work another
	// process is still doing.
	staleClaimAge = workerTimeout + 15*time.Minute
	// staleSweepInterval is how often the sweeper looks for abandoned claims.
	staleSweepInterval = 10 * time.Minute
	// statusWriteTimeout bounds the writes that record an instance's outcome.
	statusWriteTimeout = 30 * time.Second
)

// attemptTimeout bounds one provider call. A resource with many members issues one
// request per member, so the providers' per-request timeout alone still lets a single
// slow provider eat the whole run. Shortened by tests.
var attemptTimeout = 5 * time.Minute

// staleClaimMessage is what the lecturer sees on an instance whose run died.
const staleClaimMessage = "the run was interrupted before this resource finished; retry it"

// Registry maps provider type strings to provider factory functions.
// Populated by main.go during startup.
var Registry = map[string]func(credentials []byte) (provider.Provider, error){}

// Worker processes pending resource instances.
// It is safe to call concurrently: a semaphore limits parallelism to maxWorkers.
type Worker struct {
	pool     *pgxpool.Pool
	queries  *db.Queries
	resolver TargetResolver
}

// NewWorker creates a Worker.
func NewWorker(pool *pgxpool.Pool) *Worker {
	queries := db.New(pool)
	return &Worker{pool: pool, queries: queries, resolver: NewCoreTargetResolver(queries)}
}

// NewWorkerWithResolver creates a Worker with an injected resolver for tests.
func NewWorkerWithResolver(pool *pgxpool.Pool, resolver TargetResolver) *Worker {
	return &Worker{pool: pool, queries: db.New(pool), resolver: resolver}
}

// RunPendingInstances processes all pending instances for the given course phase.
// Spawning is done in a goroutine so the HTTP handler returns immediately.
func (w *Worker) RunPendingInstances(ctx context.Context, authHeader string, coursePhaseID uuid.UUID) {
	background := tracing.Detach(ctx)
	go func() {
		ctx, cancel := context.WithTimeout(background, workerTimeout)
		defer cancel()

		entry := log.WithField("coursePhaseID", coursePhaseID)
		entry.Info("execution worker: run started")
		if err := w.processPhase(ctx, authHeader, coursePhaseID); err != nil {
			entry.WithError(err).Error("execution worker: processPhase failed")
			return
		}
		entry.Info("execution worker: run finished")
	}()
}

func (w *Worker) processPhase(ctx context.Context, authHeader string, coursePhaseID uuid.UUID) error {
	instances, err := w.queries.ClaimPendingInstances(ctx, coursePhaseID)
	if err != nil {
		return fmt.Errorf("claim pending instances: %w", err)
	}
	if len(instances) == 0 {
		return nil
	}

	// Everything below runs on instances that are already claimed, so a failure here
	// has to hand them back. Leaving them in_progress would keep the phase from ever
	// being triggered again (a non-terminal instance answers 409) and put them out of
	// reach of Retry, which only takes a terminal instance.
	configs, err := w.resourceConfigsByID(ctx, coursePhaseID)
	if err != nil {
		return w.failClaimed(ctx, instances, err)
	}

	targets, err := w.targetsByScope(ctx, authHeader, coursePhaseID, instances, configs)
	if err != nil {
		return w.failClaimed(ctx, instances, err)
	}

	var wg sync.WaitGroup
	sem := make(chan struct{}, maxWorkers)

	for _, inst := range instances {
		wg.Add(1)
		sem <- struct{}{}
		go func(inst db.ResourceInstance) {
			defer func() {
				<-sem
				wg.Done()
			}()
			entry := log.WithField("instanceID", inst.ID)
			entry.Info("execution worker: instance started")
			if err := w.processInstance(ctx, inst, configs, targets); err != nil {
				entry.WithError(err).Error("execution worker: processInstance failed")
				return
			}
			entry.Info("execution worker: instance finished")
		}(inst)
	}

	wg.Wait()
	return nil
}

func (w *Worker) resourceConfigsByID(ctx context.Context, coursePhaseID uuid.UUID) (map[uuid.UUID]db.ResourceConfig, error) {
	list, err := w.queries.ListResourceConfigs(ctx, coursePhaseID)
	if err != nil {
		return nil, fmt.Errorf("list resource configs: %w", err)
	}
	configs := make(map[uuid.UUID]db.ResourceConfig, len(list))
	for _, cfg := range list {
		configs[cfg.ID] = cfg
	}
	return configs, nil
}

// targetsByScope resolves each scope present in the claimed instances exactly once.
// Resolution hits core over HTTP, so doing it per instance would issue two requests
// per resource rather than two per scope.
func (w *Worker) targetsByScope(
	ctx context.Context,
	authHeader string,
	coursePhaseID uuid.UUID,
	instances []db.ResourceInstance,
	configs map[uuid.UUID]db.ResourceConfig,
) (map[db.ResourceScope]targetIndex, error) {
	scopes := make(map[db.ResourceScope]struct{})
	for _, inst := range instances {
		if cfg, ok := configs[inst.ResourceConfigID]; ok {
			scopes[cfg.Scope] = struct{}{}
		}
	}

	resolved := make(map[db.ResourceScope]targetIndex, len(scopes))
	for scope := range scopes {
		targets, err := w.resolver.ResolveTargets(ctx, authHeader, coursePhaseID, scope)
		if err != nil {
			return nil, fmt.Errorf("resolve targets for scope %s: %w", scope, err)
		}
		resolved[scope] = newTargetIndex(targets)
	}
	return resolved, nil
}

// targetIndex looks up a provisioning target by the identifier stored on the instance.
type targetIndex struct {
	byTeam    map[uuid.UUID]ProvisioningTarget
	byStudent map[uuid.UUID]ProvisioningTarget
}

func newTargetIndex(targets []ProvisioningTarget) targetIndex {
	index := targetIndex{
		byTeam:    make(map[uuid.UUID]ProvisioningTarget),
		byStudent: make(map[uuid.UUID]ProvisioningTarget),
	}
	for _, target := range targets {
		if target.TeamID != nil {
			index.byTeam[*target.TeamID] = target
		}
		if target.CourseParticipationID != nil {
			index.byStudent[*target.CourseParticipationID] = target
		}
	}
	return index
}

func (i targetIndex) find(inst db.ResourceInstance) (ProvisioningTarget, bool) {
	if inst.TeamID != nil {
		target, ok := i.byTeam[*inst.TeamID]
		return target, ok
	}
	if inst.CourseParticipationID != nil {
		target, ok := i.byStudent[*inst.CourseParticipationID]
		return target, ok
	}
	return ProvisioningTarget{}, false
}

// processInstance executes a single claimed resource instance with retry/backoff.
func (w *Worker) processInstance(
	ctx context.Context,
	inst db.ResourceInstance,
	configs map[uuid.UUID]db.ResourceConfig,
	targets map[db.ResourceScope]targetIndex,
) error {
	config, ok := configs[inst.ResourceConfigID]
	if !ok {
		return w.failInstance(ctx, inst.ID, "resource config no longer exists")
	}

	target, ok := targets[config.Scope].find(inst)
	if !ok {
		return w.failInstance(ctx, inst.ID, "resource instance target no longer exists")
	}

	// From here on the run knows who the instance is for, so a failure still records
	// them: that is what shows a team's members that their resource failed.
	fail := func(message string) error {
		w.recordMembers(ctx, inst.ID, target, nil, false)
		return w.failInstance(ctx, inst.ID, message)
	}

	providerCfg, err := w.queries.GetProviderConfig(ctx, db.GetProviderConfigParams{
		CoursePhaseID: inst.CoursePhaseID,
		ProviderType:  config.ProviderType,
	})
	if err != nil {
		return fail(fmt.Sprintf("load provider config: %v", err))
	}

	factory, ok := Registry[string(config.ProviderType)]
	if !ok {
		return fail(fmt.Sprintf("unknown provider type: %s", config.ProviderType))
	}
	prov, err := factory(providerCfg.Credentials)
	if err != nil {
		return fail(fmt.Sprintf("build provider: %v", err))
	}

	resolvedName, err := ResolveName(config.NameTemplate, target.TemplateData)
	if err != nil {
		return fail(fmt.Sprintf("resolve name: %v", err))
	}

	permissionMap, err := ParsePermissionMapping(config.PermissionMapping)
	if err != nil {
		return fail(fmt.Sprintf("parse permission map: %v", err))
	}
	extraConfig, err := ParseExtraConfig(config.ResourceExtraConfig)
	if err != nil {
		return fail(fmt.Sprintf("parse extra config: %v", err))
	}
	extraConfig, err = ResolveTemplatedExtraConfig(extraConfig, prov.TemplatedExtraConfigKeys(), target.TemplateData)
	if err != nil {
		return fail(fmt.Sprintf("resolve extra config: %v", err))
	}

	w.recordLabels(ctx, inst.ID, target.DisplayName(), resolvedName)

	input := provider.CreateResourceInput{
		Name:               resolvedName,
		ResourceType:       config.ResourceType,
		Members:            target.Members,
		PermissionMapping:  permissionMap,
		ExtraConfig:        extraConfig,
		StableKey:          StableKey(inst),
		ExistingExternalID: stringValue(inst.ExternalID),
	}

	resource, err := w.createWithRetry(ctx, prov, input, inst.ID)
	if err != nil {
		// The lecturer sees a redacted message; the full error stays in the log.
		log.WithError(err).WithField("instanceID", inst.ID).Warn("provider resource creation failed")
		return fail(provider.UserFacingMessage(err))
	}

	// A member the phase could not resolve at all never reaches the provider, so its
	// warning has to be carried here or the instance would report a clean success. The
	// slice is fresh: one target is shared by every config at its scope, and instances
	// run concurrently.
	warnings := make([]string, 0, len(target.Warnings)+len(resource.Warnings))
	warnings = append(warnings, target.Warnings...)
	for _, warning := range resource.Warnings {
		warnings = append(warnings, warning.Text)
	}

	w.recordMembers(ctx, inst.ID, target, resource.Warnings, true)
	if len(warnings) > 0 {
		return w.markPartial(ctx, inst.ID, resource, strings.Join(warnings, "; "))
	}

	return w.markCreated(ctx, inst.ID, resource)
}

// memberAccess lists the people a run was for and, in the same order, whether each was
// granted access. A person is let in only when the resource exists, an email could be
// resolved for them, and no warning names them. Someone listed twice (a member who is
// also a tutor) counts once, granted if either entry was.
func memberAccess(target ProvisioningTarget, warnings []provider.Warning, resourceExists bool) ([]uuid.UUID, []bool) {
	denied := make(map[string]struct{})
	for _, warning := range warnings {
		for _, email := range warning.Members {
			denied[strings.ToLower(email)] = struct{}{}
		}
	}

	ids := make([]uuid.UUID, 0, len(target.People))
	granted := make([]bool, 0, len(target.People))
	position := make(map[uuid.UUID]int, len(target.People))
	for _, person := range target.People {
		_, isDenied := denied[strings.ToLower(person.Email)]
		access := resourceExists && person.Email != "" && !isDenied

		if index, seen := position[person.CourseParticipationID]; seen {
			granted[index] = granted[index] || access
			continue
		}
		position[person.CourseParticipationID] = len(ids)
		ids = append(ids, person.CourseParticipationID)
		granted = append(granted, access)
	}
	return ids, granted
}

// recordMembers replaces who the instance was provisioned for with this run's people.
// It runs before the status write, so the status a reader sees next already belongs
// with these members. Like the labels, a write error is logged rather than failing a
// run whose resource exists.
func (w *Worker) recordMembers(ctx context.Context, id uuid.UUID, target ProvisioningTarget, warnings []provider.Warning, resourceExists bool) {
	ids, granted := memberAccess(target, warnings, resourceExists)

	writeCtx, cancel := statusWriteContext(ctx)
	defer cancel()

	err := w.replaceMembers(writeCtx, id, ids, granted)
	if err != nil {
		log.WithError(err).WithField("instanceID", id).
			Warn("execution worker: recording the instance members failed")
	}
}

func (w *Worker) replaceMembers(ctx context.Context, id uuid.UUID, ids []uuid.UUID, granted []bool) error {
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer promptSDK.DeferDBRollback(tx, ctx)

	if err := writeMembers(ctx, w.queries.WithTx(tx), id, ids, granted); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// writeMembers replaces an instance's member rows. The caller owns the transaction, so
// the old rows never stay beside the new ones.
func writeMembers(ctx context.Context, q *db.Queries, id uuid.UUID, ids []uuid.UUID, granted []bool) error {
	if err := q.DeleteInstanceMembers(ctx, id); err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	return q.InsertInstanceMembers(ctx, db.InsertInstanceMembersParams{
		ResourceInstanceID:     id,
		CourseParticipationIds: ids,
		Granted:                granted,
	})
}

func (w *Worker) createWithRetry(ctx context.Context, prov provider.Provider, input provider.CreateResourceInput, instanceID uuid.UUID) (*provider.Resource, error) {
	var lastErr error
	for attempt := 0; attempt < maxRetries; attempt++ {
		if attempt > 0 {
			backoff := baseBackoff * (1 << uint(attempt-1))
			// Add up to 20% jitter.
			jitter := time.Duration(rand.Int63n(int64(backoff / 5)))
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff + jitter):
			}
		}

		resource, err := w.createOnce(ctx, prov, input)
		if err == nil {
			return resource, nil
		}
		lastErr = err

		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if !worthRetrying(err) {
			return nil, err
		}

		log.WithFields(log.Fields{
			"instanceID": instanceID,
			"attempt":    attempt + 1,
			"error":      err,
		}).Warn("execution worker: retry")
	}
	return nil, lastErr
}

// worthRetrying reports whether another attempt could plausibly succeed.
//
// An upstream 4xx describes the request, not the moment: a revoked token, an invalid
// name or a parent group that does not exist answers the same way three times over. With
// 90 instances at five workers, retrying those turns one configuration mistake into
// minutes of provider load before the phase reports it. Rate limiting and a request
// timeout are the exceptions, and an error carrying no status at all (a dial failure, a
// timeout, a parse error) is retried as before.
func worthRetrying(err error) bool {
	// A refused internal address is refused again on every attempt.
	if errors.Is(err, provider.ErrBlockedAddress) {
		return false
	}
	status, ok := provider.StatusOf(err)
	if !ok {
		return true
	}
	switch status {
	case http.StatusTooManyRequests, http.StatusRequestTimeout:
		return true
	}
	return status < 400 || status >= 500
}

// createOnce gives one provider call a deadline of its own, so a provider that never
// answers costs this instance an attempt instead of the whole run.
func (w *Worker) createOnce(ctx context.Context, prov provider.Provider, input provider.CreateResourceInput) (*provider.Resource, error) {
	attemptCtx, cancel := context.WithTimeout(ctx, attemptTimeout)
	defer cancel()

	resource, err := prov.CreateResource(attemptCtx, input)
	if err != nil && ctx.Err() == nil && attemptCtx.Err() != nil {
		return nil, fmt.Errorf("the provider did not answer within %s", attemptTimeout)
	}
	return resource, err
}

// failClaimed marks every instance this run had claimed as failed, carrying the reason
// so the lecturer sees why, and returns the original error.
func (w *Worker) failClaimed(ctx context.Context, instances []db.ResourceInstance, cause error) error {
	message := cause.Error()
	for _, inst := range instances {
		if err := w.failInstance(ctx, inst.ID, message); err != nil {
			log.WithError(err).WithField("instanceID", inst.ID).
				Error("execution worker: releasing a claimed instance failed")
		}
	}
	return cause
}

// FailStaleClaims marks instances left claimed by a crashed process as failed, so the
// phase can be triggered again and the lecturer can retry them. Only claims older than
// staleClaimAge are touched, which keeps a live run's instances untouched.
func (w *Worker) FailStaleClaims(ctx context.Context) (int64, error) {
	message := staleClaimMessage
	return w.queries.FailStaleInProgressInstances(ctx, db.FailStaleInProgressInstancesParams{
		ErrorMessage:       &message,
		MaxClaimAgeSeconds: staleClaimAge.Seconds(),
	})
}

// StartStaleClaimSweeper sweeps abandoned claims once and then on a ticker until ctx
// is done. A crash can leave a claim behind at any point, and a startup-only sweep
// would have to reach into claims young enough to belong to another replica.
func (w *Worker) StartStaleClaimSweeper(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(staleSweepInterval)
		defer ticker.Stop()
		for {
			if recovered, err := w.FailStaleClaims(ctx); err != nil {
				log.WithError(err).Warn("execution worker: sweeping stale claims failed")
			} else if recovered > 0 {
				log.WithField("instances", recovered).
					Info("execution worker: marked abandoned claims as failed")
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}

// recordLabels stores what the instance is about, so the execution list can name the
// team and the resource even when the run fails before anything exists upstream. A
// display detail must not fail the run, so a write error is only logged.
func (w *Worker) recordLabels(ctx context.Context, id uuid.UUID, targetName, resolvedName string) {
	writeCtx, cancel := statusWriteContext(ctx)
	defer cancel()

	if err := w.queries.UpdateInstanceLabels(writeCtx, db.UpdateInstanceLabelsParams{
		ID:           id,
		TargetName:   targetName,
		ResolvedName: resolvedName,
	}); err != nil {
		log.WithError(err).WithField("instanceID", id).
			Warn("execution worker: recording the instance labels failed")
	}
}

// statusWriteContext detaches a status write from the run's context. The reason a run
// ends is often that very context expiring, and a write on a dead context would leave
// the instance claimed: in_progress answers 409 on every trigger and is out of Retry's
// reach, so the phase would be stuck until the stale-claim sweeper picks it up.
func statusWriteContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), statusWriteTimeout)
}

func (w *Worker) failInstance(ctx context.Context, id uuid.UUID, msg string) error {
	log.WithField("instanceID", id).WithField("reason", msg).Error("execution worker: instance failed")

	writeCtx, cancel := statusWriteContext(ctx)
	defer cancel()

	return w.queries.MarkInstanceFailed(writeCtx, db.MarkInstanceFailedParams{
		ID:           id,
		ErrorMessage: &msg,
	})
}

func (w *Worker) markPartial(ctx context.Context, id uuid.UUID, resource *provider.Resource, message string) error {
	writeCtx, cancel := statusWriteContext(ctx)
	defer cancel()

	return w.queries.MarkInstancePartial(writeCtx, db.MarkInstancePartialParams{
		ID:           id,
		ExternalID:   &resource.ExternalID,
		ExternalUrl:  &resource.ExternalURL,
		ErrorMessage: &message,
	})
}

func (w *Worker) markCreated(ctx context.Context, id uuid.UUID, resource *provider.Resource) error {
	writeCtx, cancel := statusWriteContext(ctx)
	defer cancel()

	return w.queries.MarkInstanceCreated(writeCtx, db.MarkInstanceCreatedParams{
		ID:          id,
		ExternalID:  &resource.ExternalID,
		ExternalUrl: &resource.ExternalURL,
	})
}

// StableKey identifies a (resource config, target) pair independently of any display
// name or name template, so a provider can pair an external object with PROMPT and
// prove ownership before adopting a resource by name.
func StableKey(inst db.ResourceInstance) string {
	target := "unknown"
	switch {
	case inst.TeamID != nil:
		target = inst.TeamID.String()
	case inst.CourseParticipationID != nil:
		target = inst.CourseParticipationID.String()
	}
	return fmt.Sprintf("prompt:%s:%s:%s", inst.CoursePhaseID, inst.ResourceConfigID, target)
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
