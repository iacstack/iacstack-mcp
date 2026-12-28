package stack

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
)

func ownedBy(o, parent Object) bool {
	count := 0
	for _, v := range arr(meta(o), "ownerReferences") {
		ref, _ := v.(Object)
		if ref["controller"] != true {
			continue
		}
		count++
		if ref["uid"] != uid(parent) || ref["name"] != name(parent) || ref["kind"] != parent["kind"] || ref["apiVersion"] != parent["apiVersion"] {
			return false
		}
	}
	return count == 1 && uid(parent) != "" && meta(o)["deletionTimestamp"] == nil && meta(o)["namespace"] == meta(parent)["namespace"]
}

// Return only bounded metadata. Task results are never an approval source.
func (s *Service) tektonNodes(ctx context.Context, q EvidenceInput, w *Workflow) (Object, error) {
	stack, e := s.get(ctx, stacks, q.Name)
	if e != nil {
		return nil, e
	}
	x := obj(obj(stack, "status"), "execution")
	b := obj(x, "integration")
	if num(x, "sequence") != q.Sequence || x["workflowUID"] != q.WorkflowUID || x["workflow"] != w.Name || b["namespace"] != w.Namespace || b["engine"] != "tekton" || b["kind"] != "PipelineRun" || b["apiVersion"] != "tekton.dev/v1" || obj(x, "intent")["uid"] != uid(stack) {
		return nil, Conflict
	}
	parent, e := s.get(ctx, pipelines, w.Name)
	if e != nil {
		return nil, e
	}
	spec := obj(parent, "spec")
	annotation := obj(meta(parent), "annotations")
	data, _ := json.Marshal(obj(spec, "pipelineSpec"))
	if uid(parent) != w.UID || meta(parent)["deletionTimestamp"] != nil || annotation["iacstack.io/uid"] != uid(stack) || annotation["iacstack.io/stack"] != q.Name || annotation["iacstack.io/namespace"] != s.Namespace || fmt.Sprintf("%x", sha256.Sum256(data)) != b["sha256"] || !valid(str(b, "serviceAccountName")) || obj(spec, "taskRunTemplate")["serviceAccountName"] != b["serviceAccountName"] {
		return nil, Conflict
	}
	declared := map[string]bool{}
	for _, group := range []string{"tasks", "finally"} {
		for _, v := range arr(obj(spec, "pipelineSpec"), group) {
			task, _ := v.(Object)
			label := str(task, "name")
			if !nsValid(label) || declared[label] {
				return nil, Conflict
			}
			declared[label] = true
		}
	}
	refs := arr(obj(parent, "status"), "childReferences")
	if len(refs) == 0 || len(refs) > 64 {
		return nil, Unavailable
	}
	nodes := Object{}
	for _, v := range refs {
		ref, _ := v.(Object)
		label := str(ref, "pipelineTaskName")
		g := tasks
		if ref["kind"] == "CustomRun" {
			g = customs
		}
		if !declared[label] || ref["kind"] != kinds[g] || ref["apiVersion"] != g.GroupVersion().String() {
			return nil, Conflict
		}
		child, e := s.get(ctx, g, str(ref, "name"))
		if e != nil {
			return nil, e
		}
		id := uid(child)
		if !valid(id) || nodes[id] != nil || ref["uid"] != nil && ref["uid"] != id || !ownedBy(child, parent) || obj(meta(child), "labels")["tekton.dev/pipelineTask"] != label || g == tasks && obj(child, "spec")["serviceAccountName"] != b["serviceAccountName"] {
			return nil, Conflict
		}
		st := obj(child, "status")
		phase := "Unknown"
		observed := false
		for _, v := range arr(st, "conditions") {
			c, _ := v.(Object)
			if c["type"] == "Succeeded" {
				if observed {
					return nil, Conflict
				}
				observed = true
				switch c["status"] {
				case "True":
					phase = "Succeeded"
				case "False":
					phase = "Failed"
				}
			}
		}
		steps := arr(st, "steps")
		if len(steps) > 64 || g != tasks && len(steps) > 0 {
			return nil, Conflict
		}
		split := len(steps) > 1
		if len(steps) == 0 {
			steps = []any{Object{}}
		}
		for _, item := range steps {
			step, _ := item.(Object)
			container := str(step, "container")
			key, display, result := id, label, phase
			if split {
				if !nsValid(container) || !strings.HasPrefix(container, "step-") {
					return nil, Conflict
				}
				key = fmt.Sprintf("step-%x", sha256.Sum256([]byte(id+"\n"+container)))[:45]
				display = label + "." + container
				result = "Unknown"
				if exit, ok := obj(step, "terminated")["exitCode"].(int64); ok {
					if exit == 0 {
						result = "Succeeded"
					} else {
						result = "Failed"
					}
				}
			}
			if nodes[key] != nil {
				return nil, Conflict
			}
			nodes[key] = Object{"id": key, "templateName": display, "type": ref["kind"], "phase": result, "startedAt": st["startTime"], "finishedAt": st["completionTime"], "task": name(child), "taskUID": id, "pod": st["podName"], "container": container}
		}
	}
	return nodes, nil
}

func (s *Service) taskLogs(ctx context.Context, q LogInput, n Object, w *Workflow) (Logs, error) {
	t, e := s.get(ctx, tasks, str(n, "task"))
	if e != nil {
		return Logs{}, e
	}
	if uid(t) != n["taskUID"] || obj(t, "status")["podName"] != n["pod"] {
		return Logs{}, Conflict
	}
	steps := arr(obj(t, "status"), "steps")
	container := str(n, "container")
	matches := 0
	for _, v := range steps {
		step, _ := v.(Object)
		if step["container"] == container {
			matches++
		}
	}
	if matches != 1 {
		return Logs{}, Unsupported
	}
	if !nsValid(container) || !strings.HasPrefix(container, "step-") {
		return Logs{}, Conflict
	}
	pod, e := s.get(ctx, pods, str(n, "pod"))
	if e != nil {
		return Logs{}, e
	}
	if !ownedBy(pod, t) {
		return Logs{}, Conflict
	}
	count := 0
	for _, v := range arr(obj(pod, "spec"), "containers") {
		c, _ := v.(Object)
		if c["name"] == container {
			count++
		}
	}
	if count != 1 {
		return Logs{}, Conflict
	}
	raw, e := s.containerTail(ctx, name(pod), container)
	if e != nil {
		return Logs{}, e
	}
	live, e := s.get(ctx, pods, name(pod))
	if e != nil {
		return Logs{}, e
	}
	fresh, _, e := s.node(ctx, q.NodeInput)
	if e != nil {
		return Logs{}, e
	}
	if uid(live) != uid(pod) || !ownedBy(live, t) || fresh["task"] != n["task"] || fresh["pod"] != n["pod"] || fresh["taskUID"] != n["taskUID"] || fresh["container"] != container {
		return Logs{}, Conflict
	}
	lines, next := sanitize(raw, q.Offset)
	return Logs{*w, q.Node, lines, next}, nil
}
