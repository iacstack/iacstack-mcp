package gate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

type Capabilities struct {
	Version   string `json:"serverVersion"`
	Contract  string `json:"supportedContract,omitempty"`
	Status    string `json:"status"`
	CLI       string `json:"cliVersion,omitempty"`
	Plan      bool   `json:"evaluatePlan"`
	IAM       bool   `json:"evaluateIAM"`
	SARIF     bool   `json:"exportSARIF"`
	MaxInput  int    `json:"maxInputBytes"`
	SourceMap bool   `json:"sourceMapSupported"`
}
type Service struct {
	cfg      Config
	cap      Capabilities
	dir      string
	export   *os.File
	profiles map[string]*enrollment
	busy     chan struct{}
	mu       sync.Mutex
	reviews  map[string]*review
}

func (s *Service) Close() {
	if s.export != nil {
		s.export.Close()
	}
	if s.dir != "" {
		os.RemoveAll(s.dir)
	}
}

func New(ctx context.Context, c Config) (*Service, error) {
	if e := c.validate(); e != nil {
		return nil, e
	}
	s := &Service{cfg: c, cap: Capabilities{Version: Version, MaxInput: maxInput, Status: "Unsupported"}, profiles: map[string]*enrollment{}, busy: make(chan struct{}, 1), reviews: map[string]*review{}}
	if c.Contract != Contract && c.Contract != ReleaseContract && c.Contract != SourceCandidateContract {
		return s, nil
	}
	if c.Contract == ReleaseContract && c.BinaryDigest != releaseDigest {
		return nil, stale
	}
	dir, e := os.MkdirTemp("/tmp", "policy-gate-mcp-*")
	if e != nil {
		return nil, unavailable
	}
	s.dir = dir
	if e = s.initialize(ctx); e != nil {
		s.Close()
		return nil, e
	}
	return s, nil
}

func (s *Service) initialize(ctx context.Context) error {
	// Run a private copy of the exact bytes verified, never reopen the source
	// by path after verification. The candidate identifies itself only as dev.
	bin, e := read(s.cfg.Binary, 128<<20)
	if e != nil {
		return e
	}
	if digest(bin) != s.cfg.BinaryDigest {
		return stale
	}
	if os.WriteFile(filepath.Join(s.dir, "gate"), bin, 0500) != nil {
		return unavailable
	}
	want, status := "dev", "Development"
	if s.cfg.Contract == ReleaseContract {
		want, status = "v1.2.1", "Verified"
	}
	version, _, exit, e := s.command(ctx, s.dir, "--version")
	if e != nil || exit != 0 || strings.TrimSpace(string(version)) != want {
		return nil
	}
	s.cap.CLI = want
	out, help, exit, e := s.command(ctx, s.dir, "--help")
	if e != nil || exit != 0 {
		return nil
	}
	usage := string(out) + string(help)
	if !strings.Contains(usage, "evaluate --plan") || !strings.Contains(usage, "--format") {
		return nil
	}
	for id, p := range s.cfg.Profiles {
		if p.Advisory != nil && !strings.Contains(usage, "--decision-policy") ||
			p.DeployPolicy != nil && (!strings.Contains(usage, "--deploy-policy") || !strings.Contains(usage, "--deploy-context")) {
			return nil
		}
		a, e := enroll(s.cfg.PolicyRoot, id, p)
		if e != nil {
			return e
		}
		s.profiles[id] = a
	}
	// Source-map flags are allowed only for the explicit source candidate, not
	// for a published v1.2.1 or historical development contract. The operator
	// still enrolls the exact local executable digest; a development pin does
	// not establish a downloadable release.
	if s.cfg.Contract == SourceCandidateContract {
		if !strings.Contains(usage, "--source-map") || !strings.Contains(usage, "--source-root") {
			return nil
		}
		s.cap.SourceMap = true
	}
	for _, in := range s.cfg.Inputs {
		if in.SourceMap != nil && !s.cap.SourceMap {
			return unsupported
		}
		for _, id := range in.Profiles {
			if in.Kind != "plan" && !s.profiles[id].IAMOnly {
				return invalid
			}
		}
		if in.Kind == "plan" {
			s.cap.Plan = true
		} else if strings.Contains(usage, "evaluate-iam --policy") {
			s.cap.IAM = true
		}
	}
	if s.cfg.ExportRoot != "" && strings.Contains(usage, "--sarif") {
		s.export, e = openPath(s.cfg.ExportRoot, unix.O_RDONLY|unix.O_DIRECTORY)
		if e != nil {
			return e
		}
		var st unix.Stat_t
		if unix.Fstat(int(s.export.Fd()), &st) != nil || st.Uid != uint32(os.Geteuid()) || st.Mode&0077 != 0 {
			return forbidden
		}
		s.cap.SARIF = true
	}
	s.cap.Status = status
	s.cap.Contract = s.cfg.Contract
	return nil
}

type limited struct {
	buf bytes.Buffer
	max int
}

func (b *limited) Write(p []byte) (int, error) {
	if b.buf.Len()+len(p) > b.max {
		return 0, invalid
	}
	return b.buf.Write(p)
}
func (s *Service) command(ctx context.Context, dir string, args ...string) ([]byte, []byte, int, error) {
	ctx, cancel := context.WithTimeout(ctx, 24*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(s.dir, "gate"), args...)
	cmd.Dir = dir
	cmd.Env = []string{"LANG=C", "PATH=/nonexistent", "HOME=" + dir, "TMPDIR=" + dir, "GOMAXPROCS=2", "GOMEMLIMIT=256MiB"}
	cmd.WaitDelay = time.Second
	out, errout := &limited{max: maxReport}, &limited{max: 16 << 10}
	cmd.Stdout = out
	cmd.Stderr = errout
	err := cmd.Run()
	if ctx.Err() != nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() < 0 {
		return nil, nil, -1, unavailable
	}
	code := cmd.ProcessState.ExitCode()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return nil, nil, code, unavailable
	}
	return out.buf.Bytes(), errout.buf.Bytes(), code, nil
}

type EvaluationInput struct {
	Input   string `json:"input" jsonschema:"Enrolled input ID. Paths and inline content are forbidden."`
	Profile string `json:"profile" jsonschema:"Authorized local profile ID."`
}
type Evaluation struct {
	Status          string            `json:"status"`
	ExitCode        *int              `json:"exitCode,omitempty"`
	Error           string            `json:"error,omitempty"`
	ReviewID        string            `json:"reviewId,omitempty"`
	Kind            string            `json:"kind,omitempty"`
	Profile         string            `json:"profile,omitempty"`
	GateProfile     string            `json:"gateProfile,omitempty"`
	Packs           map[string]string `json:"packs,omitempty"`
	InputDigest     string            `json:"inputDigest,omitempty"`
	ContentDigest   string            `json:"contentDigest,omitempty"`
	SourceMapDigest string            `json:"sourceMapDigest,omitempty"`
	Advisory        string            `json:"advisory,omitempty"`
	AdvisoryDigest  string            `json:"advisoryPolicyDigest,omitempty"`
	Decision        string            `json:"deploymentDecision,omitempty"`
	DecisionReason  string            `json:"deploymentReason,omitempty"`
	PolicyDigest    string            `json:"deploymentPolicyDigest,omitempty"`
	ContextDigest   string            `json:"deploymentContextDigest,omitempty"`
	Summary         *Summary          `json:"summary,omitempty"`
	Findings        *int              `json:"findings,omitempty"`
	Unresolved      *int              `json:"unresolvedObservations,omitempty"`
	Export          bool              `json:"sarifAvailable"`
}

func technical(code int, reason string) Evaluation {
	r := Evaluation{Status: "TechnicalError", Error: reason}
	if code >= 0 {
		r.ExitCode = &code
	}
	return r
}

func (s *Service) evaluate(ctx context.Context, q EvaluationInput, iam bool) (Evaluation, error) {
	if iam && !s.cap.IAM || !iam && !s.cap.Plan {
		return Evaluation{}, unsupported
	}
	in, ok := s.cfg.Inputs[q.Input]
	if !ok || !slices.Contains(in.Profiles, q.Profile) || iam != (in.Kind != "plan") {
		return Evaluation{}, forbidden
	}
	select {
	case s.busy <- struct{}{}:
		defer func() { <-s.busy }()
	default:
		return Evaluation{}, unavailable
	}
	raw, e := read(filepath.Join(s.cfg.InputRoot, in.Path), maxInput)
	if e != nil {
		return Evaluation{}, e
	}
	a := s.profiles[q.Profile]
	dir, e := os.MkdirTemp(s.dir, "check-*")
	if e != nil {
		return Evaluation{}, unavailable
	}
	defer os.RemoveAll(dir)
	for name, b := range a.files {
		f := filepath.Join(dir, "bundle", name)
		if os.MkdirAll(filepath.Dir(f), 0700) != nil || os.WriteFile(f, b, 0600) != nil {
			return Evaluation{}, unavailable
		}
	}
	// A stable, non-secret URI preserves IAM line numbers and finding IDs.
	// It is relative to the isolated input root, independent of the policy files.
	cwd := filepath.Join(dir, "review")
	filename := filepath.Join(cwd, in.Path)
	if os.MkdirAll(filepath.Dir(filename), 0700) != nil || os.WriteFile(filename, raw, 0600) != nil {
		return Evaluation{}, unavailable
	}
	args := []string{"evaluate", "--plan", in.Path}
	if iam {
		args = []string{"evaluate-iam", "--policy", in.Path, "--kind", in.Kind}
	}
	args = append(args, "--format", "json", "--profile", a.Profile, "--config", "../bundle/policy.yaml")
	if a.Advisory {
		args = append(args, "--decision-policy", "../bundle/decision.yaml")
	}
	if a.Deployment {
		args = append(args, "--deploy-policy", "../bundle/deploy.policy", "--deploy-context", "../bundle/context.json")
	}
	var source *sourceSnapshot
	if in.SourceMap != nil {
		if !s.cap.SourceMap {
			return Evaluation{}, unsupported
		}
		source, e = prepareSource(s.cfg.InputRoot, *in.SourceMap, raw)
		if e != nil {
			return Evaluation{}, e
		}
		// Pass immutable private snapshots, never the original enrollment path.
		if e := source.stage(dir); e != nil {
			return Evaluation{}, e
		}
		args = append(args, "--source-map", filepath.Join(dir, "source-map.json"), "--source-root", filepath.Join(dir, "source"))
	}
	artifact := filepath.Join(dir, "gate.sarif")
	if s.cap.SARIF {
		args = append(args, "--sarif", artifact)
	}
	out, _, exit, e := s.command(ctx, cwd, args...)
	if e != nil {
		return technical(exit, "ExecutionUnavailable"), nil
	}
	if exit != 0 {
		return technical(exit, "GateEvaluationFailed"), nil
	}
	var rep report
	if json.Unmarshal(out, &rep) != nil {
		return technical(exit, "InvalidReport"), nil
	}
	result, items, e := projectWithSource(rep, a, in, raw, source)
	if e != nil {
		return technical(exit, "IncompatibleReport"), nil
	}
	var sarif []byte
	if s.cap.SARIF {
		b, e := read(artifact, maxReport)
		if e == nil {
			sarif, e = safeSARIF(b, result, items)
		}
		if e != nil {
			return technical(exit, "InvalidSidecar"), nil
		}
	}
	result.ExitCode = &exit
	result.Export = sarif != nil
	result.ReviewID = s.store(items, sarif)
	return result, nil
}

type review struct {
	items   []Finding
	sarif   []byte
	expires time.Time
}

func (s *Service) store(items []Finding, sarif []byte) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expire()
	if len(s.reviews) >= 8 {
		var first string
		for id, r := range s.reviews {
			if first == "" || r.expires.Before(s.reviews[first].expires) {
				first = id
			}
		}
		delete(s.reviews, first)
	}
	id := randomID()
	s.reviews[id] = &review{items, sarif, time.Now().Add(5 * time.Minute)}
	return id
}
func (s *Service) expire() {
	for id, r := range s.reviews {
		if !time.Now().Before(r.expires) {
			delete(s.reviews, id)
		}
	}
}

type ReviewInput struct {
	ID string `json:"reviewId"`
}
type Artifact struct {
	Name    string `json:"name"`
	Digest  string `json:"digest"`
	Version string `json:"version"`
}

func (s *Service) exportSARIF(_ context.Context, q ReviewInput) (Artifact, error) {
	if s.export == nil {
		return Artifact{}, unsupported
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expire()
	r, ok := s.reviews[q.ID]
	if !ok {
		return Artifact{}, stale
	}
	if len(r.sarif) == 0 {
		return Artifact{}, stale
	}
	name := fmt.Sprintf("review-%s.sarif", q.ID)
	fd, e := unix.Openat(int(s.export.Fd()), name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0600)
	if e != nil {
		return Artifact{}, stale
	}
	f := os.NewFile(uintptr(fd), "sarif")
	_, e = f.Write(r.sarif)
	closeErr := f.Close()
	if e != nil || closeErr != nil {
		unix.Unlinkat(int(s.export.Fd()), name, 0)
		return Artifact{}, unavailable
	}
	return Artifact{name, digest(r.sarif), "2.1.0"}, nil
}
