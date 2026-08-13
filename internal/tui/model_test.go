package tui

import (
	"context"
	"errors"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/nahiyan/dagu-tui/internal/config"
	"github.com/nahiyan/dagu-tui/internal/dagu"
)

type fakeAPI struct {
	initErr   error
	initCount int
	startFile string
	stopRun   dagu.Run
	retryRun  dagu.Run
	retryStep string
}

func (f *fakeAPI) Initialize(context.Context) error {
	f.initCount++
	return f.initErr
}
func (*fakeAPI) ListWorkflows(context.Context) ([]dagu.Workflow, error)       { return nil, nil }
func (*fakeAPI) History(context.Context, string, int) ([]dagu.Run, error)     { return nil, nil }
func (*fakeAPI) RunDetails(context.Context, string, string) (dagu.Run, error) { return dagu.Run{}, nil }
func (f *fakeAPI) Start(_ context.Context, file string, _ map[string]string) (string, error) {
	f.startFile = file
	return "run-new", nil
}
func (f *fakeAPI) Stop(_ context.Context, name, id string) error {
	f.stopRun = dagu.Run{Name: name, ID: id}
	return nil
}
func (f *fakeAPI) Retry(_ context.Context, name, id, step string) error {
	f.retryRun = dagu.Run{Name: name, ID: id}
	f.retryStep = step
	return nil
}
func (*fakeAPI) Log(context.Context, string, string, string) (dagu.Log, error) {
	return dagu.Log{}, nil
}

func testModel(api API) Model {
	m := New(api, config.Config{RefreshInterval: time.Second, HistoryLimit: 25})
	m.width = 100
	m.height = 30
	return m
}

func TestWorkflowFilter(t *testing.T) {
	m := testModel(&fakeAPI{})
	m.workflows = []dagu.Workflow{{FileName: "backup.yaml", DAG: dagu.DAG{Name: "Nightly backup"}}, {FileName: "report.yaml", DAG: dagu.DAG{Name: "Daily report"}}}
	m.search.SetValue("backup")
	got := m.filteredWorkflows()
	if len(got) != 1 || got[0].FileName != "backup.yaml" {
		t.Fatalf("filtered = %#v", got)
	}
}

func TestRefreshErrorKeepsWorkflows(t *testing.T) {
	m := testModel(&fakeAPI{})
	m.workflows = []dagu.Workflow{{FileName: "keep.yaml"}}
	updated, _ := m.Update(workflowsMsg{err: errors.New("offline")})
	got := updated.(Model)
	if len(got.workflows) != 1 || got.workflows[0].FileName != "keep.yaml" {
		t.Fatalf("workflows changed: %#v", got.workflows)
	}
	if got.err == nil {
		t.Fatal("expected error banner state")
	}
}

func TestStopUsesBoundRun(t *testing.T) {
	api := &fakeAPI{}
	m := testModel(api)
	m.screen = confirmStopScreen
	m.previous = workflowsScreen
	m.targetRun = dagu.Run{Name: "chosen", ID: "run-2", Status: 1}
	m.history = []dagu.Run{{Name: "stale", ID: "run-1", Status: 1}}
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	_ = updated
	msg := cmd()
	if action, ok := msg.(actionMsg); !ok || action.err != nil {
		t.Fatalf("message = %#v", msg)
	}
	if api.stopRun.Name != "chosen" || api.stopRun.ID != "run-2" {
		t.Fatalf("stopped = %#v", api.stopRun)
	}
}

func TestRetryStepChoice(t *testing.T) {
	api := &fakeAPI{}
	m := testModel(api)
	m.screen = detailsScreen
	m.details = dagu.Run{Name: "demo", ID: "run-3", Status: 2, Nodes: []dagu.Node{{Step: dagu.Step{Name: "download"}, Status: 4}, {Step: dagu.Step{Name: "publish"}, Status: 2, Error: "boom"}}}
	m.targetRun = m.details
	m.previous = detailsScreen
	m.openRetry(m.details)
	m.retryCursor = 1
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	msg := cmd()
	if action, ok := msg.(actionMsg); !ok || action.err != nil {
		t.Fatalf("message = %#v", msg)
	}
	if api.retryStep != "publish" {
		t.Fatalf("retry step = %q", api.retryStep)
	}
}

func TestHelpDoesNotOverwriteModalBackTarget(t *testing.T) {
	m := testModel(&fakeAPI{})
	m.screen = logsScreen
	m.previous = workflowsScreen
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
	m = updated.(Model)
	if m.screen != helpScreen {
		t.Fatalf("screen = %v", m.screen)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(Model)
	if m.screen != logsScreen {
		t.Fatalf("screen after help = %v", m.screen)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(Model)
	if m.screen != workflowsScreen {
		t.Fatalf("screen after logs = %v", m.screen)
	}
}

func TestInitializationCanRecover(t *testing.T) {
	m := testModel(&fakeAPI{})
	updated, _ := m.Update(initializedMsg{err: errors.New("offline")})
	m = updated.(Model)
	if m.ready {
		t.Fatal("model should not be ready")
	}
	updated, _ = m.Update(initializedMsg{})
	m = updated.(Model)
	if !m.ready {
		t.Fatal("model did not recover")
	}
}
