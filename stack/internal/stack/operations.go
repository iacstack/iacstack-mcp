package stack

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
)

type Proposal struct {
	Kind         string `json:"kind" jsonschema:"run, check, reconcile or retry"`
	ExecutionUID string `json:"executionUID,omitempty" jsonschema:"Required only for retry. Pin the failed execution UID."`
	Stack        string `json:"stack"`
	RequestName  string `json:"requestName,omitempty" jsonschema:"Stable event name required for run or check"`
	Overrides    Object `json:"overrides,omitempty"`
	SlotUID      string `json:"slotUID,omitempty" jsonschema:"Current slot UID for reconcile"`
	Previous     *int64 `json:"previousSequence,omitempty" jsonschema:"Observed slot sequence for reconcile"`
}
type Review struct {
	Profile         *NativeProfile `json:"profile,omitempty"`
	Check           Object         `json:"checkSpec,omitempty"`
	Retry           *RetryAttempt  `json:"retry,omitempty"`
	Contract        string         `json:"contract"`
	Nonce           string         `json:"nonce"`
	Expires         int64          `json:"expiresUnix"`
	Cluster         string         `json:"cluster"`
	Context         string         `json:"context"`
	Namespace       string         `json:"namespace"`
	Client          string         `json:"client"`
	Principal       string         `json:"principal"`
	PrincipalUID    string         `json:"principalUID"`
	Target          Identity       `json:"target"`
	ResourceVersion string         `json:"resourceVersion"`
	Proposal        Proposal       `json:"operation"`
	SlotVersion     string         `json:"slotVersion,omitempty"`
	ExistingUID     string         `json:"existingUID,omitempty"`
	Next            int64          `json:"nextSequence,omitempty"`
	Impact          string         `json:"impact"`
}
type Prepared struct {
	Summary Review `json:"summary"`
	Ticket  string `json:"ticket"`
}
type Confirmation struct {
	Nonce     string `json:"nonce"`
	Signature string `json:"signature" jsonschema:"Detached signature from the trusted reviewer"`
}
type Delivery struct {
	Ref   OperationInput `json:"reference"`
	State string         `json:"submission"`
}
type pending struct {
	review Review
	used   bool
}
type approvals struct {
	mu    sync.Mutex
	items map[string]*pending
}

func (r Review) Bytes() []byte { v, _ := json.Marshal(r); return v }
func (s *Service) snapshot(ctx context.Context, p Proposal) (Review, error) {
	var r Review
	c := s.Operations
	if c == nil {
		return r, Forbidden
	}
	grant, ok := c.Targets[p.Stack]
	if !ok {
		return r, Forbidden
	}
	if p.Kind != "retry" && p.ExecutionUID != "" {
		return r, Invalid
	}
	switch p.Kind {
	case "check":
		if !grant.Check || !grant.Native.valid() {
			return r, Forbidden
		}
		if !nsValid(p.RequestName) || p.Previous != nil || p.SlotUID != "" || p.Overrides != nil {
			return r, Invalid
		}
	case "retry":
		if !s.retryPinned() {
			return r, Unsupported
		}
		if !grant.Retry {
			return r, Forbidden
		}
		if !opaque(p.ExecutionUID) || p.Overrides != nil || p.Previous != nil || p.SlotUID != "" || p.RequestName != "" {
			return r, Invalid
		}
	case "run":
		if !grant.Run {
			return r, Forbidden
		}
		if !nsValid(p.RequestName) || p.Previous != nil || p.SlotUID != "" {
			return r, Invalid
		}
	case "reconcile":
		if !grant.Reconcile {
			return r, Forbidden
		}
		if p.RequestName != "" || len(p.Overrides) != 0 || !opaque(p.SlotUID) || p.Previous == nil || *p.Previous < 0 || *p.Previous >= math.MaxInt64 {
			return r, Invalid
		}
	default:
		return r, Unsupported
	}
	resources, e := s.discovery(ctx)
	if e != nil {
		return r, e
	}
	if p.Kind == "check" && resources[checks.Resource] != "Served" || resources[stacks.Resource] != "Served" || p.Kind == "run" && resources[runs.Resource] != "Served" || p.Kind == "reconcile" && resources[slots.Resource] != "Served" {
		return r, Unsupported
	}
	if p.Kind == "retry" && !s.retrySupported(resources) {
		return r, Unsupported
	}
	if e := s.authorize(ctx, p); e != nil {
		return r, e
	}
	if p.Kind == "reconcile" {
		slot, e := s.get(ctx, slots, p.Stack)
		if e != nil {
			return r, e
		}
		seq, ok := obj(slot, "spec")["sequence"].(int64)
		if !ok || seq != *p.Previous || uid(slot) != p.SlotUID || str(obj(slot, "spec"), "stackUID") != grant.UID || meta(slot)["deletionTimestamp"] != nil {
			return r, Conflict
		}
		r.Next = seq + 1
		r.SlotVersion = str(meta(slot), "resourceVersion")
		if !opaque(r.SlotVersion) {
			return r, Conflict
		}
	} else if p.Kind == "run" || p.Kind == "check" {
		resource := runs
		if p.Kind == "check" {
			resource = checks
		}
		// Also enforces named GET permission. Existing records are compared
		// against the full frozen spec at delivery, including on AlreadyExists.
		if old, e := s.get(ctx, resource, p.RequestName); e != nil && e != Missing {
			return r, e
		} else if e == nil {
			r.ExistingUID = uid(old)
		}
	}
	o, e := s.get(ctx, stacks, p.Stack)
	if e != nil {
		return r, e
	}
	spec := obj(o, "spec")
	r.Target = identity(o)
	r.ResourceVersion = str(meta(o), "resourceVersion")
	if !opaque(r.ResourceVersion) || r.Target.UID != grant.UID || r.Target.Generation != grant.Generation || str(obj(meta(o), "annotations"), "iacstack.io/revision") != grant.Revision || meta(o)["deletionTimestamp"] != nil {
		return r, Conflict
	}
	if spec["suspend"] == true || obj(spec, "lifecycle")["destroy"] == true {
		return r, Forbidden
	}
	mode := str(obj(spec, "reconciliation"), "mode")
	if mode != "" && mode != "Continuous" && mode != "OnDemand" {
		return r, Unsupported
	}
	if p.Kind == "run" {
		if mode != "OnDemand" && (grant.Native == nil || !grant.Native.Continuous) {
			return r, Unsupported
		}
		if e := validateRun(spec, grant, p.Overrides); e != nil {
			return r, e
		}
	}
	r.Cluster, r.Context, r.Namespace = s.Cluster, s.Context, s.Namespace
	r.Contract = "iacstack-mcp/consent/v1"
	if (p.Kind == "run" || p.Kind == "check") && grant.Native != nil {
		caps := obj(obj(o, "status"), "capabilities")
		if s.ControllerVersion == release085 && (caps["claimProtocol"] != "ControllerClaimV1" || observedCapabilities(o) == nil) {
			return r, Unsupported
		}
		if !grant.Native.valid() || caps["version"] != "v1" || caps["engine"] != grant.Native.Engine || caps["integrationHash"] != grant.Native.Integration || num(caps, "generation") != grant.Generation || !pinPattern.MatchString(str(caps, "intentHash")) || !valid(str(caps, "alias")) {
			return r, Unsupported
		}
		r.Profile, r.Contract = grant.Native, consentV2
		if p.Kind == "check" {
			if mode == "OnDemand" || caps["check"] != true || !pinPattern.MatchString(str(caps, "resolutionHash")) {
				return r, Unsupported
			}
			r.Check = runSpec(r)
			r.Check["operation"] = "Check"
			for _, k := range []string{"alias", "intentHash", "integrationHash", "resolutionHash"} {
				r.Check[k] = caps[k]
			}
		}
	}
	r.Principal, r.PrincipalUID = c.Username, c.UserUID
	r.Client = c.Client + "@" + c.ClientVersion
	r.Proposal = p
	r.Impact = grant.Impact
	if p.Kind == "retry" {
		r.Retry, e = s.failedAttempt(o, p.ExecutionUID)
		if e != nil {
			return Review{}, e
		}
		old, err := s.get(ctx, retries, r.Retry.requestName())
		if err == nil {
			if !retryMatches(old, r) {
				return Review{}, Conflict
			}
			r.ExistingUID = uid(old)
		} else if err != Missing {
			return Review{}, err
		}
	}
	return r, nil
}
func (s *Service) prepare(ctx context.Context, p Proposal) (Prepared, error) {
	r, e := s.snapshot(ctx, p)
	if e != nil {
		return Prepared{}, e
	}
	if !r.ValidContract() {
		return Prepared{}, Invalid
	}
	r.Nonce = rand.Text()
	r.Expires = time.Now().Add(2 * time.Minute).Unix()
	a := &s.pending
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.items == nil {
		a.items = map[string]*pending{}
	}
	for k, v := range a.items {
		if v.review.Expires <= time.Now().Unix() {
			delete(a.items, k)
		}
	}
	if len(a.items) >= 32 {
		return Prepared{}, Unavailable
	}
	a.items[r.Nonce] = &pending{review: r}
	return Prepared{r, base64.RawURLEncoding.EncodeToString(r.Bytes())}, nil
}
func (s *Service) take(kind string, q Confirmation) (Review, error) {
	a := &s.pending
	a.mu.Lock()
	defer a.mu.Unlock()
	item := a.items[q.Nonce]
	if item == nil || item.used || item.review.Expires <= time.Now().Unix() {
		return Review{}, Conflict
	}
	sig, e := base64.StdEncoding.Strict().DecodeString(q.Signature)
	if e != nil || item.review.Proposal.Kind != kind || !ed25519.Verify(s.Operations.key(), item.review.Bytes(), sig) {
		return Review{}, Forbidden
	}
	item.used = true
	return item.review, nil
}
func (s *Service) submit(kind string) endpoint[Confirmation, Delivery] {
	return func(ctx context.Context, q Confirmation) (Delivery, error) {
		r, e := s.take(kind, q)
		if e != nil {
			return Delivery{}, e
		}
		now, e := s.snapshot(ctx, r.Proposal)
		if e != nil {
			return Delivery{}, e
		}
		now.Nonce, now.Expires = r.Nonce, r.Expires
		if !reflect.DeepEqual(now, r) || time.Now().Unix() >= r.Expires {
			return Delivery{}, Conflict
		}
		switch kind {
		case "run", "retry", "check":
			return s.createImmutable(ctx, r)
		case "reconcile":
			return s.increment(ctx, r)
		default:
			return Delivery{}, Unsupported
		}
	}
}
func runSpec(r Review) Object {
	t := r.Target
	ref := Object{"name": t.Name, "uid": t.UID, "generation": t.Generation, "revisionAnnotation": t.Revision}
	spec := Object{"stackRef": ref}
	if len(r.Proposal.Overrides) > 0 {
		v := Object{}
		for k, value := range r.Proposal.Overrides {
			v[k] = value
		}
		spec["runtimeOverrides"] = v
	}
	return spec
}
func match(o Object, r Review) bool {
	if meta(o)["deletionTimestamp"] != nil {
		return false
	}
	spec := obj(o, "spec")
	ref := obj(spec, "stackRef")
	// Empty annotation and absent annotation have the same wire meaning.
	if ref != nil && ref["revisionAnnotation"] == nil {
		ref["revisionAnnotation"] = ""
	}
	if v := obj(spec, "runtimeOverrides"); v != nil && len(v) == 0 {
		delete(spec, "runtimeOverrides")
	}
	if r.Profile != nil {
		return sameJSON(spec, runSpec(r))
	}
	return reflect.DeepEqual(spec, runSpec(r))
}

// A durable tombstone prevents a reused event name from becoming a fresh
// operation after Kubernetes retention cleanup or ambiguous delivery.
func (s *Service) reserve(name string) error {
	key := sha256.Sum256([]byte(s.Cluster + "/" + s.Namespace + "/" + name))
	f, e := os.OpenFile(filepath.Join(s.Operations.Ledger, hex.EncodeToString(key[:])), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if os.IsExist(e) {
		return UnknownDelivery
	}
	if e != nil {
		return Unavailable
	}
	if f.Close() != nil {
		return Unavailable
	}
	return nil
}
func (s *Service) createImmutable(ctx context.Context, r Review) (Delivery, error) {
	n, resource, spec, matches := r.Proposal.RequestName, runs, runSpec(r), match
	ledgerKey := n
	if r.Proposal.Kind == "check" {
		resource, spec, ledgerKey = checks, r.Check, "check/"+n
		matches = func(o Object, r Review) bool {
			return meta(o)["deletionTimestamp"] == nil && sameJSON(obj(o, "spec"), r.Check)
		}
	}
	if r.Proposal.Kind == "retry" {
		n, resource, spec, matches = r.Retry.requestName(), retries, retrySpec(r), retryMatches
		ledgerKey = "retry/" + n
	}
	done := func(o Object, state string) (Delivery, error) {
		if check(&unstructured.Unstructured{Object: o}, resource, s.Namespace, n) != nil || !matches(o, r) {
			return Delivery{}, Conflict
		}
		return Delivery{OperationInput{r.Proposal.Kind, n, uid(o), 0}, state}, nil
	}
	old, e := s.get(ctx, resource, n)
	if e == nil {
		if r.ExistingUID != "" && uid(old) != r.ExistingUID {
			return Delivery{}, Conflict
		}
		return done(old, "Existing")
	}
	if e != Missing {
		return Delivery{}, e
	}
	if r.ExistingUID != "" {
		return Delivery{}, Conflict
	}
	if e := s.reserve(ledgerKey); e != nil {
		return Delivery{}, e
	}
	if time.Now().Unix() >= r.Expires {
		return Delivery{}, Conflict
	}
	body := Object{"apiVersion": contract, "kind": kinds[resource], "metadata": Object{"name": n, "namespace": s.Namespace}, "spec": spec}
	o, e := s.api.Resource(resource).Namespace(s.Namespace).Create(ctx, &unstructured.Unstructured{Object: body}, metav1.CreateOptions{FieldValidation: "Strict"})
	if e == nil {
		return done(o.Object, "Submitted")
	}
	switch classify(e) {
	case Forbidden, Invalid:
		return Delivery{}, classify(e)
	case Missing:
		return Delivery{}, Unsupported
	}
	if existing, e := s.get(ctx, resource, n); e == nil {
		return done(existing, "ObservedAfterError")
	}
	return Delivery{}, UnknownDelivery
}
func (s *Service) increment(ctx context.Context, r Review) (Delivery, error) {
	p := r.Proposal
	var ops []Object
	for _, v := range []struct {
		path  string
		value any
	}{{"/metadata/uid", p.SlotUID}, {"/metadata/resourceVersion", r.SlotVersion}, {"/spec/stackUID", r.Target.UID}, {"/spec/sequence", *p.Previous}} {
		ops = append(ops, Object{"op": "test", "path": v.path, "value": v.value})
	}
	ops = append(ops, Object{"op": "replace", "path": "/spec/sequence", "value": r.Next})
	raw, _ := json.Marshal(ops)
	o, e := s.api.Resource(slots).Namespace(s.Namespace).Patch(ctx, p.Stack, types.JSONPatchType, raw, metav1.PatchOptions{FieldValidation: "Strict"})
	if e != nil {
		switch classify(e) {
		case Forbidden:
			return Delivery{}, Forbidden
		case Invalid, Conflict, Missing:
			return Delivery{}, Conflict
		}
		// A competing writer might have advanced the same sequence.
		return Delivery{}, UnknownDelivery
	}
	if check(o, slots, s.Namespace, p.Stack) != nil || string(o.GetUID()) != p.SlotUID || num(obj(o.Object, "spec"), "sequence") != r.Next || str(obj(o.Object, "spec"), "stackUID") != r.Target.UID {
		return Delivery{}, UnknownDelivery
	}
	return Delivery{OperationInput{"reconcile", p.Stack, p.SlotUID, r.Next}, "Submitted"}, nil
}
