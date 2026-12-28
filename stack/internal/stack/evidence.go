package stack

import (
	"context"
	"slices"
	"sort"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type EvidenceInput struct {
	Target
	Sequence    int64  `json:"sequence"`
	WorkflowUID string `json:"workflowUID"`
}

func (s *Service) bound(ctx context.Context, q EvidenceInput) (*Attempt, error) {
	if q.Sequence < 1 || !opaque(q.WorkflowUID) {
		return nil, Invalid
	}
	o, e := s.get(ctx, stacks, q.Name)
	if e != nil {
		return nil, e
	}
	a := s.attempt(o, row(o))
	if a == nil || a.Sequence != q.Sequence || a.Workflow == nil || a.Workflow.UID != q.WorkflowUID {
		return nil, Conflict
	}
	return a, nil
}
func (s *Service) policy(ctx context.Context, q EvidenceInput) (Policy, error) {
	a, e := s.bound(ctx, q)
	if e != nil {
		return Policy{}, e
	}
	if a.Policy == nil {
		return Policy{Decision: "Unknown"}, nil
	}
	return *a.Policy, nil
}
func (s *Service) nodes(ctx context.Context, q EvidenceInput) (Object, *Workflow, error) {
	a, e := s.bound(ctx, q)
	if e != nil {
		return nil, nil, e
	}
	w := a.Workflow
	if s.WorkflowNamespace == "" {
		return nil, nil, Unsupported
	}
	if w.Namespace != s.WorkflowNamespace {
		return nil, nil, Forbidden
	}
	if a.engine == "tekton" {
		nodes, e := s.tektonNodes(ctx, q, w)
		return nodes, w, e
	}
	if a.engine != "" && a.engine != "argo" {
		return nil, nil, Unsupported
	}
	o, e := s.get(ctx, workflows, w.Name)
	if e != nil {
		return nil, nil, e
	}
	if uid(o) != w.UID {
		return nil, nil, Conflict
	}
	nodes := obj(obj(o, "status"), "nodes")
	if len(nodes) == 0 {
		return nil, nil, Unavailable
	}
	return nodes, w, nil
}

type Step struct {
	ID       string `json:"id"`
	Template string `json:"template,omitempty"`
	Type     string `json:"type,omitempty"`
	Phase    string `json:"phase,omitempty"`
	Started  string `json:"startedAt,omitempty"`
	Finished string `json:"finishedAt,omitempty"`
	Duration *int64 `json:"durationSeconds,omitempty"`
}
type Steps struct {
	Workflow  Workflow `json:"workflow"`
	Items     []Step   `json:"items"`
	Truncated bool     `json:"truncated"`
}

func (s *Service) steps(ctx context.Context, q EvidenceInput) (Steps, error) {
	nodes, w, e := s.nodes(ctx, q)
	if e != nil {
		return Steps{}, e
	}
	var ids []string
	for id := range nodes {
		if valid(id) && str(obj(nodes, id), "id") == id {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	out := Steps{Workflow: *w, Items: []Step{}, Truncated: len(nodes) > min(len(ids), 100)}
	for _, id := range ids[:min(100, len(ids))] {
		n := obj(nodes, id)
		start, end := timestamp(n, "startedAt"), timestamp(n, "finishedAt")
		out.Items = append(out.Items, Step{id, clean(str(n, "templateName")), code(str(n, "type")), code(str(n, "phase")), start, end, duration(start, end)})
	}
	return out, nil
}

type NodeInput struct {
	EvidenceInput
	Node string `json:"node" jsonschema:"Exact node ID returned by get_execution_steps"`
}

func (s *Service) node(ctx context.Context, q NodeInput) (Object, *Workflow, error) {
	if !valid(q.Node) {
		return nil, nil, Invalid
	}
	nodes, w, e := s.nodes(ctx, q.EvidenceInput)
	if e != nil {
		return nil, nil, e
	}
	n := obj(nodes, q.Node)
	if str(n, "id") != q.Node {
		return nil, nil, Missing
	}
	return n, w, nil
}

type Artifacts struct {
	Workflow Workflow `json:"workflow"`
	Node     string   `json:"node"`
	Names    []string `json:"names"`
}

func (s *Service) artifacts(ctx context.Context, q NodeInput) (Artifacts, error) {
	if len(s.Artifacts) == 0 {
		return Artifacts{}, Unsupported
	}
	n, w, e := s.node(ctx, q)
	if e != nil {
		return Artifacts{}, e
	}
	if n["type"] == "TaskRun" || n["type"] == "CustomRun" {
		return Artifacts{}, Unsupported
	}
	a := Artifacts{Workflow: *w, Node: q.Node, Names: []string{}}
	for _, v := range arr(obj(n, "outputs"), "artifacts") {
		art, _ := v.(Object)
		ref := str(art, "name")
		if valid(ref) && slices.Contains(s.Artifacts, ref) && !slices.Contains(a.Names, ref) {
			a.Names = append(a.Names, ref)
		}
	}
	return a, nil
}
func owns(p Object, w *Workflow, node string) bool {
	if str(obj(meta(p), "annotations"), "workflows.argoproj.io/node-id") != node {
		return false
	}
	for _, raw := range arr(meta(p), "ownerReferences") {
		o, _ := raw.(Object)
		if o["controller"] == true && str(o, "apiVersion") == "argoproj.io/v1alpha1" && str(o, "kind") == "Workflow" && str(o, "uid") == w.UID && str(o, "name") == w.Name {
			return true
		}
	}
	return false
}

type LogInput struct {
	NodeInput
	Offset int `json:"offset,omitempty" jsonschema:"Offset within the latest bounded tail"`
}
type Logs struct {
	Workflow Workflow `json:"workflow"`
	Node     string   `json:"node"`
	Lines    []string `json:"sanitizedTail"`
	Next     int      `json:"nextOffset,omitempty"`
}

// A closed vocabulary instead of attempting to enumerate secret formats.
func sanitize(data []byte, offset int) ([]string, int) {
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if len(data) == 0 || offset >= len(lines) {
		return []string{}, 0
	}
	end := min(offset+25, len(lines))
	out := []string{}
	for _, line := range lines[offset:end] {
		switch line {
		case "No changes. Your infrastructure matches the configuration.", "Success! The configuration is valid.", "Verified", "NoChanges", "Blocked", "Cancelled", "Initializing the backend...", "Initializing provider plugins...", "Terraform has been successfully initialized!", "OpenTofu has been successfully initialized!":
			out = append(out, line)
		default:
			out = append(out, "[redacted]")
		}
	}
	if end == len(lines) {
		end = 0
	}
	return out, end
}
func (s *Service) logs(ctx context.Context, q LogInput) (Logs, error) {
	if !s.Logs {
		return Logs{}, Unsupported
	}
	if q.Offset < 0 || q.Offset >= 100 {
		return Logs{}, Invalid
	}
	n, w, e := s.node(ctx, q.NodeInput)
	if e != nil {
		return Logs{}, e
	}
	if n["type"] == "TaskRun" {
		return s.taskLogs(ctx, q, n, w)
	}
	if str(n, "type") != "Pod" {
		return Logs{}, Unsupported
	}
	list, next, e := s.page(ctx, pods, metav1.ListOptions{Limit: 100, LabelSelector: "workflows.argoproj.io/workflow=" + w.Name})
	if e != nil {
		return Logs{}, e
	}
	if next != "" {
		return Logs{}, Unavailable
	}
	var pod Object
	for _, p := range list {
		if owns(p, w, q.Node) {
			if pod != nil {
				return Logs{}, Conflict
			}
			pod = p
		}
	}
	if pod == nil {
		return Logs{}, Missing
	}
	raw, e := s.tail(ctx, name(pod))
	if e != nil {
		return Logs{}, classify(e)
	}
	current, e := s.get(ctx, pods, name(pod))
	if e != nil {
		return Logs{}, e
	}
	if uid(current) != uid(pod) || !owns(current, w, q.Node) {
		return Logs{}, Conflict
	}
	if _, _, e := s.node(ctx, q.NodeInput); e != nil {
		return Logs{}, e
	}
	lines, offset := sanitize(raw, q.Offset)
	return Logs{*w, q.Node, lines, offset}, nil
}
