package stack

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

const pluginSHA = "b1fefa62b876451db951fb86e6a243cc694c6d33aa192bed608f1ba051bb0b7d"

// RunnerPins are selected by the operator before discovery. No tool can choose
// an image, rewrite the catalog or attest that a registry is reachable.
type RunnerPins struct {
	Terraform, OpenTofu string
	Gate                bool
}

func (p *RunnerPins) Flags(f *flag.FlagSet) {
	f.StringVar(&p.Terraform, "terraform-runner", "", "reviewed Terraform 1.17.2 recipe image pinned by digest")
	f.StringVar(&p.OpenTofu, "opentofu-runner", "", "reviewed OpenTofu 1.13.11 recipe image pinned by digest")
	f.BoolVar(&p.Gate, "runner-gate-v121", false, "all enrolled runners include Gate v1.2.1")
}

var imagePin = regexp.MustCompile(`^[a-z0-9]+([._/-][a-z0-9]+)*@sha256:[0-9a-f]{64}$`)

func (p RunnerPins) valid() bool {
	for _, v := range []string{p.Terraform, p.OpenTofu} {
		if v == "" {
			continue
		}
		repo, digest, ok := strings.Cut(v, "@sha256:")
		host, _, path := strings.Cut(repo, "/")
		if !ok || !path || !valid(host) || len(repo) > 255 || !imagePin.MatchString(v) || digest == strings.Repeat("0", 64) || sensitive.MatchString(v) {
			return false
		}
		switch v[len(v)-64:] {
		case "90d17b2ce70cd140f586cb0f027222ce244bd461b32218bb3782c6d72994fcc6",
			"75dba0271cdd6c5213f84b4d6101a4c389adda82be7e1c24948ea5881042decf",
			"f4659b9658e9df58b333130a25ef4a8676ebf6aa68c7784d295dec7c3d95c031":
			return false
		}
	}
	return !p.Gate || p.Terraform != "" || p.OpenTofu != ""
}

type author struct {
	binary, document []byte
	runners          RunnerPins
}

func checksum(b []byte) string { v := sha256.Sum256(b); return hex.EncodeToString(v[:]) }
func snapshot(p string, max int64) ([]byte, error) {
	if !filepath.IsAbs(p) || filepath.Clean(p) != p {
		return nil, Invalid
	}
	fd, e := unix.Openat2(unix.AT_FDCWD, p, &unix.OpenHow{Flags: unix.O_RDONLY | unix.O_CLOEXEC | unix.O_NONBLOCK | unix.O_NOCTTY, Resolve: unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_NO_MAGICLINKS})
	if e != nil {
		return nil, Invalid
	}
	f := os.NewFile(uintptr(fd), "enrolled")
	defer f.Close()
	fi, e := f.Stat()
	if e != nil || !fi.Mode().IsRegular() || fi.Size() < 1 || fi.Size() > max {
		return nil, Invalid
	}
	b, e := io.ReadAll(io.LimitReader(f, max+1))
	if e != nil || int64(len(b)) != fi.Size() {
		return nil, Invalid
	}
	return b, nil
}
func enroll(cli, file string) (a author, err error) {
	if cli == "" && file == "" {
		return a, nil
	}
	if runtime.GOARCH != "amd64" {
		return a, Unsupported
	}
	if a.binary, err = snapshot(cli, 48<<20); err != nil || checksum(a.binary) != pluginSHA {
		return author{}, Invalid
	}
	if file != "" {
		if !strings.HasSuffix(file, ".yaml") && !strings.HasSuffix(file, ".yml") {
			return author{}, Invalid
		}
		if a.document, err = snapshot(file, 1<<20); err != nil {
			return author{}, Invalid
		}
	}
	return a, nil
}

type boundedOutput struct{ bytes.Buffer }

func (b *boundedOutput) Write(p []byte) (int, error) {
	if b.Len()+len(p) > 32<<10 {
		return 0, Unavailable
	}
	return b.Buffer.Write(p)
}

type workspace struct{ dir string }

func (w workspace) invoke(ctx context.Context, args ...string) ([]byte, int, error) {
	cmd := exec.CommandContext(ctx, filepath.Join(w.dir, "kubectl-iacstack"), args...)
	cmd.Dir = w.dir
	cmd.Env = []string{"PATH=/nonexistent", "LANG=C", "HOME=" + w.dir, "TMPDIR=" + w.dir, "GOMAXPROCS=2", "GOMEMLIMIT=192MiB"}
	cmd.WaitDelay = time.Second
	var out boundedOutput
	cmd.Stdout = &out
	cmd.Stderr = io.Discard
	err := cmd.Run()
	var ex *exec.ExitError
	if ctx.Err() != nil || err != nil && (!errors.As(err, &ex) || ex.ExitCode() < 1) {
		return nil, -1, Unavailable
	}
	return out.Bytes(), cmd.ProcessState.ExitCode(), nil
}
func (a author) open(ctx context.Context) (workspace, error) {
	if len(a.binary) == 0 {
		return workspace{}, Unsupported
	}
	dir, e := os.MkdirTemp("/tmp", "iacstack-author-")
	if e != nil {
		return workspace{}, Unavailable
	}
	w := workspace{dir}
	if os.WriteFile(filepath.Join(dir, "kubectl-iacstack"), a.binary, 0500) == nil {
		b, exit, e := w.invoke(ctx, "version")
		if e == nil && exit == 0 && strings.TrimSpace(string(b)) == "kubectl-iacstack "+release085 {
			return w, nil
		}
	}
	os.RemoveAll(dir)
	return workspace{}, Unavailable
}

type WorkflowDraft struct {
	Selection
	Name   string `json:"name"`
	Engine string `json:"engine" jsonschema:"argo or tekton"`
	Tool   string `json:"tool" jsonschema:"terraform or opentofu"`
	Preset string `json:"preset,omitempty" jsonschema:"manual-approval (default), direct-apply or policy-gate"`
}

func (a author) generate(ctx context.Context, q WorkflowDraft) (Object, error) {
	if !q.supported() {
		return nil, Unsupported
	}
	if q.Preset == "" {
		q.Preset = "manual-approval"
	}
	if !nsValid(q.Name) || len(q.Name) > 55 || sensitive.MatchString(q.Name) || q.Engine != "argo" && q.Engine != "tekton" || q.Tool != "terraform" && q.Tool != "opentofu" || q.Preset != "manual-approval" && q.Preset != "direct-apply" && q.Preset != "policy-gate" {
		return nil, Invalid
	}
	image := a.runners.Terraform
	if q.Tool == "opentofu" {
		image = a.runners.OpenTofu
	}
	if image == "" || q.Preset == "policy-gate" && !a.runners.Gate {
		return nil, Unsupported
	}
	w, e := a.open(ctx)
	if e != nil {
		return nil, e
	}
	defer os.RemoveAll(w.dir)
	_, n, e := w.invoke(ctx, "generate", "workflow", "--name", q.Name, "--engine", q.Engine, "--tool", q.Tool, "--preset", q.Preset, "--backend", "pvc", "--runner-image", image, "--output", "draft")
	if e != nil {
		return nil, e
	}
	if n != 0 {
		return Object{"generationExit": n, "guide": generatorDocs}, nil
	}
	b, e := snapshot(filepath.Join(w.dir, "draft/workflow.yaml"), 128<<10)
	if e != nil {
		return nil, Unavailable
	}
	example, e := snapshot(filepath.Join(w.dir, "draft/examples/stack.example.yaml"), 16<<10)
	if e != nil {
		return nil, Unavailable
	}
	lock, e := snapshot(filepath.Join(w.dir, "draft/generation.lock.yaml"), 16<<10)
	if e != nil {
		return nil, Unavailable
	}
	out, e := w.prove(ctx, b)
	if e != nil {
		return nil, e
	}
	out["generationExit"] = 0
	out["workflowYAML"] = string(b)
	out["exampleYAML"] = string(example)
	out["lockYAML"] = string(lock)
	out["review"] = "Operator-selected image. Verify the digest on every node, Python 3.11+ with sqlite3, Git HTTPS, CA roots, matching tool version, iacstack v0.8.5, kubectl for Tekton and Gate v1.2.1 for the policy preset. Review private PVCs, approval storage and identity. Offline proof only."
	return out, nil
}
func (a author) validate(ctx context.Context, q Selection) (Object, error) {
	if !q.supported() || len(a.document) == 0 {
		return nil, Unsupported
	}
	w, e := a.open(ctx)
	if e != nil {
		return nil, e
	}
	defer os.RemoveAll(w.dir)
	return w.prove(ctx, a.document)
}

type proof struct {
	Code   *int   `json:"code"`
	Effect string `json:"effect"`
	Proof  string `json:"proof"`
	Reason string `json:"reason"`
	Engine string `json:"engine"`
}

func (w workspace) prove(ctx context.Context, b []byte) (Object, error) {
	if os.WriteFile(filepath.Join(w.dir, "workflow.yaml"), b, 0600) != nil {
		return nil, Unavailable
	}
	out := Object{"cli": release085, "guide": generatorDocs, "sha256": checksum(b), "passed": false, "contract": sources + "docs/iacstack-execution-contract.md", "schema": schema085}
	for _, verb := range []string{"validate", "test"} {
		raw, exit, e := w.invoke(ctx, "contract", verb, "workflow.yaml", "--output", "json")
		if e != nil {
			return nil, e
		}
		var p proof
		if json.Unmarshal(raw, &p) != nil || p.Code == nil || *p.Code != exit || p.Effect != "none" {
			return nil, Unavailable
		}
		if p.Engine != "argo" && p.Engine != "tekton" {
			p.Engine = ""
		}
		switch p.Proof {
		case "offline", "offline-envelope", "offline-plan":
		default:
			p.Proof = ""
		}
		switch p.Reason {
		case "InvalidDocument", "InvalidGraph", "InvalidOptions", "InvalidProducers", "InvalidProfile", "InvalidTemplate", "InvalidTemplateName", "MissingEntrypoint", "MissingName", "ReferenceMismatch", "SimulationFailed", "UnsupportedGVK", "ExternalReference", "AdditionalEvidenceRequired", "ApprovedClusterFixtureRequired", "TektonEvidenceRequired", "StaticProfileValid", "SyntheticEnvelopeAccepted", "SyntheticPlanObserved":
		default:
			p.Reason = "Unrecognized"
		}
		out[verb] = p
		if exit != 0 {
			out["review"] = adaptation(p.Reason)
			return out, nil
		}
		if p.Engine == "" || verb == "validate" && (p.Proof != "offline" || p.Reason != "StaticProfileValid") || verb == "test" && !(p.Proof == "offline-envelope" && p.Reason == "SyntheticEnvelopeAccepted" || p.Proof == "offline-plan" && p.Reason == "SyntheticPlanObserved") {
			return nil, Unavailable
		}
	}
	out["passed"] = true
	out["review"] = "Preserve your module and workflow topology. Bind public inputs and selected outputs explicitly. Verify source resolution, result ownership, identity, storage and policy independently."
	return out, nil
}

func adaptation(reason string) string {
	switch reason {
	case "InvalidDocument", "UnsupportedGVK", "MissingName", "InvalidTemplateName":
		return "Review one named WorkflowTemplate or Pipeline in the supported API version. Keep module code and IaCStack intent separate."
	case "InvalidProducers", "SimulationFailed":
		return "Review which task emits each binding and result. Keep the resolution and final evidence bound to the same attempt."
	case "ExternalReference", "ReferenceMismatch", "InvalidGraph", "MissingEntrypoint", "InvalidTemplate":
		return "Trace the entrypoint, template and task references in your existing graph. Resolve references locally. The MCP cannot fetch definitions."
	case "AdditionalEvidenceRequired", "ApprovedClusterFixtureRequired", "TektonEvidenceRequired":
		return "The offline proof is incomplete. Review the documented engine-specific fixture with the platform owner."
	default:
		return "Review profile, parameters, producers and result bindings against the contract. Keep diagnostic details private."
	}
}
