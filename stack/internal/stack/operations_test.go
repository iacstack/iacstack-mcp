package stack

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestOverrides(t *testing.T) {
	g := Grant{Overrides: map[string][]string{"id": {"local-a", "xlocal-b", "local-long", "local-c", "local-A", "local-z"}, "workflow": {"local-a"}}}
	rule := Object{"enum": []any{"local-a", "local-long", "local-c", "xlocal-b", "local-A"}, "pattern": "local-[a-z]+", "maxLength": int64(8)}
	spec := Object{"inputs": Object{"id": "x", "workflow": "x"}, "allowedOverrides": Object{"id": rule, "workflow": rule}}
	for _, v := range []string{"local-a", "local-b", "local-z", "local-A", "xlocal-b", "local-long", "local-\n", "https://host", "../escape"} {
		e := validateOverrides(spec, g, map[string]string{"id": v})
		if (e == nil) != (v == "local-a") {
			t.Fatal(v, e)
		}
	}
	if validateOverrides(spec, g, map[string]string{"workflow": "local-a"}) == nil {
		t.Fatal("protected key")
	}
	rule["pattern"] = "["
	if validateOverrides(spec, g, map[string]string{"id": "local-a"}) != Invalid {
		t.Fatal("bad RE2")
	}
}
func TestConsentAndDelivery(t *testing.T) {
	var deny, changed, exists, other atomic.Bool
	var writes, patches atomic.Int32
	s, _ := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		out := json.NewEncoder(w)
		run := Object{"apiVersion": contract, "kind": "IaCStackRunRequest", "metadata": Object{"name": "event", "uid": "event-uid", "namespace": "team"}, "spec": Object{"stackRef": Object{"name": "n", "uid": "id-n", "generation": 2}}}
		if other.Load() {
			obj(run, "spec")["runtimeOverrides"] = Object{"new": "different"}
		}
		switch filepath.Base(r.URL.Path) {
		case "v1alpha1":
			out.Encode(Object{"groupVersion": contract, "resources": []Object{
				{"name": stacks.Resource, "kind": kinds[stacks], "namespaced": true, "verbs": []string{"get"}},
				{"name": runs.Resource, "kind": kinds[runs], "namespaced": true, "verbs": []string{"get", "create"}},
				{"name": slots.Resource, "kind": kinds[slots], "namespaced": true, "verbs": []string{"get", "patch"}},
			}})
		case "selfsubjectreviews":
			out.Encode(Object{"kind": "SelfSubjectReview", "apiVersion": "authentication.k8s.io/v1", "status": Object{"userInfo": Object{"uid": "actor", "username": "user"}}})
		case "selfsubjectaccessreviews":
			out.Encode(Object{"kind": "SelfSubjectAccessReview", "apiVersion": "authorization.k8s.io/v1", "status": Object{"allowed": !deny.Load()}})
		case "event":
			if exists.Load() {
				out.Encode(run)
			} else {
				http.NotFound(w, r)
			}
		case "iacstackrunrequests":
			writes.Add(1)
			if r.URL.Query().Get("fieldValidation") != "Strict" || r.Method != "POST" {
				t.Error("missing strict POST")
			}
			var b Object
			json.NewDecoder(r.Body).Decode(&b)
			if len(b) != 4 || len(obj(b, "metadata")) != 2 || len(obj(b, "spec")) != 1 || obj(obj(b, "spec"), "stackRef")["revisionAnnotation"] != "" {
				t.Error("unexpected create")
			}
			exists.Store(true)
			http.Error(w, "sensitive raw API error", 500)
		case "n":
			if strings.Contains(r.URL.Path, "reconcilerequests") {
				seq := 0
				if r.Method == "PATCH" {
					patches.Add(1)
					var ops []Object
					json.NewDecoder(r.Body).Decode(&ops)
					if len(ops) != 5 || ops[0]["value"] != "slot" || ops[1]["value"] != "100" || ops[2]["value"] != "id-n" || ops[3]["value"] != float64(0) || ops[4]["op"] != "replace" || ops[4]["path"] != "/spec/sequence" || ops[4]["value"] != float64(1) {
						t.Error("missing CAS")
					}
					seq = 1
				}
				out.Encode(Object{"kind": "IaCStackReconcileRequest", "apiVersion": contract, "metadata": Object{"name": "n", "namespace": "team", "uid": "slot", "resourceVersion": "100"}, "spec": Object{"sequence": seq, "stackUID": "id-n"}})
				return
			}
			if r.Method != "GET" {
				t.Error("IaCStack mutation")
			}
			o := stackObject("n")
			obj(o, "spec")["reconciliation"] = Object{"mode": "OnDemand"}
			if changed.Load() {
				meta(o)["annotations"] = Object{"iacstack.io/revision": "new"}
			}
			out.Encode(o)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			http.NotFound(w, r)
		}
	})
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	bytes, _ := x509.MarshalPKIXPublicKey(pub)
	s.Operations = &Operations{Reviewer: base64.StdEncoding.EncodeToString(bytes), Client: "test", ClientVersion: "1", Username: "user", UserUID: "actor", Ledger: t.TempDir(), Targets: map[string]Grant{"n": {Generation: 2, UID: "id-n", Run: true, Reconcile: true, Impact: "test only"}}}
	ctx := t.Context()
	if _, e := s.prepare(ctx, Proposal{Kind: "run", Stack: "outside", RequestName: "event"}); e != Forbidden {
		t.Fatal(e)
	}
	p := Proposal{Kind: "run", Stack: "n", RequestName: "event"}
	sign := func(p Proposal) Confirmation {
		t.Helper()
		v, e := s.prepare(ctx, p)
		if e != nil {
			t.Fatal(e)
		}
		b, e := base64.RawURLEncoding.DecodeString(v.Ticket)
		if e != nil {
			t.Fatal(e)
		}
		return Confirmation{v.Summary.Nonce, base64.StdEncoding.EncodeToString(ed25519.Sign(priv, b))}
	}
	send := s.submit("run")
	q := sign(p)
	if _, e := send(ctx, Confirmation{q.Nonce, "agent-says-yes"}); e != Forbidden {
		t.Fatal(e)
	}
	if _, e := s.submit("reconcile")(ctx, q); e != Forbidden {
		t.Fatal(e)
	}
	s.pending.items[q.Nonce].review.Proposal.RequestName = "tampered"
	if _, e := send(ctx, q); e != Forbidden {
		t.Fatal("signature not bound")
	}
	q = sign(p)
	s.pending.items[q.Nonce].review.Expires = time.Now().Unix()
	if _, e := send(ctx, q); e != Conflict {
		t.Fatal("expired")
	}
	q = sign(p)
	changed.Store(true)
	if _, e := send(ctx, q); e != Conflict {
		t.Fatal("stale revision")
	}
	changed.Store(false)
	q = sign(p)
	deny.Store(true)
	if _, e := send(ctx, q); e != Forbidden {
		t.Fatal("revocation ignored")
	}
	deny.Store(false)
	if writes.Load() != 0 {
		t.Fatal("write before consent")
	}
	q = sign(p)
	d, e := send(ctx, q)
	if e != nil || d.State != "ObservedAfterError" || d.Ref.UID != "event-uid" {
		t.Fatal(d, e)
	}
	if _, e := send(ctx, q); e != Conflict {
		t.Fatal("replay")
	}
	other.Store(true)
	if _, e := send(ctx, sign(p)); e != Conflict {
		t.Fatal("mismatched name collision")
	}
	exists.Store(false)
	if _, e := send(ctx, sign(p)); e != UnknownDelivery || writes.Load() != 1 {
		t.Fatal("duplicate after retention")
	}
	zero := int64(0)
	q = sign(Proposal{Kind: "reconcile", Stack: "n", SlotUID: "slot", Previous: &zero})
	if d, e := s.submit("reconcile")(ctx, q); e != nil || d.Ref.Sequence != 1 || patches.Load() != 1 {
		t.Fatal(d, e)
	}
}
