package agentpop

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestListMarketplace(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/marketplace" || r.URL.Query().Get("kind") != "agent" {
			t.Fatalf("unexpected request: %s", r.URL.String())
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"items": []map[string]any{{"id": "aider", "kind": "agent", "name": "Aider"}},
		})
	}))
	defer server.Close()

	client := New(server.URL, "pop_test")
	recipes, err := client.ListMarketplace(context.Background(), "agent", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(recipes) != 1 || recipes[0].ID != "aider" {
		t.Fatalf("unexpected recipes: %#v", recipes)
	}
}

func TestLiveReadSurface(t *testing.T) {
	baseURL := os.Getenv("AGENTPOP_LIVE_BASE_URL")
	if baseURL == "" {
		t.Skip("set AGENTPOP_LIVE_BASE_URL to run against a live control plane")
	}

	client := New(baseURL, os.Getenv("AGENTPOP_API_KEY"))
	recipes, err := client.ListMarketplace(context.Background(), "all", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(recipes) == 0 {
		t.Fatal("live marketplace returned no recipes")
	}
}

func TestLiveSandboxLifecycle(t *testing.T) {
	baseURL := os.Getenv("AGENTPOP_LIVE_BASE_URL")
	if baseURL == "" {
		t.Skip("set AGENTPOP_LIVE_BASE_URL to run against a live control plane")
	}

	client := New(baseURL, os.Getenv("AGENTPOP_API_KEY"))
	ctx := context.Background()
	sandbox, err := client.CreateSandbox(ctx, CreateSandboxRequest{
		Name:       "go-sdk-audit",
		Image:      "agentpop/devbox:local",
		Region:     "local",
		VCPU:       1,
		MemoryMB:   1024,
		DiskGB:     10,
		Lifecycle:  "ephemeral",
		TTLSeconds: 1800,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.DestroySandbox(context.Background(), sandbox.ID); err != nil {
			t.Errorf("destroy sandbox: %v", err)
		}
	})

	result, err := client.ExecLabeled(ctx, sandbox.ID, "printf go-sdk-ok > /workspace/go-sdk-proof.txt; cat /workspace/go-sdk-proof.txt", "go-sdk-proof", 120)
	if err != nil {
		t.Fatal(err)
	}
	if result.ExitCode != 0 || result.Stdout != "go-sdk-ok" {
		t.Fatalf("unexpected exec result: %#v", result)
	}
	logs, err := client.SandboxLogs(ctx, sandbox.ID, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(logs) == 0 {
		t.Fatal("expected sandbox logs")
	}
	items, err := client.ListSandboxes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range items {
		if item.ID == sandbox.ID {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("created sandbox %s not returned by ListSandboxes", sandbox.ID)
	}
}

func TestSandboxLifecycleMethods(t *testing.T) {
	var methods []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		methods = append(methods, r.Method+" "+r.URL.RequestURI())
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/sandboxes":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "sb-test", "name": "test", "status": "running"})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/sandboxes":
			_ = json.NewEncoder(w).Encode(map[string]any{"items": []map[string]any{{"id": "sb-test", "name": "test", "status": "running"}}})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/sandboxes/sb-test":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "sb-test", "name": "test", "status": "running"})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/sandboxes/sb-test/logs":
			_ = json.NewEncoder(w).Encode(map[string]any{"items": []map[string]any{{"id": "log-1", "message": "ok"}}})
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/sandboxes/sb-test":
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := New(server.URL, "pop_test")
	ctx := context.Background()
	created, err := client.CreateSandbox(ctx, CreateSandboxRequest{Name: "test"})
	if err != nil || created.ID != "sb-test" {
		t.Fatalf("create: sandbox=%#v err=%v", created, err)
	}
	listed, err := client.ListSandboxes(ctx)
	if err != nil || len(listed) != 1 {
		t.Fatalf("list: sandboxes=%#v err=%v", listed, err)
	}
	got, err := client.GetSandbox(ctx, created.ID)
	if err != nil || got.ID != created.ID {
		t.Fatalf("get: sandbox=%#v err=%v", got, err)
	}
	logs, err := client.SandboxLogs(ctx, created.ID, 20)
	if err != nil || len(logs) != 1 || logs[0].Message != "ok" {
		t.Fatalf("logs: entries=%#v err=%v", logs, err)
	}
	if err := client.DestroySandbox(ctx, created.ID); err != nil {
		t.Fatalf("destroy: %v", err)
	}
}
