package stack

import (
	"context"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"time"
)

type Observation struct {
	State      string `json:"state"`
	Source     string `json:"source,omitempty"`
	First      string `json:"firstDetectedAt,omitempty"`
	Last       string `json:"lastObservedAt,omitempty"`
	Continuous bool   `json:"continuity"`
}

func driftEvidence(o Object, now time.Time) Observation {
	st := obj(o, "status")
	d := obj(st, "driftObservation")
	x := obj(st, "execution")
	intent := obj(x, "intent")
	unknown := Observation{State: "Unknown"}
	if d["version"] != "v1" || d["stackUID"] != uid(o) || uid(o) == "" || num(d, "observedGeneration") != num(meta(o), "generation") || num(meta(o), "generation") < 1 || num(st, "observedGeneration") != num(meta(o), "generation") || d["reason"] != "Confirmed" || !opaque(str(d, "evidenceUID")) || meta(o)["deletionTimestamp"] != nil || str(intent, "revisionAnnotation") != str(obj(meta(o), "annotations"), "iacstack.io/revision") || intent["uid"] != uid(o) || obj(st, "check")["phase"] == "Reserved" {
		return unknown
	}
	switch d["source"] {
	case "Check":
		q := obj(st, "check")
		if q["uid"] != d["evidenceUID"] || q["closure"] != "Confirmed" || q["phase"] != "Succeeded" || q["baseWorkflowUID"] != x["workflowUID"] || !opaque(str(x, "workflowUID")) || q["finishedAt"] != d["lastObservedAt"] || q["resolutionHash"] != obj(st, "capabilities")["resolutionHash"] || !pinPattern.MatchString(str(q, "resolutionHash")) || q["reason"] != map[string]string{"Detected": "ChangesDetected", "InSync": "NoChanges"}[str(d, "state")] {
			return unknown
		}
	case "Reconcile":
		if x["workflowUID"] != d["evidenceUID"] || x["runRequest"] != nil {
			return unknown
		}
	default:
		return unknown
	}
	last, e := time.Parse(time.RFC3339Nano, str(d, "lastObservedAt"))
	if e != nil || last.After(now) {
		return unknown
	}
	v := Observation{State: str(d, "state"), Source: str(d, "source"), Last: str(d, "lastObservedAt")}
	if v.State == "InSync" {
		return v
	}
	first, e := time.Parse(time.RFC3339Nano, str(d, "firstDetectedAt"))
	if v.State != "Detected" || e != nil || first.After(last) {
		return unknown
	}
	v.First = str(d, "firstDetectedAt")
	rec := obj(obj(o, "spec"), "reconciliation")
	interval, e := time.ParseDuration(str(rec, "driftCheckInterval"))
	v.Continuous = d["continuity"] == true && e == nil && interval > 0 && rec["driftCheckSchedule"] == nil && now.Before(last.Add(interval))
	return v
}
func (v Observation) overDay() bool {
	a, ea := time.Parse(time.RFC3339Nano, v.First)
	b, eb := time.Parse(time.RFC3339Nano, v.Last)
	return v.State == "Detected" && v.Continuous && ea == nil && eb == nil && b.Sub(a) > 24*time.Hour
}

func reviewState(o Object, now time.Time) string {
	st := obj(o, "status")
	x := obj(st, "execution")
	b := obj(x, "reviewBinding")
	g := obj(x, "approval")
	i := obj(x, "intent")
	if b["version"] != "v1" || b["stackUID"] != uid(o) || num(b, "observedGeneration") != num(meta(o), "generation") || num(st, "observedGeneration") != num(meta(o), "generation") || num(meta(o), "generation") < 1 || meta(o)["deletionTimestamp"] != nil {
		return "Unknown"
	}
	if b["state"] == "Invalid" {
		return "Invalid"
	}
	if b["state"] == "Absent" && len(g) == 0 {
		return "Absent"
	}
	if b["state"] != "Current" || b["reason"] != "Bound" || x["approvalState"] != "Pending" || g["pending"] != true || x["phase"] != "Waiting" || x["finishedAt"] != nil || x["observationEndedAt"] != nil || x["acceptedApproval"] != nil || num(b, "sequence") < 1 || b["sequence"] != x["sequence"] || x["workflowUID"] != b["workflowUID"] || i["uid"] != uid(o) || str(i, "revisionAnnotation") != str(obj(meta(o), "annotations"), "iacstack.io/revision") || g["intentHash"] != x["intentHash"] || !pinPattern.MatchString(str(x, "intentHash")) || g["workflow"] != x["workflow"] || !valid(str(x, "workflow")) {
		return "Unknown"
	}
	for _, k := range []string{"nodeID", "planID", "workflowUID", "expiresAt"} {
		if str(b, k) == "" || b[k] != g[k] {
			return "Unknown"
		}
	}
	end, e := time.Parse(time.RFC3339Nano, str(b, "expiresAt"))
	if e != nil {
		return "Unknown"
	}
	if !now.Before(end) {
		return "Invalid"
	}
	for _, v := range arr(st, "conditions") {
		c, _ := v.(Object)
		if c["type"] == "ExecutionWaiting" && c["status"] == "True" && c["reason"] == "Waiting" && c["observedGeneration"] == b["observedGeneration"] {
			return "Current"
		}
	}
	return "Unknown"
}

// Use the namespace API as the visibility boundary. Recheck GET and UID for
// each reachable child before returning a name or exposing an edge.
func (s *Service) reverseIndex(ctx context.Context) (map[string][]Object, bool) {
	out := map[string][]Object{}
	opts := metav1.ListOptions{Limit: 100}
	for page := 0; page < 10; page++ {
		rows, next, e := s.page(ctx, stacks, opts)
		if e != nil {
			return out, false
		}
		for _, o := range rows {
			for _, v := range arr(obj(o, "spec"), "dependsOn") {
				dep, _ := v.(Object)
				n := str(dep, "name")
				if valid(n) {
					out[n] = append(out[n], Object{"name": name(o), "uid": uid(o), "version": str(meta(o), "resourceVersion")})
				}
			}
		}
		if next == "" {
			return out, true
		}
		opts.Continue = next
	}
	return out, false
}

type Controls struct {
	Protocol     string `json:"protocol"`
	Claim        string `json:"claim"`
	Review       string `json:"review"`
	Integrity    string `json:"integrity"`
	Engine       string `json:"engine"`
	Executor     string `json:"executor"`
	Cadence      string `json:"cadence"`
	Remediation  string `json:"remediation"`
	Verification string `json:"verification"`
}

func controls(o Object, r Row) *Controls {
	st := obj(o, "status")
	x := obj(st, "execution")
	b := obj(x, "integration")
	i := obj(x, "intent")
	c := obj(st, "claim")
	if num(st, "observedGeneration") != r.Generation || r.Generation < 1 || r.Workflow == nil || r.Workflow.UID == "" || i["uid"] != r.UID || i["stack"] != r.Name || i["namespace"] != meta(o)["namespace"] || str(i, "revisionAnnotation") != str(obj(meta(o), "annotations"), "iacstack.io/revision") {
		return nil
	}
	v := &Controls{Protocol: "Unknown", Claim: "Unknown", Review: "Unknown", Integrity: "Unknown", Engine: "Unknown", Cadence: "NotConfigured", Executor: "Unknown", Remediation: "Unknown", Verification: "Unknown"}
	if b["engine"] == "tekton" && b["kind"] == "PipelineRun" && b["apiVersion"] == "tekton.dev/v1" {
		v.Engine = "Tekton"
	} else if b["engine"] == nil && valid(str(b, "templateRef")) {
		v.Engine = "Argo"
	}
	if v.Engine != "Unknown" {
		v.Protocol = "LegacyPatch"
		if b["authorizationRequired"] == false {
			v.Protocol = "Disabled"
		} else if b["controllerClaim"] == true {
			v.Protocol = "ControllerClaimV1"
		}
	}
	if v.Protocol == "ControllerClaimV1" && opaque(str(x, "authorization")) && pinPattern.MatchString(str(x, "intentHash")) && sameRef(c, x, "workflow", "workflowUID", "intentHash", "authorization") {
		v.Claim = "Confirmed"
	}
	if b["reviewDigest"] == true {
		v.Integrity = "DigestRequired"
	}
	if r.Review != "" {
		v.Review = r.Review
	}
	rec := obj(obj(o, "spec"), "reconciliation")
	if rec["driftCheckSchedule"] != nil {
		v.Cadence = "Cron"
	} else if rec["driftCheckInterval"] != nil {
		v.Cadence = "Interval"
	}
	if rec["driftCheckMode"] == "ReadOnly" || rec["driftCheckMode"] == "Reconcile" {
		v.Remediation = str(rec, "driftCheckMode")
	}
	if x["reason"] == "Verified" && closure(x) == "Confirmed" && timestamp(x, "finishedAt") != "" {
		v.Verification = timestamp(x, "finishedAt")
	}
	return v
}
