// Package gate adapts the public Policy Gate schema 1 CLI to local MCP.
package gate

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/sys/unix"
	"gopkg.in/yaml.v3"
)

const (
	Contract        = "726ca866471a3e96a9ed761049dcb647236ac850"
	ReleaseContract = "8f089017af714b4181af9b10e01b05e517fa3ba3"
	// Exact opt-in development candidate. This is not a public release.
	SourceCandidateContract = "23f70942a70ddffe8d48e02349fe9e92c943894d"
	releaseDigest           = "sha256:459d3e3cd6030c8a0128a9340ce07e3ff7049c8dea3a9f1bbd92361c1ff7ebe2"
	maxInput                = 8 << 20
	maxReport               = 4 << 20
)

var (
	invalid        = errors.New("InvalidInput")
	forbidden      = errors.New("Forbidden")
	unavailable    = errors.New("Unavailable")
	unsupported    = errors.New("Unsupported")
	stale          = errors.New("Stale/Conflict")
	alias          = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_.-]{0,63}$`)
	digestPattern  = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)
	filePattern    = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_./-]{0,191}$`)
	versionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
	addrPattern    = regexp.MustCompile(`^[A-Za-z_][a-zA-Z0-9_.-]{0,174}(\[[0-9]{1,6}\])?$`)
)

type Config struct {
	Contract     string             `json:"contract"`
	Binary       string             `json:"binary"`
	BinaryDigest string             `json:"binaryDigest"`
	PolicyRoot   string             `json:"policyRoot"`
	InputRoot    string             `json:"inputRoot"`
	ExportRoot   string             `json:"exportRoot,omitempty"`
	Profiles     map[string]Profile `json:"profiles"`
	Inputs       map[string]Input   `json:"inputs"`
}
type Input struct {
	Path            string            `json:"path"`
	Kind            string            `json:"kind"`
	Profiles        []string          `json:"profiles"`
	PublicAddresses []string          `json:"publicAddresses,omitempty"`
	SourceMap       *SourceEnrollment `json:"sourceMap,omitempty"`
}
type Pin struct {
	Path   string `json:"path"`
	Digest string `json:"digest"`
}
type Profile struct {
	Config        string            `json:"config"`
	Profile       string            `json:"profile"`
	ContentDigest string            `json:"contentDigest"`
	Packs         map[string]string `json:"packs,omitempty"`
	Advisory      *Pin              `json:"advisory,omitempty"`
	DeployPolicy  *Pin              `json:"deployPolicy,omitempty"`
	DeployContext *Pin              `json:"deployContext,omitempty"`
}
type Rule struct {
	ID          string `json:"id"`
	Severity    string `json:"severity"`
	Pack        string `json:"pack,omitempty"`
	Description string `json:"description,omitempty"`
	Remediation string `json:"remediation,omitempty"`
}
type Catalog struct {
	ID            string            `json:"id"`
	Profile       string            `json:"profile"`
	ContentDigest string            `json:"contentDigest"`
	Packs         map[string]string `json:"packs,omitempty"`
	Rules         []Rule            `json:"rules"`
	IAMOnly       bool              `json:"iamOnly"`
	Deployment    bool              `json:"deployment"`
	Advisory      bool              `json:"advisory"`
}
type enrollment struct {
	Catalog
	profile Profile
	files   map[string][]byte
	rules   map[string]Rule
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}
func relative(s string) bool {
	return filePattern.MatchString(s) && filepath.IsLocal(s) && s == filepath.Clean(s) && !strings.Contains(s, "..")
}
func absolute(s string) bool { return filepath.IsAbs(s) && s != "/" && s == filepath.Clean(s) }

// Open the whole path in one syscall. Reject symlinks in any component,
// including proc magic links. O_NONBLOCK avoids a FIFO stalling a session.
func openPath(name string, flags int) (*os.File, error) {
	if !absolute(name) {
		return nil, invalid
	}
	fd, e := unix.Openat2(unix.AT_FDCWD, name, &unix.OpenHow{Flags: uint64(flags | unix.O_CLOEXEC | unix.O_NONBLOCK), Resolve: unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_NO_MAGICLINKS})
	if e != nil {
		return nil, unavailable
	}
	return os.NewFile(uintptr(fd), "private"), nil
}
func read(name string, limit int64) ([]byte, error) {
	f, e := openPath(name, unix.O_RDONLY)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Size() > limit {
		return nil, invalid
	}
	b, e := io.ReadAll(io.LimitReader(f, limit+1))
	if e != nil || len(b) == 0 || int64(len(b)) > limit {
		return nil, invalid
	}
	return b, nil
}
func Load(name string) (Config, error) {
	var c Config
	b, e := read(name, 64<<10)
	if e != nil {
		return c, e
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(&c) != nil || d.Decode(new(any)) != io.EOF {
		return Config{}, invalid
	}
	return c, nil
}

func (c Config) validate() error {
	if !absolute(c.PolicyRoot) || !absolute(c.InputRoot) || !absolute(c.Binary) || !digestPattern.MatchString(c.BinaryDigest) || len(c.Profiles) == 0 || len(c.Profiles) > 16 || len(c.Inputs) == 0 || len(c.Inputs) > 128 {
		return invalid
	}
	if c.ExportRoot != "" && !absolute(c.ExportRoot) {
		return invalid
	}
	for id, p := range c.Profiles {
		if !alias.MatchString(id) || !alias.MatchString(p.Profile) || !relative(p.Config) || !digestPattern.MatchString(p.ContentDigest) || (p.DeployPolicy == nil) != (p.DeployContext == nil) {
			return invalid
		}
		for _, v := range []*Pin{p.DeployPolicy, p.DeployContext, p.Advisory} {
			if v != nil && (!relative(v.Path) || !digestPattern.MatchString(v.Digest)) {
				return invalid
			}
		}
		for pack, v := range p.Packs {
			if !alias.MatchString(pack) || !versionPattern.MatchString(v) {
				return invalid
			}
		}
	}
	for id, in := range c.Inputs {
		if !alias.MatchString(id) || !relative(in.Path) || !strings.HasSuffix(in.Path, ".json") || !slices.Contains([]string{"plan", "identity", "resource", "trust"}, in.Kind) || len(in.Profiles) == 0 || len(in.PublicAddresses) > 128 {
			return invalid
		}
		if in.SourceMap != nil && (in.Kind != "plan" || !in.SourceMap.valid()) {
			return invalid
		}
		for _, n := range in.Profiles {
			p, ok := c.Profiles[n]
			if !ok || in.Kind != "plan" && p.DeployPolicy != nil {
				return invalid
			}
		}
		for _, a := range in.PublicAddresses {
			if !addrPattern.MatchString(a) {
				return invalid
			}
		}
	}
	return nil
}

// Read only the public catalog metadata and selected files. Rego, parameters,
// applicability, recommendations and decisions belong exclusively to the CLI.
type metadata struct {
	Version  string            `yaml:"schema_version"`
	Packs    map[string]string `yaml:"packs"`
	Support  []string          `yaml:"support_files"`
	Policies map[string]struct {
		File        string `yaml:"file"`
		Pack        string `yaml:"pack"`
		Severity    string `yaml:"severity"`
		Adapter     string `yaml:"adapter"`
		Remediation string `yaml:"remediation"`
	} `yaml:"policies"`
	Modules  map[string][]string `yaml:"modules"`
	Profiles map[string]struct {
		Rules   []string `yaml:"include_rules"`
		Modules []string `yaml:"include_modules"`
	} `yaml:"profiles"`
}

func enroll(root, id string, p Profile) (*enrollment, error) {
	data, e := read(filepath.Join(root, p.Config), 256<<10)
	if e != nil {
		return nil, e
	}
	var m metadata
	d := yaml.NewDecoder(bytes.NewReader(data))
	if d.Decode(&m) != nil || d.Decode(new(any)) != io.EOF || m.Version != "1" {
		return nil, unsupported
	}
	profile, ok := m.Profiles[p.Profile]
	if !ok {
		return nil, invalid
	}
	ids := slices.Clone(profile.Rules)
	for _, mod := range profile.Modules {
		group, ok := m.Modules[mod]
		if !ok {
			return nil, invalid
		}
		ids = append(ids, group...)
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	if len(ids) == 0 || len(ids) > 128 {
		return nil, invalid
	}
	a := &enrollment{Catalog: Catalog{ID: id, Profile: p.Profile, ContentDigest: p.ContentDigest, Packs: p.Packs, IAMOnly: true, Deployment: p.DeployPolicy != nil, Advisory: p.Advisory != nil}, profile: p, files: map[string][]byte{"policy.yaml": data}, rules: map[string]Rule{}}
	files := slices.Clone(m.Support)
	used := map[string]string{}
	for _, name := range ids {
		x, ok := m.Policies[name]
		if !ok || !alias.MatchString(name) || !slices.Contains(levels, x.Severity) {
			return nil, invalid
		}
		if x.Pack != "" {
			if p.Packs[x.Pack] == "" || p.Packs[x.Pack] != m.Packs[x.Pack] {
				return nil, forbidden
			}
			used[x.Pack] = p.Packs[x.Pack]
		}
		if x.Adapter != "aws-iam" {
			a.IAMOnly = false
		}
		rule := Rule{name, x.Severity, x.Pack, explanations[name], safeHint(name, x.Remediation)}
		a.rules[name] = rule
		a.Rules = append(a.Rules, rule)
		files = append(files, x.File)
	}
	if len(used) != len(p.Packs) {
		return nil, forbidden
	}
	slices.Sort(files)
	// Schema 1 content identity includes the original bytes, sorted relative
	// module paths and support files. Verify before invoking an interpreter.
	h := sha256.New()
	fmt.Fprintln(h, digest(data))
	total := len(data)
	for _, path := range slices.Compact(files) {
		if !relative(path) || !strings.HasSuffix(path, ".rego") {
			return nil, invalid
		}
		b, e := read(filepath.Join(root, filepath.Dir(p.Config), path), 1<<20)
		if e != nil {
			return nil, e
		}
		total += len(b)
		if total > 4<<20 {
			return nil, invalid
		}
		fmt.Fprintf(h, "%q %s\n", path, digest(b))
		a.files[path] = b
	}
	if fmt.Sprintf("sha256:%x", h.Sum(nil)) != p.ContentDigest {
		return nil, stale
	}
	for name, pin := range map[string]*Pin{"decision.yaml": p.Advisory, "deploy.policy": p.DeployPolicy, "context.json": p.DeployContext} {
		if pin == nil {
			continue
		}
		raw, e := read(filepath.Join(root, pin.Path), 1<<20)
		if e != nil {
			return nil, e
		}
		if digest(raw) != pin.Digest {
			return nil, stale
		}
		a.files[name] = raw
	}
	return a, nil
}
