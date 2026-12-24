package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/iacstack/iacstack-mcp/stack/internal/stack"
)

// Model a reviewer who receives the displayed challenge on a separate channel.
type operator struct {
	bytes.Buffer
	in *io.PipeWriter
}

func (o *operator) Write(b []byte) (int, error) {
	if p := regexp.MustCompile(`SUBMIT (run|retry) local-day2 [A-Z2-7]{8}`).Find(b); p != nil {
		answer := string(p) + "\n"
		go io.WriteString(o.in, answer)
	}
	return o.Buffer.Write(b)
}
func TestInteractiveConfirmation(t *testing.T) {
	for _, kind := range []string{"run", "retry"} {
		t.Run(kind, func(t *testing.T) { interactiveConfirmation(t, kind) })
	}
}
func interactiveConfirmation(t *testing.T, kind string) {
	pub, k, _ := ed25519.GenerateKey(rand.Reader)
	der, _ := x509.MarshalPKCS8PrivateKey(k)
	key := filepath.Join(t.TempDir(), "review.key")
	if err := os.WriteFile(key, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0600); err != nil {
		t.Fatal(err)
	}
	ticket := stack.Review{Contract: "iacstack-mcp/consent/v1", Expires: time.Now().Unix() + 90, Target: stack.Identity{Name: "local-day2", UID: "target"}, Nonce: "unique", Proposal: stack.Proposal{Kind: kind, Stack: "local-day2"}}
	if kind == "retry" {
		ticket.Proposal.ExecutionUID = "old"
		ticket.Retry = &stack.RetryAttempt{WorkflowUID: "new", IntentHash: "intent", SnapshotHash: "snapshot", Sequence: 2, Attempt: 1}
		bad := base64.RawURLEncoding.EncodeToString(ticket.Bytes()) + "\n"
		if err := review(key, bytes.NewBufferString(bad), io.Discard, io.Discard); err != stack.Invalid {
			t.Fatal("accepted a different execution")
		}
		ticket.Retry.WorkflowUID = "old"
	}
	line := base64.RawURLEncoding.EncodeToString(ticket.Bytes()) + "\n"
	var out bytes.Buffer
	if review(key, bytes.NewBufferString(line+"yes\n"), io.Discard, &out) == nil || out.Len() != 0 {
		t.Fatal("accepted canned answer")
	}
	r, w := io.Pipe()
	defer r.Close()
	defer w.Close()
	tty := &operator{in: w}
	go io.WriteString(w, line)
	timer := time.AfterFunc(3*time.Second, func() { w.Close() })
	defer timer.Stop()
	if err := review(key, r, tty, &out); err != nil {
		t.Fatal(err)
	}
	var proof stack.Confirmation
	if json.Unmarshal(out.Bytes(), &proof) != nil || proof.Nonce != ticket.Nonce {
		t.Fatal("invalid confirmation")
	}
	signature, _ := base64.StdEncoding.DecodeString(proof.Signature)
	if !ed25519.Verify(pub, ticket.Bytes(), signature) {
		t.Fatal("ticket changed")
	}
	if kind == "retry" {
		ticket.Retry.Attempt++
		if ed25519.Verify(pub, ticket.Bytes(), signature) || !bytes.Contains(tty.Bytes(), []byte("snapshotHash")) {
			t.Fatal("incomplete review scope")
		}
	}
}
