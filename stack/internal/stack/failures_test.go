package stack

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestClosureNeedsEvidence(t *testing.T) {
	var finished atomic.Bool
	s, _ := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		o := stackObject("event")
		o["kind"] = "IaCStackRunRequest"
		o["spec"] = Object{"stackRef": Object{"name": "n", "uid": "stack", "generation": 1}}
		o["status"] = Object{"observedGeneration": 2, "phase": "Blocked", "sequence": 5}
		if finished.Load() {
			obj(o, "status")["finishedAt"] = "2026-01-01T00:00:01Z"
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(o)
	})
	for _, done := range []bool{false, true} {
		finished.Store(done)
		got, e := s.result(t.Context(), OperationInput{"run", "event", "id-event", 0})
		if e != nil || got.State != "Blocked" || got.Terminal != done {
			t.Fatal(done, got, e)
		}
	}
}
func TestUnavailableAndUnsupported(t *testing.T) {
	s, _ := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/wait"):
			<-r.Context().Done()
		case strings.HasSuffix(r.URL.Path, "/version"):
			w.Header().Set("Content-Type", "application/json")
			o := stackObject("version")
			o["apiVersion"] = "iacstack.io/v8"
			json.NewEncoder(w).Encode(o)
		case strings.HasSuffix(r.URL.Path, "/v1alpha1"):
			http.NotFound(w, r)
		default:
			http.Error(w, "never forward response body", 500)
		}
	})
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, e := s.get(ctx, stacks, "wait"); e != Unavailable {
		t.Fatal(e)
	}
	if _, e := s.get(t.Context(), stacks, "error"); e != Unavailable {
		t.Fatal(e)
	}
	if _, e := s.get(t.Context(), stacks, "version"); e != Unsupported {
		t.Fatal(e)
	}
	if _, e := s.discovery(t.Context()); e != Unsupported {
		t.Fatal(e)
	}
}
