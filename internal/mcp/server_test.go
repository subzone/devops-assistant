package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/subzone/devops-assistant/internal/config"
	"github.com/subzone/devops-assistant/internal/grant"
	"github.com/subzone/devops-assistant/internal/kube"
)

func newTestServer(t *testing.T, calls *[][]string) *Server {
	home := t.TempDir()
	k := &kube.Client{Kubectl: "kubectl", Exec: func(_ context.Context, _ string, args ...string) ([]byte, error) {
		*calls = append(*calls, args)
		return []byte(`{}`), nil
	}}
	s := NewServer("k8sh", "test")
	Register(s, Deps{Home: home, Kube: k, Grants: grant.NewStore(home), Config: &config.Config{Contexts: map[string]config.Context{}}})
	return s
}

func roundTrip(t *testing.T, s *Server, lines ...string) []map[string]any {
	var out bytes.Buffer
	if err := s.Serve(context.Background(), strings.NewReader(strings.Join(lines, "\n")+"\n"), &out); err != nil {
		t.Fatal(err)
	}
	var res []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var m map[string]any
		json.Unmarshal([]byte(l), &m)
		res = append(res, m)
	}
	return res
}

func TestInitializeAndList(t *testing.T) {
	var calls [][]string
	s := newTestServer(t, &calls)
	res := roundTrip(t, s,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	if len(res) != 2 {
		t.Fatalf("want 2 responses, got %d", len(res))
	}
	b, _ := json.Marshal(res)
	for _, name := range []string{"k8s_get", "rca_collect", "destructive_delete", "lock_status", "doctor", "scaffold"} {
		if !strings.Contains(string(b), name) {
			t.Errorf("tool %s missing", name)
		}
	}
}

func TestDestructiveLockedWithoutGrant(t *testing.T) {
	var calls [][]string
	s := newTestServer(t, &calls)
	res := roundTrip(t, s, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"destructive_delete","arguments":{"context":"eks-prod","namespace":"pay","target":"pod/api-1"}}}`)
	r := res[0]["result"].(map[string]any)
	if r["isError"] != true {
		t.Fatal("destructive call succeeded without grant")
	}
	txt := r["content"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(txt, "LOCKED") || !strings.Contains(txt, "k8sh unlock") {
		t.Fatalf("unexpected message: %s", txt)
	}
	for _, c := range calls {
		if strings.Contains(strings.Join(c, " "), "delete") {
			t.Fatal("kubectl delete executed while locked")
		}
	}
}

func TestScaffoldPreviewThenWrite(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	var calls [][]string
	s := newTestServer(t, &calls)
	call := func(args string) (bool, string) {
		res := roundTrip(t, s, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"scaffold","arguments":`+args+`}}`)
		r := res[0]["result"].(map[string]any)
		return r["isError"] == true, r["content"].([]any)[0].(map[string]any)["text"].(string)
	}
	isErr, txt := call(`{"kind":"service","name":"api","image":"ghcr.io/acme/api"}`)
	if isErr || !strings.Contains(txt, "apps/api/base/deployment.yaml") {
		t.Fatalf("preview: %s", txt)
	}
	if _, err := os.Stat(filepath.Join(dir, "apps")); err == nil {
		t.Fatal("preview wrote files")
	}
	if isErr, txt = call(`{"kind":"service","name":"api","image":"ghcr.io/acme/api","write":true}`); isErr || !strings.Contains(txt, `"written"`) {
		t.Fatalf("write: %s", txt)
	}
	if _, err := os.Stat(filepath.Join(dir, "apps/api/overlays/prod/kustomization.yaml")); err != nil {
		t.Fatal(err)
	}
	if isErr, txt = call(`{"kind":"service","name":"api","image":"ghcr.io/acme/api","write":true}`); isErr || strings.Contains(txt, `"written"`) || !strings.Contains(txt, `"skipped"`) {
		t.Fatalf("second write must skip everything: %s", txt)
	}
	if isErr, _ = call(`{"kind":"service","name":"api","image":"ghcr.io/acme/api","dir":"../out","write":true}`); !isErr {
		t.Fatal("wrote outside the working directory")
	}
	if isErr, _ = call(`{"kind":"service","name":"api","image":"ghcr.io/acme/api:latest"}`); !isErr {
		t.Fatal("accepted a tagged image")
	}
}
