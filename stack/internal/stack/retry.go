package stack

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"strings"
)

// A cluster serving v1alpha1 is not proof
// of the installed controller revision. The operator pins the tested source.
const retryContract = "39539fc45fab413bbf6b64b2ef5909c80e5d18f1"

const retryClosureContract = "e03f491759348a8197b8ed1e5402ab857369ef55"
const retryJointContract = "af0d649836f501a9d2e931a20eec309da84dc689"

func (s *Service) requiresClosure() bool {
	return s.RetryContract == retryClosureContract || s.RetryContract == retryJointContract || s.ControllerVersion == release085 && s.RetryContract == revision085
}

func (s *Service) retryPinned() bool {
	return s.RetryContract == retryContract || s.requiresClosure()
}

// Explicit uncertainty overrides timestamps. Absence is distinct from Unknown.
func closure(o Object) string {
	if o["observationEndedAt"] != nil || o["reason"] == "OutcomeUncertain" || o["reason"] == "ExecutionMissing" {
		return "Unknown"
	}
	v, ok := o["closure"]
	if !ok {
		return ""
	}
	switch v {
	case "Active", "Confirmed", "NotStarted":
		return str(o, "closure")
	}
	return "Unknown"
}
func permitsFinish(state string) bool { return state == "" || state == "Confirmed" }

func (s *Service) retrySupported(resources map[string]string) bool {
	return s.retryPinned() && resources[stacks.Resource] == "Served" && resources[retries.Resource] == "Served"
}

// RetryAttempt contains only the immutable, public identity of the failure.
// Inputs, source resolution, integration details and claim never leave memory.
type RetryAttempt struct {
	Workflow      string `json:"workflow"`
	WorkflowUID   string `json:"workflowUID"`
	Sequence      int64  `json:"sequence"`
	Attempt       int64  `json:"attempt"`
	Origin        string `json:"origin"`
	IntentHash    string `json:"intentHash"`
	SnapshotHash  string `json:"snapshotHash"`
	RunRequestUID string `json:"runRequestUID"`
}

func (a RetryAttempt) requestName() string { return "retry-" + a.Workflow }
func (a RetryAttempt) valid() bool {
	return nsValid(a.Workflow) && opaque(a.WorkflowUID) && a.Sequence > 0 && a.Attempt >= 0 && code(a.Origin) != "" &&
		hash.MatchString(a.IntentHash) && hash.MatchString(a.SnapshotHash) && (a.RunRequestUID == "" || opaque(a.RunRequestUID))
}
func digest(v Object) string {
	raw, e := json.Marshal(v)
	if e != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// Match the pinned CLI wire format. Absent snapshot keys participate as JSON
// null. The controller rechecks native evidence and owns the reservation.
func (s *Service) failedAttempt(o Object, expected string) (*RetryAttempt, error) {
	st := obj(o, "status")
	x := obj(st, "execution")
	intent := obj(x, "intent")
	if str(x, "workflowUID") != expected {
		return nil, Conflict
	}
	if x["retryEligible"] != true || x["retryBlockedReason"] != nil {
		return nil, Unsupported
	}
	if s.requiresClosure() && closure(x) != "Confirmed" {
		return nil, Conflict
	}
	if !permitsFinish(closure(x)) || x["phase"] != "Failed" || x["result"] != "Failed" || x["reason"] != "ExecutionFailed" || timestamp(x, "finishedAt") == "" ||
		len(obj(st, "claim")) != 0 || x["invalidExecution"] == true || x["invalidContract"] == true || x["cancelling"] == true ||
		x["approvalState"] == "Expired" || obj(x, "acceptedApproval")["decision"] == "Reject" || obj(x, "integration")["authorizationRequired"] == false {
		return nil, Conflict
	}
	t := identity(o)
	if intent["stack"] != t.Name || intent["namespace"] != str(meta(o), "namespace") || intent["uid"] != t.UID ||
		num(intent, "generation") != t.Generation || intent["revisionAnnotation"] != t.Revision || intent["operation"] != "apply" || intent["deleting"] == true || digest(intent) != str(x, "intentHash") {
		return nil, Conflict
	}
	resolved := obj(x, "resolvedSource")
	if len(obj(x, "integration")) == 0 || str(resolved, "reference") == "" && str(x, "pinnedReference") == "" || str(resolved, "binding") == "" && str(x, "binding") == "" {
		return nil, Conflict
	}
	origin := str(x, "origin")
	if x["origin"] == nil {
		origin = str(x, "trigger")
	}
	rr := obj(x, "runRequest")
	if x["runRequest"] != nil || intent["runRequest"] != nil || origin == "RunRequest" {
		if !opaque(str(rr, "uid")) || !reflect.DeepEqual(rr, obj(intent, "runRequest")) {
			return nil, Conflict
		}
	}
	snapshot := Object{}
	for _, k := range []string{"intent", "baseIntent", "runRequest", "workflowRef", "integration", "resolvedSource", "binding", "pinnedReference", "triggerSchedule", "scheduledFor"} {
		snapshot[k] = x[k]
	}
	attempt, ok := x["attempt"].(int64)
	a := RetryAttempt{Workflow: str(x, "workflow"), WorkflowUID: expected, Sequence: num(x, "sequence"), Attempt: attempt, Origin: origin, IntentHash: str(x, "intentHash"), SnapshotHash: digest(snapshot), RunRequestUID: str(rr, "uid")}
	if !ok || !a.valid() {
		return nil, Conflict
	}
	return &a, nil
}

func retrySpec(r Review) Object {
	t, a := r.Target, r.Retry
	return Object{"stackRef": Object{"name": t.Name, "uid": t.UID, "generation": t.Generation, "revisionAnnotation": t.Revision},
		"workflow": a.Workflow, "workflowUID": a.WorkflowUID, "intentHash": a.IntentHash, "sequence": a.Sequence, "attempt": a.Attempt, "origin": a.Origin, "snapshotHash": a.SnapshotHash, "runRequestUID": a.RunRequestUID}
}
func retryMatches(o Object, r Review) bool {
	return meta(o)["deletionTimestamp"] == nil && reflect.DeepEqual(obj(o, "spec"), retrySpec(r))
}

func (s *Service) readRetry(ctx context.Context, n string) (Request, error) {
	if !s.retryPinned() {
		return Request{}, Unsupported
	}
	if !strings.HasPrefix(n, "retry-") || !nsValid(strings.TrimPrefix(n, "retry-")) {
		return Request{}, Invalid
	}
	resources, e := s.discovery(ctx)
	if e != nil {
		return Request{}, e
	}
	if !s.retrySupported(resources) {
		return Request{}, Unsupported
	}
	o, e := s.get(ctx, retries, n)
	if e != nil {
		return Request{}, e
	}
	return projectRetry(o)
}
func projectRetry(o Object) (Request, error) {
	spec := obj(o, "spec")
	ref := obj(spec, "stackRef")
	t := Identity{Name: str(ref, "name"), UID: str(ref, "uid"), Generation: num(ref, "generation"), Revision: clean(str(ref, "revisionAnnotation"))}
	a := RetryAttempt{Workflow: str(spec, "workflow"), WorkflowUID: str(spec, "workflowUID"), Sequence: num(spec, "sequence"), Attempt: num(spec, "attempt"), Origin: str(spec, "origin"), IntentHash: str(spec, "intentHash"), SnapshotHash: str(spec, "snapshotHash"), RunRequestUID: str(spec, "runRequestUID")}
	if !valid(t.Name) || !opaque(t.UID) || t.Generation < 1 || !a.valid() || a.requestName() != name(o) || !retryMatches(o, Review{Target: t, Retry: &a}) {
		return Request{}, Conflict
	}
	v := Request{Name: name(o), UID: uid(o), Stack: t, Created: timestamp(meta(o), "creationTimestamp"), Previous: &a, Phase: "Unknown"}
	st := obj(o, "status")
	if len(st) == 0 {
		v.Phase = "Submitted"
		return v, nil
	}
	if num(meta(o), "generation") <= 0 || num(st, "observedGeneration") != num(meta(o), "generation") {
		return v, nil
	}
	v.Observed = true
	v.Closure = closure(st)
	switch str(st, "phase") {
	case "Rejected":
		if !reflect.DeepEqual(st["stackRef"], ref) || st["sequence"] != nil || st["workflow"] != nil {
			return v, nil
		}
	case "Accepted", "Running", "Succeeded", "Failed", "Blocked":
		next, ok := st["attempt"].(int64)
		n, id := str(st, "workflow"), str(st, "workflowUID")
		if !ok || next != a.Attempt+1 || num(st, "sequence") != a.Sequence+1 || !nsValid(n) || n == a.Workflow || id == a.WorkflowUID || id != "" && !opaque(id) {
			return v, nil
		}
		// This controller projection has no executor namespace. Do not infer one.
		v.Workflow = &Workflow{Name: n, UID: id}
		v.Sequence = num(st, "sequence")
		v.Attempt = &next
		v.Accepted = timestamp(st, "acceptedAt")
	default:
		return v, nil
	}
	v.Phase = str(st, "phase")
	v.Reason = code(str(st, "reason"))
	v.Finished = timestamp(st, "finishedAt")
	return v, nil
}
func (s *Service) retryTerminal(r Request) bool {
	if !r.Observed || r.Finished == "" || s.requiresClosure() && r.Closure == "" {
		return false
	}
	if r.Phase == "Rejected" {
		return r.Closure == "" || r.Closure == "NotStarted"
	}
	if !permitsFinish(r.Closure) || r.Workflow == nil || r.Workflow.UID == "" || r.Reason == "OutcomeUncertain" || r.Reason == "ExecutionMissing" {
		return false
	}
	return r.Phase == "Succeeded" || r.Phase == "Failed" || r.Phase == "Blocked"
}
