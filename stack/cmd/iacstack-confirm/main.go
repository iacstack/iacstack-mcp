// Command iacstack-confirm runs on a trusted operator terminal, separately
// from the agent and the server. It has no Kubernetes or network dependency.
package main

import (
	"bufio"
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/iacstack/iacstack-mcp/stack/internal/stack"
)

func main() {
	key := flag.String("key", "", "private Ed25519 PKCS#8 PEM on the trusted operator host")
	flag.Parse()
	if confirm(*key) != nil {
		fmt.Fprintln(os.Stderr, "No confirmation issued.")
		os.Exit(1)
	}
}
func confirm(key string) error {
	tty, e := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if e != nil {
		return e
	}
	defer tty.Close()
	return review(key, tty, tty, os.Stdout)
}
func review(key string, input io.Reader, tty, output io.Writer) error {
	in := bufio.NewReaderSize(input, 65536)
	fmt.Fprintln(tty, "Paste the ticket (base64url). Review every field against your trusted change record.")
	line, e := in.ReadString('\n')
	if e != nil {
		return e
	}
	raw, e := base64.RawURLEncoding.Strict().DecodeString(strings.TrimSpace(line))
	if e != nil || len(raw) > 32768 {
		return stack.Invalid
	}
	var r stack.Review
	if json.Unmarshal(raw, &r) != nil || !bytes.Equal(raw, r.Bytes()) || !r.ValidContract() || r.Expires <= time.Now().Unix() || r.Expires > time.Now().Unix()+120 {
		return stack.Invalid
	}
	msg, _ := json.MarshalIndent(r, "", "  ")
	for _, v := range strings.Split(string(msg), "\n") {
		fmt.Fprintln(tty, strconv.QuoteToASCII(v))
	}
	if (r.Proposal.Kind != "run" && r.Proposal.Kind != "reconcile" && r.Proposal.Kind != "retry" && r.Proposal.Kind != "check") || r.Proposal.Stack != r.Target.Name || r.Target.UID == "" || r.Nonce == "" {
		return stack.Invalid
	}
	if r.Proposal.Kind == "retry" && (r.Retry == nil || r.Retry.WorkflowUID == "" || r.Retry.WorkflowUID != r.Proposal.ExecutionUID || r.Retry.SnapshotHash == "" || r.Retry.IntentHash == "") {
		return stack.Invalid
	}
	// Fresh local challenge prevents a pasted second line confirming a ticket.
	phrase := fmt.Sprintf("SUBMIT %s %s %s", r.Proposal.Kind, r.Target.Name, rand.Text()[:8])
	fmt.Fprintf(tty, "This request may cause infrastructure changes through the registered workflow.\nIt does not approve a plan. To confirm, type %q or press Enter to decline.\n", phrase)
	answer, e := in.ReadString('\n')
	if e != nil || strings.TrimSpace(answer) != phrase || time.Now().Unix() >= r.Expires {
		return stack.Forbidden
	}
	info, e := os.Stat(key)
	if e != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return stack.Forbidden
	}
	b, e := os.ReadFile(key)
	if e != nil {
		return e
	}
	k, e := stack.ParseKey(b)
	if e != nil {
		return e
	}
	return json.NewEncoder(output).Encode(stack.Confirmation{Nonce: r.Nonce, Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(k, raw))})
}
