//go:build integration

package dagu

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nahiyan/dagu-tui/internal/config"
)

func TestDagu283Smoke(t *testing.T) {
	daguBinary, err := exec.LookPath("dagu")
	if err != nil {
		t.Skip("dagu binary is not installed")
	}
	root := t.TempDir()
	dagsDir := filepath.Join(root, "dags")
	if err := os.MkdirAll(dagsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	workflow := []byte("name: dagu-tui-integration\nsteps:\n  - name: hello\n    command: echo integration-ok\n")
	if err := os.WriteFile(filepath.Join(dagsDir, "smoke.yaml"), workflow, 0o600); err != nil {
		t.Fatal(err)
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd := exec.CommandContext(ctx, daguBinary, "server", "--host", "127.0.0.1", "--port", fmt.Sprint(port), "--dags", dagsDir, "--dagu-home", root)
	cmd.Env = append(os.Environ(), "DAGU_AUTH_MODE=none", "DAGU_HOME="+root)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); _ = cmd.Wait() }()

	baseURL := fmt.Sprintf("http://127.0.0.1:%d", port)
	waitForServer(t, baseURL)
	client := NewClient(config.Config{URL: baseURL, AuthMode: "auto"})
	if err := client.Initialize(context.Background()); err != nil {
		t.Fatal(err)
	}
	workflows, err := client.ListWorkflows(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(workflows) != 1 || workflows[0].DAG.Name != "dagu-tui-integration" {
		t.Fatalf("workflows = %#v", workflows)
	}
	id, err := client.Start(context.Background(), "smoke", nil)
	if err != nil {
		t.Fatal(err)
	}

	var run Run
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		run, err = client.RunDetails(context.Background(), "dagu-tui-integration", id)
		if err == nil && !run.Active() && run.Status != 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	if run.Status != 4 {
		t.Fatalf("run status = %d (%s)", run.Status, run.StatusLabel)
	}
	log, err := client.Log(context.Background(), run.Name, run.ID, "hello")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(log.Content) != "integration-ok" {
		t.Fatalf("step log = %q", log.Content)
	}
}

func waitForServer(t *testing.T, baseURL string) {
	t.Helper()
	client := &http.Client{Timeout: 200 * time.Millisecond}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := client.Get(baseURL + "/")
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("Dagu server did not become ready")
}
