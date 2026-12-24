package stack

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const (
	failedAt       = "2026-01-01T00:00:01Z"
	frozenIntent   = "a9a4ebac2d5e5f0d58e3dadfc7bea05ad2c5ccb5361240b467fa2aa85f0de9d3"
	frozenSnapshot = "324978bca38f341caa36944c64edb937c4e2253a1b7dcdec343af480b68eefe9"
)

func technicalFailure() (Object, Object) {
	o := stackObject("n")
	intent := Object{"deleting": false, "generation": int64(2), "inputs": Object{"id": "hidden"}, "namespace": "team", "operation": "apply", "revisionAnnotation": "", "stack": "n", "uid": "id-n"}
	x := Object{"intent": intent, "integration": Object{"authorizationRequired": true, "namespace": "team"}, "resolvedSource": Object{"binding": "hidden-target", "reference": "v1"},
		"intentHash": frozenIntent, "trigger": "GitOps", "retryEligible": true, "phase": "Failed", "result": "Failed", "reason": "ExecutionFailed", "finishedAt": failedAt, "closure": "Confirmed", "sequence": int64(1), "attempt": int64(0), "workflow": "wf", "workflowUID": "wf-uid"}
	o["status"] = Object{"execution": x}
	return o, x
}

func signedScope(t *testing.T) Review {
	t.Helper()
	s := Service{Config: Config{RetryContract: retryClosureContract}}
	o, _ := technicalFailure()
	a, e := s.failedAttempt(o, "wf-uid")
	if e != nil {
		t.Fatal(e)
	}
	return Review{Target: identity(o), Retry: a, Proposal: Proposal{Kind: "retry", Stack: "n", ExecutionUID: "wf-uid"}, Expires: time.Now().Unix() + 90}
}

func TestRetryWireContract(t *testing.T) {
	r := signedScope(t)
	want := Object{"stackRef": Object{"name": "n", "uid": "id-n", "generation": int64(2), "revisionAnnotation": ""},
		"workflow": "wf", "workflowUID": "wf-uid", "sequence": int64(1), "attempt": int64(0), "origin": "GitOps", "intentHash": frozenIntent, "snapshotHash": frozenSnapshot, "runRequestUID": ""}
	if !reflect.DeepEqual(retrySpec(r), want) || r.Retry.requestName() != "retry-wf" || strings.Contains(string(r.Bytes()), "hidden") {
		t.Fatal("wire contract changed")
	}
	o, x := technicalFailure()
	s := Service{Config: Config{RetryContract: retryContract}}
	delete(x, "closure")
	a, e := s.failedAttempt(o, "wf-uid")
	if e != nil || *a != *r.Retry {
		t.Fatal("first development revision", e)
	}
	x["triggerSchedule"] = "nightly"
	if a, e = s.failedAttempt(o, "wf-uid"); e != nil || a.SnapshotHash == frozenSnapshot {
		t.Fatal("schedule outside snapshot")
	}
	for _, pin := range []string{"", "v0.5.0", "main", "unverified"} {
		s.RetryContract = pin
		if s.retrySupported(map[string]string{stacks.Resource: "Served", retries.Resource: "Served"}) {
			t.Fatal("unexpected retry capability", pin)
		}
	}
}

func TestJointRetryClosure(t *testing.T) {
	s := Service{Config: Config{RetryContract: retryJointContract}}
	o, x := technicalFailure()
	if !s.retryPinned() || !s.requiresClosure() {
		t.Fatal("joint pin must require evidence of closure")
	}
	if _, err := s.failedAttempt(o, "wf-uid"); err != nil {
		t.Fatal(err)
	}
	for _, state := range []string{"", "Active", "Unknown", "NotStarted"} {
		x["closure"] = state
		if _, err := s.failedAttempt(o, "wf-uid"); err == nil {
			t.Fatal("unsafe retry", state)
		}
		if s.retryTerminal(Request{Observed: true, Finished: failedAt, Phase: "Succeeded", Closure: state}) {
			t.Fatal("unsafe terminal observation", state)
		}
	}
}

func TestRetryFailClosed(t *testing.T) {
	s := Service{Config: Config{RetryContract: retryClosureContract}}
	for k, v := range (Object{"retryEligible": nil, "retryBlockedReason": "EvidenceUnavailable", "claim": Object{"pending": true}, "closure": nil, "observationEndedAt": failedAt,
		"workflowUID": "new", "intentHash": strings.Repeat("b", 64), "attempt": nil, "sequence": int64(0), "phase": "Running", "finishedAt": nil,
		"reason": "OutcomeUncertain", "integration": Object{"authorizationRequired": false}, "resolvedSource": nil, "acceptedApproval": Object{"decision": "Reject"},
		"approvalState": "Expired", "invalidContract": true, "cancelling": true, "runRequest": Object{"uid": "fake"}}) {
		t.Run(k, func(t *testing.T) {
			o, x := technicalFailure()
			if k == "claim" {
				obj(o, "status")[k] = v
			} else if v == nil {
				delete(x, k)
			} else {
				x[k] = v
			}
			if _, e := s.failedAttempt(o, "wf-uid"); e == nil {
				t.Fatal("unsafe retry")
			}
		})
	}
}

func TestRetryObservation(t *testing.T) {
	s := Service{Config: Config{RetryContract: retryClosureContract}}
	spec := retrySpec(signedScope(t))
	o := Object{"spec": spec, "metadata": Object{"name": "retry-wf", "uid": "request", "generation": int64(1)}}
	check := func(phase string, terminal bool) {
		t.Helper()
		q, e := projectRetry(o)
		if e != nil || q.Phase != phase || s.retryTerminal(q) != terminal {
			t.Fatalf("phase %s closure %s, terminal %t, error %v", q.Phase, q.Closure, s.retryTerminal(q), e)
		}
	}
	check("Submitted", false)
	st := Object{"phase": "Accepted", "attempt": int64(1), "sequence": int64(2), "workflow": "wf-next", "closure": "Active"}
	o["status"] = st
	check("Unknown", false)
	st["observedGeneration"] = int64(1)
	check("Accepted", false)
	st["phase"], st["workflowUID"] = "Running", "new"
	check("Running", false)
	st["phase"], st["finishedAt"] = "Succeeded", failedAt
	check("Succeeded", false)
	delete(st, "closure")
	check("Succeeded", false)
	s.RetryContract = retryContract
	check("Succeeded", true)
	s.RetryContract = retryClosureContract
	for _, state := range []string{"Unknown", "Other", "NotStarted"} {
		st["closure"] = state
		check("Succeeded", false)
	}
	st["closure"] = "Confirmed"
	for _, phase := range []string{"Succeeded", "Failed", "Blocked"} {
		st["phase"] = phase
		check(phase, true)
	}
	st["reason"] = "ExecutionMissing"
	check("Blocked", false)
	delete(st, "reason")
	st["workflowUID"] = "wf-uid"
	check("Unknown", false)
	st["workflowUID"], st["attempt"] = "new", int64(2)
	check("Unknown", false)
	st["attempt"], st["sequence"] = int64(1), int64(3)
	check("Unknown", false)
	o["status"] = Object{"observedGeneration": int64(1), "phase": "Rejected", "reason": "RequestExpired", "stackRef": spec["stackRef"], "closure": "NotStarted", "finishedAt": failedAt}
	check("Rejected", true)
	obj(o, "status")["stackRef"] = Object{"uid": "replaced"}
	check("Unknown", false)
	delete(spec, "runRequestUID")
	if _, e := projectRetry(o); e != Conflict {
		t.Fatal("incomplete spec accepted")
	}
}

func TestRetryAmbiguousDelivery(t *testing.T) {
	r := signedScope(t)
	var writes atomic.Int32
	var conflict, missing atomic.Bool
	s, _ := fixture(t, func(w http.ResponseWriter, q *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch filepath.Base(q.URL.Path) {
		case retries.Resource:
			writes.Add(1)
			var body Object
			if q.Method != "POST" || q.URL.Query().Get("fieldValidation") != "Strict" || json.NewDecoder(q.Body).Decode(&body) != nil || len(body) != 4 || body["kind"] != kinds[retries] || name(body) != "retry-wf" || len(meta(body)) != 2 || obj(body, "spec")["snapshotHash"] != frozenSnapshot {
				t.Error("unexpected retry write")
			}
			http.Error(w, "private failure", 500)
		case "retry-wf":
			if q.Method != "GET" {
				t.Error("unexpected mutation")
			}
			if writes.Load() == 0 || missing.Load() {
				http.NotFound(w, q)
				return
			}
			spec := retrySpec(r)
			if conflict.Load() {
				spec["snapshotHash"] = strings.Repeat("a", 64)
			}
			json.NewEncoder(w).Encode(Object{"kind": kinds[retries], "apiVersion": contract, "metadata": Object{"name": "retry-wf", "namespace": "team", "uid": "receipt"}, "spec": spec})
		default:
			t.Error("unexpected API path")
			http.NotFound(w, q)
		}
	})
	s.Operations = &Operations{Ledger: t.TempDir()}
	if d, e := s.createImmutable(t.Context(), r); e != nil || d.State != "ObservedAfterError" || d.Ref.UID != "receipt" || d.Ref.Kind != "retry" {
		t.Fatal(d, e)
	}
	conflict.Store(true)
	if _, e := s.createImmutable(t.Context(), r); e != Conflict {
		t.Fatal("different snapshot")
	}
	missing.Store(true)
	if _, e := s.createImmutable(t.Context(), r); e != UnknownDelivery || writes.Load() != 1 {
		t.Fatal("duplicate retry")
	}
}
