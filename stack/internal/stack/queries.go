package stack

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"sort"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/util/validation"
)

type Target struct {
	Name string `json:"name" jsonschema:"Existing stack name in the configured namespace"`
}
type Page struct {
	Limit  int    `json:"limit,omitempty" jsonschema:"Objects to scan before filtering (default 50 maximum 100)"`
	Cursor string `json:"cursor,omitempty" jsonschema:"Continue token returned for the same query"`
}

func (p Page) options() (metav1.ListOptions, error) {
	if p.Limit < 0 || p.Limit > 100 || len(p.Cursor) > 4096 {
		return metav1.ListOptions{}, Invalid
	}
	if p.Limit == 0 {
		p.Limit = 50
	}
	return metav1.ListOptions{Limit: int64(p.Limit), Continue: p.Cursor}, nil
}

type FleetQuery struct {
	Team        string `json:"team,omitempty"`
	Environment string `json:"environment,omitempty"`
	OverDay     bool   `json:"continuousDriftOver24h,omitempty"`
	Page
	Labels   map[string]string `json:"labels,omitempty"`
	State    string            `json:"state,omitempty"`
	Drift    *bool             `json:"drift,omitempty"`
	Approval *bool             `json:"approval,omitempty"`
}
type Fleet struct {
	Partial bool           `json:"partial,omitempty"`
	Items   []Row          `json:"items"`
	Counts  map[string]int `json:"pageCounts"`
	Next    string         `json:"next,omitempty"`
}

func (s *Service) fleet(ctx context.Context, q FleetQuery) (Fleet, error) {
	return s.fleetAt(ctx, q, time.Now)
}

func (s *Service) fleetAt(ctx context.Context, q FleetQuery, clock func() time.Time) (Fleet, error) {
	f := Fleet{Items: []Row{}, Counts: map[string]int{}}
	opts, e := q.options()
	if e != nil || len(q.Labels) > 12 || !slices.Contains([]string{"", "ready", "running", "waiting", "pending", "approval", "idle", "drift", "blocked", "suspended", "failed", "destroyed", "unknown"}, q.State) {
		return f, Invalid
	}
	for k, v := range q.Labels {
		if len(validation.IsQualifiedName(k)) > 0 || len(validation.IsValidLabelValue(v)) > 0 {
			return f, Invalid
		}
	}
	filters := labels.Set{}
	for k, v := range q.Labels {
		filters[k] = v
	}
	for k, v := range map[string]string{"iacstack.io/team": q.Team, "iacstack.io/environment": q.Environment} {
		if v != "" {
			if len(validation.IsValidLabelValue(v)) > 0 || filters.Has(k) && filters.Get(k) != v {
				return f, Invalid
			}
			filters[k] = v
		}
	}
	opts.LabelSelector = filters.String()
	rows, next, e := s.page(ctx, stacks, opts)
	if e != nil {
		return f, e
	}
	f.Next = next
	now := clock()
	for _, o := range rows {
		if q.Team != "" && str(obj(meta(o), "labels"), "iacstack.io/team") != q.Team || q.Environment != "" && str(obj(meta(o), "labels"), "iacstack.io/environment") != q.Environment {
			continue
		}
		r := rowAt(o, now)
		if q.OverDay {
			if r.Observation == nil || r.Observation.State == "Unknown" || r.Observation.State == "Detected" && !r.Observation.Continuous {
				f.Partial = true
				continue
			}
			if !r.Observation.overDay() {
				continue
			}
		}
		drift := r.State == "drift" || r.Drift != nil && *r.Drift || r.Observation != nil && r.Observation.State == "Detected"
		if q.State != "" && q.State != r.State && !(q.State == "drift" && drift) {
			continue
		}
		if q.Drift != nil && (*q.Drift != drift || (!drift && r.Drift == nil)) {
			continue
		}
		if q.Approval != nil && (*q.Approval != (r.State == "approval") || (!*q.Approval && str(obj(obj(o, "status"), "execution"), "approvalState") == "")) {
			continue
		}
		f.Items = append(f.Items, r)
		f.Counts[r.State]++
	}
	sort.Slice(f.Items, func(i, j int) bool { return f.Items[i].Name < f.Items[j].Name })
	return f, nil
}

type Status struct {
	Row
	Capabilities *ObservedCapabilities `json:"observedCapabilities,omitempty"`
	Execution    *Attempt              `json:"execution,omitempty"`
	Last         *Receipt              `json:"lastReconcileRequest,omitempty"`
	Request      Slot                  `json:"request"`
	Partial      []string              `json:"partial,omitempty"`
}

func (s *Service) status(ctx context.Context, q Target) (Status, error) {
	var prev Status
	for pass := 0; pass < 2; pass++ {
		slot, se := s.get(ctx, slots, q.Name)
		o, e := s.get(ctx, stacks, q.Name)
		if e != nil {
			return Status{}, e
		}
		r := row(o)
		v := Status{Row: r, Execution: s.attempt(o, r), Last: receipt(o)}
		if s.ControllerVersion == release085 {
			v.Capabilities = observedCapabilities(o)
		}
		if se != nil {
			v.Request.State = string(classify(se))
			if se != Missing {
				v.Partial = []string{"slot:" + v.Request.State}
			}
			return v, nil
		}
		v.Request = derive(o, slot, r)
		if pass == 1 && (prev.UID != v.UID || v.Request.WaitingFor != nil && !reflect.DeepEqual(prev.Request, v.Request)) {
			v.Request = Slot{State: "Indeterminate"}
		}
		if pass == 1 || v.Request.State != "Indeterminate" && v.Request.WaitingFor == nil {
			return v, nil
		}
		prev = v
	}
	return Status{}, Unavailable
}

type GraphInput struct {
	Descendants bool `json:"descendants,omitempty"`
	Target
	Depth int `json:"depth,omitempty" jsonschema:"Maximum edge depth 1-6 (default 3)"`
}
type Edge struct {
	Stack    string `json:"stack"`
	Requires string `json:"requires"`
}
type Graph struct {
	Nodes   []Row    `json:"nodes"`
	Edges   []Edge   `json:"edges"`
	Cycle   bool     `json:"cycleObserved"`
	Partial []string `json:"partial,omitempty"`
}

func (s *Service) graph(ctx context.Context, q GraphInput) (Graph, error) {
	g := Graph{Nodes: []Row{}, Edges: []Edge{}}
	if q.Depth < 0 || q.Depth > 6 {
		return g, Invalid
	}
	if q.Depth == 0 {
		q.Depth = 3
	}
	root, e := s.get(ctx, stacks, q.Name)
	if e != nil {
		return g, e
	}
	type entry struct {
		o     Object
		depth int
	}
	queue := []entry{{root, 0}}
	seen := map[string]bool{q.Name: true}
	links := map[string][]string{}
	partial := func(reason string) {
		if !slices.Contains(g.Partial, reason) {
			g.Partial = append(g.Partial, reason)
		}
	}
	var reverse map[string][]Object
	versions := map[string]string{q.Name: str(meta(root), "resourceVersion")}
	if q.Descendants {
		var complete bool
		reverse, complete = s.reverseIndex(ctx)
		if !complete {
			partial("IncompleteInventory")
		}
	}
	for len(queue) > 0 {
		item := queue[0]
		queue = queue[1:]
		g.Nodes = append(g.Nodes, row(item.o))
		deps := arr(obj(item.o, "spec"), "dependsOn")
		if q.Descendants {
			deps = nil
			for _, d := range reverse[name(item.o)] {
				deps = append(deps, d)
			}
		}
		if item.depth >= q.Depth && len(deps) > 0 {
			partial("DepthLimit")
			continue
		}
		if len(deps) > 64 {
			partial("EdgeLimit")
			deps = deps[:64]
		}
		for _, raw := range deps {
			dep, _ := raw.(Object)
			n := str(dep, "name")
			if len(g.Edges) >= 128 {
				partial("EdgeLimit")
				break
			}
			if !valid(n) {
				partial("InvalidReference")
				continue
			}
			if _, ok := seen[n]; !ok {
				if len(seen) >= 32 {
					partial("NodeLimit")
					continue
				}
				o, e := s.get(ctx, stacks, n)
				if q.Descendants && e == nil {
					if uid(o) != dep["uid"] || str(meta(o), "resourceVersion") != dep["version"] {
						e = Conflict
					} else {
						versions[n] = str(dep, "version")
					}
				}
				seen[n] = e == nil
				if e != nil {
					partial(string(classify(e)))
					continue
				}
				queue = append(queue, entry{o, item.depth + 1})
			}
			if seen[n] {
				from := name(item.o)
				if q.Descendants {
					if versions[n] != dep["version"] {
						partial("Stale")
						continue
					}
					g.Edges = append(g.Edges, Edge{n, from})
				} else {
					g.Edges = append(g.Edges, Edge{from, n})
				}
				links[from] = append(links[from], n)
			}
		}
	}
	colors := map[string]int{}
	var visit func(string)
	visit = func(n string) {
		if colors[n] == 1 {
			g.Cycle = true
		}
		if colors[n] != 0 {
			return
		}
		colors[n] = 1
		for _, next := range links[n] {
			visit(next)
		}
		colors[n] = 2
	}
	visit(q.Name)
	return g, nil
}

type RequestQuery struct {
	Page
	Kind  string `json:"kind,omitempty" jsonschema:"run (default), check or retry, one resource per cursor"`
	Stack string `json:"stack,omitempty"`
	Phase string `json:"phase,omitempty"`
}
type History struct {
	Items     []Request `json:"items"`
	Next      string    `json:"next,omitempty"`
	Execution *Attempt  `json:"currentAttempt,omitempty"`
	Last      *Receipt  `json:"lastReconcileRequest,omitempty"`
	Partial   []string  `json:"partial,omitempty"`
}

func (s *Service) requests(ctx context.Context, q RequestQuery) (History, error) {
	h := History{Items: []Request{}}
	opts, e := q.options()
	if e != nil || q.Phase != "" && code(q.Phase) == "" {
		return h, Invalid
	}
	var stackUID string
	if q.Stack != "" {
		o, e := s.get(ctx, stacks, q.Stack)
		if e != nil {
			return h, e
		}
		stackUID = uid(o)
		h.Execution = s.attempt(o, row(o))
		h.Last = receipt(o)
	}
	resource := runs
	switch q.Kind {
	case "", "run":
	case "retry":
		if !s.retryPinned() {
			return h, Unsupported
		}
		resource = retries
	case "check":
		if s.ControllerVersion != release085 {
			return h, Unsupported
		}
		resource = checks
	default:
		return h, Invalid
	}
	list, next, e := s.page(ctx, resource, opts)
	if e != nil {
		if stackUID == "" {
			return h, e
		}
		h.Partial = []string{"requests:" + string(classify(e))}
		return h, nil
	}
	h.Next = next
	for _, o := range list {
		var r Request
		switch resource {
		case retries:
			r, e = projectRetry(o)
		case checks:
			r, e = s.projectCheck(o)
		default:
			r = request(o)
		}
		if e != nil {
			if len(h.Partial) == 0 {
				h.Partial = []string{"requests:InvalidReceipt"}
			}
			continue
		}
		if q.Stack != "" && (r.Stack.UID != stackUID || r.Stack.Name != q.Stack) || q.Phase != "" && r.Phase != q.Phase {
			continue
		}
		h.Items = append(h.Items, r)
	}
	return h, nil
}

type RequestInput struct {
	Name string `json:"name"`
	Kind string `json:"kind,omitempty" jsonschema:"run (default), check or retry"`
}

func (s *Service) getRequest(ctx context.Context, q RequestInput) (Request, error) {
	if q.Kind == "retry" {
		return s.readRetry(ctx, q.Name)
	}
	if q.Kind == "check" {
		o, e := s.get(ctx, checks, q.Name)
		if e != nil {
			return Request{}, e
		}
		return s.projectCheck(o)
	}
	if q.Kind != "" && q.Kind != "run" {
		return Request{}, Invalid
	}
	o, e := s.get(ctx, runs, q.Name)
	if e != nil {
		return Request{}, e
	}
	return request(o), nil
}

type OperationInput struct {
	Kind     string `json:"kind" jsonschema:"run, check, reconcile or retry"`
	Name     string `json:"name" jsonschema:"Request name (slot name for reconcile)"`
	UID      string `json:"uid" jsonschema:"Request UID from submission or named read"`
	Sequence int64  `json:"sequence,omitempty" jsonschema:"Required for reconcile"`
}
type Result struct {
	State    string   `json:"state"`
	Terminal bool     `json:"terminalObserved"`
	Request  *Request `json:"request,omitempty"`
	Attempt  *Attempt `json:"attempt,omitempty"`
}

func (s *Service) result(ctx context.Context, q OperationInput) (Result, error) {
	if !opaque(q.UID) {
		return Result{}, Invalid
	}
	if (q.Kind == "run" || q.Kind == "retry" || q.Kind == "check") && q.Sequence == 0 {
		r, e := s.getRequest(ctx, RequestInput{Name: q.Name, Kind: q.Kind})
		if e != nil {
			return Result{}, e
		}
		if r.UID != q.UID {
			return Result{}, Conflict
		}
		v := Result{State: r.Phase, Request: &r}
		if q.Kind == "check" {
			v.Terminal = r.Observed && ((r.Phase == "Succeeded" || r.Phase == "Failed") && r.Closure == "Confirmed" || (r.Phase == "Rejected" || r.Phase == "Blocked") && r.Closure == "NotStarted")
			return v, nil
		}
		if q.Kind == "retry" {
			v.Terminal = s.retryTerminal(r)
			return v, nil
		}
		switch r.Phase {
		case "Expired", "Rejected":
			v.Terminal = (s.ControllerVersion != release085 || r.Finished != "") && (r.Closure == "" && s.ControllerVersion != release085 || r.Closure == "NotStarted")
		case "Succeeded", "Failed", "Cancelled", "Blocked":
			v.Terminal = r.Sequence > 0 && r.Finished != "" && s.finished(r.Closure) && (s.ControllerVersion != release085 || r.Workflow != nil && r.Workflow.UID != "")
		}
		return v, nil
	}
	if q.Kind != "reconcile" || q.Sequence <= 0 {
		return Result{}, Invalid
	}
	v, e := s.status(ctx, Target{q.Name})
	if e != nil {
		return Result{}, e
	}
	if v.Request.State == "Forbidden" {
		return Result{}, Forbidden
	}
	if v.Request.UID != q.UID || v.Request.Sequence == nil || *v.Request.Sequence < q.Sequence {
		return Result{}, Conflict
	}
	if v.Last == nil || v.Last.UID != q.UID || v.Last.Sequence != q.Sequence {
		if *v.Request.Sequence != q.Sequence {
			return Result{}, Conflict
		}
		return Result{State: v.Request.State}, nil
	}
	a := v.Execution
	if a == nil || a.Workflow == nil || a.Workflow.Name != v.Last.Workflow || a.Workflow.UID == "" || a.Trigger != "OnDemand" {
		return Result{State: "Accepted"}, nil
	}
	if v.Reason == "RetryScheduled" {
		return Result{State: "RetryScheduled", Attempt: a}, nil
	}
	return Result{State: a.Phase, Terminal: a.Finished != "" && s.finished(a.Closure) && slices.Contains([]string{"Succeeded", "Failed", "Cancelled", "Blocked"}, a.Phase), Attempt: a}, nil
}
func (s *Service) finished(c string) bool {
	return c == "Confirmed" || s.ControllerVersion != release085 && c == ""
}

func (s *Service) projectCheck(o Object) (Request, error) {
	r, err := checkReceipt(o)
	if err == nil && s.ControllerVersion == release085 && r.Observed {
		b, _ := json.Marshal([]any{s.Namespace, name(o), obj(o, "spec")})
		if obj(o, "status")["eventID"] != checksum(b) {
			return Request{}, Conflict
		}
	}
	return r, err
}
func checkReceipt(o Object) (Request, error) {
	spec, st := obj(o, "spec"), obj(o, "status")
	ref := obj(spec, "stackRef")
	if spec["operation"] != "Check" || !valid(str(ref, "name")) || !opaque(str(ref, "uid")) || num(ref, "generation") < 1 {
		return Request{}, Conflict
	}
	base := request(Object{"metadata": meta(o), "spec": spec})
	p := str(st, "phase")
	if p == "" {
		return base, nil
	}
	base.Phase = "Unknown"
	if num(meta(o), "generation") < 1 || num(st, "observedGeneration") != num(meta(o), "generation") || !pinPattern.MatchString(str(st, "eventID")) {
		return base, nil
	}
	v := base
	v.Phase = p
	v.Reason = code(str(st, "reason"))
	v.Closure = closure(st)
	v.Accepted = timestamp(st, "acceptedAt")
	v.Finished = timestamp(st, "finishedAt")
	v.Workflow = workflow(str(st, "namespace"), str(st, "workflow"), str(st, "workflowUID"))
	switch p {
	case "Waiting", "Running", "Blocked", "Rejected":
	case "Succeeded", "Failed":
		if v.Finished == "" || v.Closure != "Confirmed" || v.Workflow == nil || v.Workflow.UID == "" ||
			(p == "Succeeded" && v.Reason != "NoChanges" && v.Reason != "ChangesDetected") {
			return base, nil
		}
	default:
		return base, nil
	}
	v.Observed = true
	return v, nil
}
