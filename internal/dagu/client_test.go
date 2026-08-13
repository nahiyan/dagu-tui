package dagu

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/nahiyan/dagu-tui/internal/config"
)

func TestBuiltinLoginAndList(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`authMode: "builtin"`)) })
	mux.HandleFunc("/api/v1/auth/login", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["username"] != "operator" || body["password"] != "secret" {
			t.Errorf("unexpected login: %#v", body)
		}
		_, _ = w.Write([]byte(`{"token":"jwt-token"}`))
	})
	mux.HandleFunc("/api/v1/dags", func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer jwt-token" {
			t.Errorf("Authorization = %q", got)
		}
		_, _ = w.Write([]byte(`{"dags":[{"fileName":"backup.yaml","dag":{"name":"backup"},"latestDAGRun":{"dagRunId":"run-1","name":"backup","status":4,"statusLabel":"Success","startedAt":"2026-08-12T12:00:00Z"},"suspended":false,"errors":[]}]}`))
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	c := NewClient(config.Config{URL: server.URL, AuthMode: "auto", Username: "operator", Password: "secret"})
	if err := c.Initialize(context.Background()); err != nil {
		t.Fatal(err)
	}
	workflows, err := c.ListWorkflows(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(workflows) != 1 || workflows[0].DAG.Name != "backup" {
		t.Fatalf("workflows = %#v", workflows)
	}
}

func TestBasicAuthAndActions(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/dags/demo.yaml/start", func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != "user" || p != "pass" {
			t.Errorf("basic auth = %q %q %v", u, p, ok)
		}
		var body struct {
			Params string `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.Params != "{}" {
			t.Errorf("params = %q", body.Params)
		}
		_, _ = w.Write([]byte(`{"dagRunId":"new-run"}`))
	})
	mux.HandleFunc("/api/v1/dag-runs/demo/new-run/stop", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	server := httptest.NewServer(mux)
	defer server.Close()
	c := NewClient(config.Config{URL: server.URL, AuthMode: "basic", Username: "user", Password: "pass"})
	if err := c.Initialize(context.Background()); err != nil {
		t.Fatal(err)
	}
	id, err := c.Start(context.Background(), "demo.yaml", nil)
	if err != nil {
		t.Fatal(err)
	}
	if id != "new-run" {
		t.Fatalf("id = %q", id)
	}
	if err := c.Stop(context.Background(), "demo", "new-run"); err != nil {
		t.Fatal(err)
	}
}

func TestAPIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"message":"already running"}`))
	}))
	defer server.Close()
	c := NewClient(config.Config{URL: server.URL, AuthMode: "none"})
	_, err := c.Start(context.Background(), "demo", nil)
	apiErr, ok := err.(*APIError)
	if !ok || apiErr.Status != http.StatusConflict || apiErr.Message != "already running" {
		t.Fatalf("error = %#v", err)
	}
}

func TestStepLogSpecifiesStreamForDagu283(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("stream"); got != "stdout" {
			t.Errorf("stream = %q", got)
		}
		_, _ = w.Write([]byte(`{"content":"hello"}`))
	}))
	defer server.Close()
	c := NewClient(config.Config{URL: server.URL, AuthMode: "none"})
	log, err := c.Log(context.Background(), "demo", "run-1", "step-one")
	if err != nil {
		t.Fatal(err)
	}
	if log.Content != "hello" {
		t.Fatalf("content = %q", log.Content)
	}
}
