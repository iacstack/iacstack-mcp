package stack

import (
	"regexp"
	"slices"
	"time"
)

var identifier = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)
var reasonPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]{0,63}$`)
var hash = regexp.MustCompile(`^[0-9a-f]{64}$`)

func opaque(v string) bool { return identifier.MatchString(v) }
func clean(v string) string {
	if opaque(v) {
		return v
	}
	return ""
}
func code(v string) string {
	if reasonPattern.MatchString(v) {
		return v
	}
	return ""
}
func obj(o Object, k string) Object { v, _ := o[k].(Object); return v }
func str(o Object, k string) string { v, _ := o[k].(string); return v }
func num(o Object, k string) int64  { v, _ := o[k].(int64); return v }
func arr(o Object, k string) []any  { v, _ := o[k].([]any); return v }
func meta(o Object) Object          { return obj(o, "metadata") }
func uid(o Object) string           { return str(meta(o), "uid") }
func name(o Object) string          { return str(meta(o), "name") }
func timestamp(o Object, k string) string {
	t, e := time.Parse(time.RFC3339, str(o, k))
	if e != nil || t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}
func duration(start, end string) *int64 {
	a, e := time.Parse(time.RFC3339, start)
	b, f := time.Parse(time.RFC3339, end)
	if e != nil || f != nil || b.Before(a) {
		return nil
	}
	d := int64(b.Sub(a) / time.Second)
	return &d
}

type Identity struct {
	Name       string `json:"name"`
	UID        string `json:"uid"`
	Generation int64  `json:"generation"`
	Revision   string `json:"revision,omitempty"`
}

func identity(o Object) Identity {
	return Identity{name(o), uid(o), num(meta(o), "generation"), clean(str(obj(meta(o), "annotations"), "iacstack.io/revision"))}
}

type Condition struct {
	Type    string `json:"condition,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Current *bool  `json:"conditionCurrent,omitempty"`
	Since   string `json:"conditionSince,omitempty"`
	Age     *int64 `json:"conditionAgeSeconds,omitempty"`
}
type Workflow struct {
	Namespace string `json:"namespace,omitempty"`
	Name      string `json:"name"`
	UID       string `json:"uid,omitempty"`
}
type Row struct {
	RemediationBlocker string       `json:"remediationBlocker,omitempty"`
	Observation        *Observation `json:"driftObservation,omitempty"`
	Review             string       `json:"reviewBinding,omitempty"`
	Identity
	Condition
	State    string    `json:"state"`
	Drift    *bool     `json:"driftPending,omitempty"`
	Workflow *Workflow `json:"workflow,omitempty"`
}

var states = map[string]string{"Ready": "ready", "Reconciling": "running", "ExecutionWaiting": "waiting", "ReconcilePending": "pending", "Idle": "idle", "DriftDetected": "drift", "Failed": "failed", "ReconcileBlocked": "blocked", "Destroyed": "destroyed"}

func workflow(ns, n, id string) *Workflow {
	if !nsValid(ns) || !valid(n) {
		return nil
	}
	return &Workflow{ns, n, clean(id)}
}
func row(o Object) Row {
	return rowAt(o, time.Now())
}
func rowAt(o Object, now time.Time) Row {
	r := Row{Identity: identity(o), State: "unknown"}
	if obj(o, "status")["driftObservation"] != nil {
		v := driftEvidence(o, now)
		r.Observation = &v
	}
	if obj(obj(o, "status"), "execution")["reviewBinding"] != nil {
		r.Review = reviewState(o, now)
	}
	st := obj(o, "status")
	x := obj(st, "execution")
	if d, ok := st["driftPending"].(bool); ok {
		r.Drift = &d
	}
	for _, raw := range arr(st, "conditions") {
		c, _ := raw.(Object)
		if str(c, "status") != "True" {
			continue
		}
		g := num(c, "observedGeneration")
		current := g == r.Generation && g > 0
		if r.Type != "" && !current {
			continue
		}
		r.Condition = Condition{Type: code(str(c, "type")), Reason: code(str(c, "reason")), Since: timestamp(c, "lastTransitionTime")}
		if g > 0 && r.Generation > 0 {
			r.Current = &current
		}
		if current {
			break
		}
	}
	if r.Since != "" {
		t, _ := time.Parse(time.RFC3339, r.Since)
		age := max(int64(0), int64(now.Sub(t).Seconds()))
		r.Age = &age
	}
	if state, ok := states[r.Type]; ok {
		r.State = state
	}
	if r.State == "pending" && r.Reason == "Suspended" {
		r.State = "suspended"
	}
	if (r.Review == "" || r.Review == "Current") && r.State == "waiting" && x["finishedAt"] == nil && obj(x, "approval")["pending"] == true && str(x, "approvalState") == "Pending" {
		r.State = "approval"
	}
	if r.Observation != nil && r.Observation.State == "Detected" {
		r.RemediationBlocker = "Unknown"
		if r.Current != nil && *r.Current {
			switch {
			case r.State == "approval" && r.Review == "Current":
				r.RemediationBlocker = "Approval"
			case r.Type == "ExecutionWaiting" && r.Reason == "WaitingForDriftRemediationWindow":
				r.RemediationBlocker = "Window"
			case r.Type == "ReconcilePending" && r.Reason == "DependencyBlocked":
				r.RemediationBlocker = "Dependency"
			case r.Type == "Failed":
				r.RemediationBlocker = "Failure"
			}
		}
	}
	wfUID := ""
	if r.Reason != "ExecutionMissing" && r.Reason != "InvalidExecution" && num(x, "sequence") > 0 && str(obj(x, "intent"), "uid") == r.UID {
		wfUID = str(x, "workflowUID")
	}
	r.Workflow = workflow(str(obj(x, "integration"), "namespace"), str(x, "workflow"), wfUID)
	return r
}

type Policy struct {
	Decision  string `json:"decision"`
	Reason    string `json:"reason,omitempty"`
	ReportRef string `json:"reportRef,omitempty"`
}
type Attempt struct {
	Engine             string `json:"engine,omitempty"`
	engine             string
	Controls           *Controls `json:"controls,omitempty"`
	NextWindow         string    `json:"nextAllowedWindow,omitempty"`
	Closure            string    `json:"closure,omitempty"`
	RetryEligible      *bool     `json:"retryEligible,omitempty"`
	RetryBlockedReason string    `json:"retryBlockedReason,omitempty"`
	Origin             string    `json:"origin,omitempty"`
	Sequence           int64     `json:"sequence"`
	Attempt            *int64    `json:"attempt,omitempty"`
	Phase              string    `json:"phase"`
	Trigger            string    `json:"trigger,omitempty"`
	Result             string    `json:"result,omitempty"`
	Approval           string    `json:"approvalState,omitempty"`
	Workflow           *Workflow `json:"workflow,omitempty"`
	Scheduled          string    `json:"scheduledAt,omitempty"`
	ScheduledFor       string    `json:"scheduledFor,omitempty"`
	Schedule           string    `json:"triggerSchedule,omitempty"`
	NextRetry          string    `json:"nextRetryAt,omitempty"`
	Finished           string    `json:"finishedAt,omitempty"`
	Duration           *int64    `json:"durationSeconds,omitempty"`
	Revision           string    `json:"revision,omitempty"`
	Generation         int64     `json:"generation,omitempty"`
	RunName            string    `json:"runName,omitempty"`
	RunUID             string    `json:"runUID,omitempty"`
	Policy             *Policy   `json:"policy,omitempty"`
}

func (s *Service) attempt(o Object, r Row) *Attempt {
	st := obj(o, "status")
	x := obj(st, "execution")
	in := obj(x, "intent")
	if num(x, "sequence") < 1 || str(in, "uid") != r.UID || r.UID == "" {
		return nil
	}
	a := &Attempt{Sequence: num(x, "sequence"), Phase: code(str(x, "phase")), Trigger: code(str(x, "trigger")), Result: code(str(x, "result")), Approval: code(str(x, "approvalState")), Workflow: r.Workflow, Scheduled: timestamp(x, "scheduledAt"), Finished: timestamp(x, "finishedAt"), Revision: clean(str(in, "revisionAnnotation")), Generation: num(in, "generation")}
	a.engine = str(obj(x, "integration"), "engine")
	// v0.8.5 omits the default engine in Argo snapshots. Only project
	// the default from an actual integration, never from a missing snapshot.
	if s.ControllerVersion == release085 && a.engine == "" && obj(x, "integration")["engine"] == nil && valid(str(obj(x, "integration"), "templateRef")) {
		a.engine = "argo"
	}
	if a.engine == "argo" || a.engine == "tekton" {
		a.Engine = a.engine
	}
	a.Duration = duration(a.Scheduled, a.Finished)
	a.Closure = closure(x)
	a.Controls = controls(o, r)
	a.NextWindow = timestamp(x, "nextAllowedWindow")
	if eligible, ok := x["retryEligible"].(bool); ok {
		a.RetryEligible = &eligible
	}
	a.RetryBlockedReason = code(str(x, "retryBlockedReason"))
	a.Origin = code(str(x, "origin"))
	a.ScheduledFor = timestamp(x, "scheduledFor")
	a.NextRetry = timestamp(x, "nextRetryAt")
	a.Schedule = code(str(x, "triggerSchedule"))
	if n, ok := x["attempt"].(int64); ok && n >= 0 {
		a.Attempt = &n
	}
	req, snapshot := obj(x, "runRequest"), obj(in, "runRequest")
	if valid(str(req, "name")) && opaque(str(req, "uid")) && hash.MatchString(str(req, "baseIntentHash")) && hash.MatchString(str(req, "overridesHash")) && sameRef(req, snapshot, "name", "uid", "baseIntentHash", "overridesHash") {
		a.RunName, a.RunUID = str(req, "name"), str(req, "uid")
	}
	result := obj(st, "result")
	d := obj(result, "details")
	decision := str(d, "policyDecision")
	if a.Workflow != nil && a.Workflow.UID != "" && str(d, "policyWorkflowUID") == a.Workflow.UID && slices.Contains([]string{"AutoApply", "RequireApproval", "Deny"}, decision) {
		a.Policy = &Policy{Decision: decision, Reason: code(str(result, "reason"))}
		if ref := str(d, "policyReportRef"); valid(ref) && slices.Contains(s.Artifacts, ref) {
			a.Policy.ReportRef = ref
		}
	}
	return a
}
func sameRef(a, b Object, keys ...string) bool {
	for _, k := range keys {
		if str(a, k) != str(b, k) {
			return false
		}
	}
	return true
}

type Receipt struct {
	UID      string `json:"uid"`
	Sequence int64  `json:"sequence"`
	Workflow string `json:"workflow,omitempty"`
	Accepted string `json:"acceptedAt,omitempty"`
}

func receipt(o Object) *Receipt {
	l := obj(obj(o, "status"), "lastReconcileRequest")
	if !opaque(str(l, "uid")) || num(l, "sequence") <= 0 {
		return nil
	}
	return &Receipt{str(l, "uid"), num(l, "sequence"), clean(str(l, "workflow")), timestamp(l, "acceptedAt")}
}

type Slot struct {
	State      string    `json:"state"`
	UID        string    `json:"uid,omitempty"`
	Sequence   *int64    `json:"sequence,omitempty"`
	WaitingFor *Workflow `json:"waitingFor,omitempty"`
}

func derive(o, q Object, r Row) Slot {
	unknown := Slot{State: "Indeterminate"}
	spec := obj(q, "spec")
	seq, ok := spec["sequence"].(int64)
	if !ok || seq < 0 || str(spec, "stackUID") != r.UID || !opaque(uid(q)) {
		return unknown
	}
	v := Slot{State: "Pending", UID: uid(q), Sequence: &seq}
	if seq == 0 {
		v.State = "NotRequested"
		return v
	}
	last := receipt(o)
	if last == nil && obj(o, "status")["lastReconcileRequest"] != nil {
		return unknown
	}
	if last != nil && last.UID == v.UID {
		if last.Sequence > seq {
			return unknown
		}
		if last.Sequence == seq {
			v.State = "Accepted"
			return v
		}
	}
	x := obj(obj(o, "status"), "execution")
	if len(x) > 0 && x["finishedAt"] == nil {
		if r.Workflow == nil || r.Workflow.UID == "" || str(x, "trigger") == "OnDemand" && (last == nil || last.Workflow != r.Workflow.Name) {
			return unknown
		}
		switch str(x, "phase") {
		case "Pending", "Running", "Waiting", "AuthorizationRequested", "Applying":
			v.State = "WaitingForExecution"
			v.WaitingFor = r.Workflow
		default:
			return unknown
		}
	} else if r.Current != nil && *r.Current && r.Type == "ReconcilePending" {
		switch r.Reason {
		case "DependencyBlocked", "DependencyCycle":
			v.State = "WaitingForDependencies"
		case "Suspended":
			v.State = "Suspended"
		}
	}
	return v
}

type Request struct {
	Closure  string        `json:"closure,omitempty"`
	Previous *RetryAttempt `json:"previousExecution,omitempty"`
	Name     string        `json:"name"`
	UID      string        `json:"uid"`
	Stack    Identity      `json:"stack"`
	Phase    string        `json:"phase"`
	Observed bool          `json:"controllerObserved"`
	Reason   string        `json:"reason,omitempty"`
	Workflow *Workflow     `json:"workflow,omitempty"`
	Sequence int64         `json:"sequence,omitempty"`
	Attempt  *int64        `json:"attempt,omitempty"`
	Created  string        `json:"createdAt,omitempty"`
	Accepted string        `json:"acceptedAt,omitempty"`
	Started  string        `json:"startedAt,omitempty"`
	Finished string        `json:"finishedAt,omitempty"`
	Duration *int64        `json:"durationSeconds,omitempty"`
}

func request(o Object) Request {
	ref := obj(obj(o, "spec"), "stackRef")
	st := obj(o, "status")
	v := Request{Name: name(o), UID: uid(o), Stack: Identity{clean(str(ref, "name")), clean(str(ref, "uid")), num(ref, "generation"), clean(str(ref, "revisionAnnotation"))}, Created: timestamp(meta(o), "creationTimestamp"), Phase: "Unknown"}
	if num(meta(o), "generation") <= 0 || num(st, "observedGeneration") != num(meta(o), "generation") {
		if str(st, "phase") == "" {
			v.Phase = "Pending"
		}
		return v
	}
	if sr := obj(st, "stackRef"); sr != nil && (!sameRef(sr, ref, "name", "uid", "revisionAnnotation") || num(sr, "generation") != v.Stack.Generation) {
		return v
	}
	v.Observed = true
	v.Closure = closure(st)
	switch p := str(st, "phase"); p {
	case "Pending", "WaitingForDependencies", "WaitingForExecution", "Accepted", "Running", "Succeeded", "Failed", "Blocked", "Cancelled", "Rejected", "Expired":
		v.Phase = p
	default:
		return v
	}
	v.Reason = code(str(st, "reason"))
	wf := obj(st, "workflow")
	v.Workflow = workflow(str(wf, "namespace"), str(wf, "name"), str(wf, "uid"))
	v.Sequence = num(st, "sequence")
	if n, ok := st["attempt"].(int64); ok && v.Sequence > 0 && n >= 0 {
		v.Attempt = &n
	}
	v.Accepted, v.Started, v.Finished = timestamp(st, "acceptedAt"), timestamp(st, "startedAt"), timestamp(st, "finishedAt")
	v.Duration = duration(v.Started, v.Finished)
	return v
}
