package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/nahiyan/dagu-tui/internal/config"
	"github.com/nahiyan/dagu-tui/internal/dagu"
)

type API interface {
	Initialize(context.Context) error
	ListWorkflows(context.Context) ([]dagu.Workflow, error)
	History(context.Context, string, int) ([]dagu.Run, error)
	RunDetails(context.Context, string, string) (dagu.Run, error)
	Start(context.Context, string, map[string]string) (string, error)
	Stop(context.Context, string, string) error
	Retry(context.Context, string, string, string) error
	Log(context.Context, string, string, string) (dagu.Log, error)
}

type screen int

const (
	workflowsScreen screen = iota
	detailsScreen
	logsScreen
	paramsScreen
	retryScreen
	confirmStopScreen
	helpScreen
)

type Model struct {
	api               API
	cfg               config.Config
	screen            screen
	previous          screen
	helpReturn        screen
	width, height     int
	workflows         []dagu.Workflow
	cursor            int
	history           []dagu.Run
	historyCursor     int
	details           dagu.Run
	loading           bool
	ready             bool
	err               error
	status            string
	lastUpdated       time.Time
	search            textinput.Model
	searching         bool
	params            []paramField
	paramCursor       int
	retryOptions      []string
	retryCursor       int
	targetRun         dagu.Run
	retryAfterDetails bool
	logsAfterDetails  bool
	log               viewport.Model
	logContent        string
	logStep           int
	logTargets        []string
}

type paramField struct {
	name  string
	input textinput.Model
}

type initializedMsg struct{ err error }
type workflowsMsg struct {
	workflows []dagu.Workflow
	err       error
}
type historyMsg struct {
	runs []dagu.Run
	err  error
}
type detailsMsg struct {
	run dagu.Run
	err error
}
type actionMsg struct {
	text string
	err  error
}
type logMsg struct {
	log dagu.Log
	err error
}
type tickMsg time.Time

func New(api API, cfg config.Config) Model {
	search := textinput.New()
	search.Placeholder = "filter workflows"
	search.Prompt = "/ "
	return Model{api: api, cfg: cfg, search: search, log: viewport.New(80, 20), loading: true}
}

func (m Model) Init() tea.Cmd { return initializeCmd(m.api) }

func initializeCmd(api API) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		return initializedMsg{api.Initialize(ctx)}
	}
}
func workflowsCmd(api API) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		w, err := api.ListWorkflows(ctx)
		return workflowsMsg{w, err}
	}
}
func historyCmd(api API, file string, limit int) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		runs, err := api.History(ctx, file, limit)
		return historyMsg{runs, err}
	}
}
func detailsCmd(api API, name, id string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		run, err := api.RunDetails(ctx, name, id)
		return detailsMsg{run, err}
	}
}
func logCmd(api API, name, id, step string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		l, err := api.Log(ctx, name, id, step)
		return logMsg{l, err}
	}
}
func tickCmd(after time.Duration) tea.Cmd {
	return tea.Tick(after, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.log.Width = max(20, msg.Width-4)
		m.log.Height = max(5, msg.Height-7)
		m.setLogContent(m.logContent)
	case initializedMsg:
		m.loading = false
		if msg.err != nil {
			m.ready = false
			m.err = msg.err
			return m, tickCmd(m.cfg.RefreshInterval)
		}
		m.ready = true
		m.loading = true
		return m, tea.Batch(workflowsCmd(m.api), tickCmd(m.cfg.RefreshInterval))
	case workflowsMsg:
		m.loading = false
		if msg.err != nil {
			m.err = msg.err
		} else {
			m.workflows = msg.workflows
			m.err = nil
			m.lastUpdated = time.Now()
			m.clampCursor()
		}
	case historyMsg:
		m.loading = false
		if msg.err != nil {
			m.err = msg.err
		} else {
			m.history = msg.runs
			m.historyCursor = 0
			m.err = nil
			if len(m.history) > 0 {
				return m, detailsCmd(m.api, m.history[0].Name, m.history[0].ID)
			}
		}
	case detailsMsg:
		m.loading = false
		if msg.err != nil {
			m.retryAfterDetails = false
			m.logsAfterDetails = false
			m.err = msg.err
		} else {
			m.details = msg.run
			if m.targetRun.ID == msg.run.ID {
				m.targetRun = msg.run
			}
			m.err = nil
			if m.retryAfterDetails {
				m.retryAfterDetails = false
				m.openRetry(msg.run)
			}
			if m.logsAfterDetails {
				m.logsAfterDetails = false
				m.logTargets = logTargets(msg.run)
				m.logStep = 0
				m.screen = logsScreen
				m.loading = true
				cmds = append(cmds, logCmd(m.api, msg.run.Name, msg.run.ID, ""))
			}
		}
	case logMsg:
		m.loading = false
		if msg.err != nil {
			m.err = msg.err
		} else {
			m.logContent = msg.log.Content
			m.setLogContent(m.logContent)
			m.log.GotoBottom()
			m.err = nil
		}
	case actionMsg:
		m.loading = false
		if msg.err != nil {
			m.err = msg.err
		} else {
			m.err = nil
			m.status = msg.text
			m.screen = workflowsScreen
			cmds = append(cmds, workflowsCmd(m.api))
		}
	case tickMsg:
		cmds = append(cmds, tickCmd(m.cfg.RefreshInterval))
		if !m.loading {
			if !m.ready {
				m.loading = true
				cmds = append(cmds, initializeCmd(m.api))
				break
			}
			switch m.screen {
			case workflowsScreen:
				m.loading = true
				cmds = append(cmds, workflowsCmd(m.api))
			case detailsScreen:
				if r, ok := m.selectedRun(); ok && r.Active() {
					cmds = append(cmds, detailsCmd(m.api, r.Name, r.ID))
				}
			case logsScreen:
				if r, ok := m.selectedRun(); ok && r.Active() {
					cmds = append(cmds, logCmd(m.api, r.Name, r.ID, m.currentLogStep()))
				}
			}
		}
	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, tea.Batch(cmds...)
}

func (m Model) handleKey(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.searching {
		switch key.String() {
		case "esc":
			m.searching = false
			m.search.Blur()
			return m, nil
		case "enter":
			m.searching = false
			m.search.Blur()
			m.cursor = 0
			return m, nil
		}
		var cmd tea.Cmd
		m.search, cmd = m.search.Update(key)
		m.cursor = 0
		return m, cmd
	}
	if m.screen == paramsScreen {
		return m.handleParams(key)
	}
	if key.String() == "ctrl+c" || (key.String() == "q" && m.screen == workflowsScreen) {
		return m, tea.Quit
	}
	if key.String() == "?" && m.screen != helpScreen {
		m.helpReturn = m.screen
		m.screen = helpScreen
		return m, nil
	}
	if key.String() == "esc" || key.String() == "q" {
		m.goBack()
		return m, nil
	}

	switch m.screen {
	case workflowsScreen:
		return m.handleWorkflows(key)
	case detailsScreen:
		return m.handleDetails(key)
	case logsScreen:
		return m.handleLogs(key)
	case retryScreen:
		return m.handleRetry(key)
	case confirmStopScreen:
		return m.handleStopConfirm(key)
	case helpScreen:
		m.screen = m.helpReturn
	}
	return m, nil
}

func (m Model) handleWorkflows(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch key.String() {
	case "j", "down":
		m.cursor++
	case "k", "up":
		m.cursor--
	case "g":
		m.loading = true
		return m, workflowsCmd(m.api)
	case "/":
		m.searching = true
		return m, m.search.Focus()
	case "enter":
		if w, ok := m.selectedWorkflow(); ok {
			m.screen = detailsScreen
			m.loading = true
			return m, historyCmd(m.api, w.FileName, m.cfg.HistoryLimit)
		}
	case "r":
		if w, ok := m.selectedWorkflow(); ok {
			if len(w.DAG.Params) == 0 && strings.TrimSpace(w.DAG.DefaultParams) == "" {
				m.loading = true
				return m, startCmd(m.api, w.FileName, nil)
			}
			m.openParams(w)
			return m, nil
		}
	case "x":
		if r, ok := m.latestSelectedRun(); ok && r.Active() {
			m.previous = workflowsScreen
			m.targetRun = r
			m.screen = confirmStopScreen
		}
	case "R":
		if r, ok := m.latestSelectedRun(); ok && r.Failed() {
			m.previous = workflowsScreen
			m.targetRun = r
			m.retryAfterDetails = true
			m.loading = true
			return m, detailsCmd(m.api, r.Name, r.ID)
		}
	case "l":
		if r, ok := m.latestSelectedRun(); ok && r.ID != "" {
			m.previous = workflowsScreen
			m.targetRun = r
			m.logsAfterDetails = true
			m.loading = true
			return m, detailsCmd(m.api, r.Name, r.ID)
		}
	}
	m.clampCursor()
	return m, nil
}

func (m Model) handleDetails(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch key.String() {
	case "j", "down":
		if m.historyCursor < len(m.history)-1 {
			m.historyCursor++
			r := m.history[m.historyCursor]
			m.loading = true
			return m, detailsCmd(m.api, r.Name, r.ID)
		}
	case "k", "up":
		if m.historyCursor > 0 {
			m.historyCursor--
			r := m.history[m.historyCursor]
			m.loading = true
			return m, detailsCmd(m.api, r.Name, r.ID)
		}
	case "g":
		if r, ok := m.selectedRun(); ok {
			m.loading = true
			return m, detailsCmd(m.api, r.Name, r.ID)
		}
	case "l":
		if r, ok := m.selectedRun(); ok {
			return m.openLogs(r)
		}
	case "x":
		if r, ok := m.selectedRun(); ok && r.Active() {
			m.previous = detailsScreen
			m.targetRun = r
			m.screen = confirmStopScreen
		}
	case "R":
		if r, ok := m.selectedRun(); ok && r.Failed() {
			m.previous = detailsScreen
			m.targetRun = r
			m.openRetry(r)
		}
	}
	return m, nil
}

func (m Model) handleLogs(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	if key.String() == "tab" || key.String() == "]" {
		if len(m.logTargets) > 0 {
			m.logStep = (m.logStep + 1) % len(m.logTargets)
			if r, ok := m.selectedRun(); ok {
				m.loading = true
				return m, logCmd(m.api, r.Name, r.ID, m.currentLogStep())
			}
		}
	}
	if key.String() == "[" {
		if len(m.logTargets) > 0 {
			m.logStep = (m.logStep - 1 + len(m.logTargets)) % len(m.logTargets)
			if r, ok := m.selectedRun(); ok {
				m.loading = true
				return m, logCmd(m.api, r.Name, r.ID, m.currentLogStep())
			}
		}
	}
	if key.String() == "g" {
		if r, ok := m.selectedRun(); ok {
			m.loading = true
			return m, logCmd(m.api, r.Name, r.ID, m.currentLogStep())
		}
	}
	var cmd tea.Cmd
	m.log, cmd = m.log.Update(key)
	return m, cmd
}

func (m Model) handleRetry(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch key.String() {
	case "j", "down":
		m.retryCursor++
	case "k", "up":
		m.retryCursor--
	case "enter":
		if len(m.retryOptions) == 0 {
			return m, nil
		}
		r, ok := m.selectedRun()
		if !ok {
			return m, nil
		}
		step := m.retryOptions[m.retryCursor]
		if step == "Entire workflow" {
			step = ""
		}
		m.loading = true
		return m, func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			err := m.api.Retry(ctx, r.Name, r.ID, step)
			return actionMsg{text: "Retry requested", err: err}
		}
	}
	if m.retryCursor < 0 {
		m.retryCursor = 0
	}
	if m.retryCursor >= len(m.retryOptions) {
		m.retryCursor = max(0, len(m.retryOptions)-1)
	}
	return m, nil
}

func (m Model) handleStopConfirm(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	if key.String() != "y" && key.String() != "enter" {
		if key.String() == "n" {
			m.goBack()
		}
		return m, nil
	}
	r, ok := m.selectedRun()
	if !ok {
		return m, nil
	}
	m.loading = true
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := m.api.Stop(ctx, r.Name, r.ID)
		return actionMsg{text: "Stop requested", err: err}
	}
}

func (m Model) handleParams(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	if key.String() == "esc" {
		m.screen = workflowsScreen
		return m, nil
	}
	if key.String() == "tab" || key.String() == "down" || key.String() == "enter" {
		m.params[m.paramCursor].input.Blur()
		m.paramCursor = (m.paramCursor + 1) % len(m.params)
		return m, m.params[m.paramCursor].input.Focus()
	}
	if key.String() == "shift+tab" || key.String() == "up" {
		m.params[m.paramCursor].input.Blur()
		m.paramCursor = (m.paramCursor - 1 + len(m.params)) % len(m.params)
		return m, m.params[m.paramCursor].input.Focus()
	}
	if key.String() == "ctrl+s" {
		w, ok := m.selectedWorkflow()
		if !ok {
			return m, nil
		}
		values := map[string]string{}
		for _, f := range m.params {
			values[f.name] = f.input.Value()
		}
		m.loading = true
		return m, func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			id, err := m.api.Start(ctx, w.FileName, values)
			return actionMsg{text: "Started run " + id, err: err}
		}
	}
	var cmd tea.Cmd
	m.params[m.paramCursor].input, cmd = m.params[m.paramCursor].input.Update(key)
	return m, cmd
}

func (m *Model) openParams(w dagu.Workflow) {
	defaults := map[string]any{}
	_ = json.Unmarshal([]byte(w.DAG.DefaultParams), &defaults)
	names := append([]string(nil), w.DAG.Params...)
	if len(names) == 0 {
		for k := range defaults {
			names = append(names, k)
		}
		sort.Strings(names)
	}
	if len(names) == 0 {
		names = []string{"params"}
		defaults["params"] = ""
	}
	m.params = nil
	for _, name := range names {
		in := textinput.New()
		in.Prompt = ""
		in.Placeholder = "value"
		if value, ok := defaults[name]; ok {
			in.SetValue(fmt.Sprint(value))
		}
		m.params = append(m.params, paramField{name: name, input: in})
	}
	m.paramCursor = 0
	m.params[0].input.Focus()
	m.screen = paramsScreen
}

func (m *Model) openRetry(r dagu.Run) {
	m.targetRun = r
	m.retryOptions = []string{"Entire workflow"}
	for _, n := range m.details.Nodes {
		if n.Status == 2 || n.Error != "" {
			m.retryOptions = append(m.retryOptions, n.Step.Name)
		}
	}
	m.retryCursor = 0
	m.screen = retryScreen
}

func (m Model) openLogs(r dagu.Run) (tea.Model, tea.Cmd) {
	m.previous = m.screen
	m.targetRun = r
	m.logTargets = logTargets(m.details)
	m.logStep = 0
	m.screen = logsScreen
	m.loading = true
	return m, logCmd(m.api, r.Name, r.ID, "")
}

func (m *Model) goBack() {
	switch m.screen {
	case detailsScreen:
		m.screen = workflowsScreen
	case logsScreen, retryScreen, confirmStopScreen:
		m.screen = m.previous
	case helpScreen:
		m.screen = m.helpReturn
	default:
		m.screen = workflowsScreen
	}
}

func (m Model) filteredWorkflows() []dagu.Workflow {
	q := strings.ToLower(strings.TrimSpace(m.search.Value()))
	if q == "" {
		return m.workflows
	}
	var out []dagu.Workflow
	for _, w := range m.workflows {
		if strings.Contains(strings.ToLower(w.DAG.Name), q) || strings.Contains(strings.ToLower(w.FileName), q) {
			out = append(out, w)
		}
	}
	return out
}
func (m *Model) clampCursor() {
	n := len(m.filteredWorkflows())
	if n == 0 {
		m.cursor = 0
		return
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= n {
		m.cursor = n - 1
	}
}
func (m Model) selectedWorkflow() (dagu.Workflow, bool) {
	w := m.filteredWorkflows()
	if len(w) == 0 || m.cursor >= len(w) {
		return dagu.Workflow{}, false
	}
	return w[m.cursor], true
}
func (m Model) latestSelectedRun() (dagu.Run, bool) {
	w, ok := m.selectedWorkflow()
	return w.LatestRun, ok && w.LatestRun.ID != ""
}
func (m Model) selectedRun() (dagu.Run, bool) {
	if m.screen == workflowsScreen || m.screen == paramsScreen {
		return m.latestSelectedRun()
	}
	if (m.screen == logsScreen || m.screen == retryScreen || m.screen == confirmStopScreen) && m.targetRun.ID != "" {
		return m.targetRun, true
	}
	if len(m.history) > 0 && m.historyCursor < len(m.history) {
		return m.history[m.historyCursor], true
	}
	return m.details, m.details.ID != ""
}

func startCmd(api API, fileName string, params map[string]string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		id, err := api.Start(ctx, fileName, params)
		return actionMsg{text: "Started run " + id, err: err}
	}
}
func (m Model) currentLogStep() string {
	if m.logStep <= 0 || m.logStep >= len(m.logTargets) {
		return ""
	}
	return m.logTargets[m.logStep]
}

func logTargets(run dagu.Run) []string {
	targets := []string{"All steps"}
	for _, n := range run.Nodes {
		if n.Step.Name != "" {
			targets = append(targets, n.Step.Name)
		}
	}
	return targets
}

func (m *Model) setLogContent(content string) {
	lines := strings.Split(content, "\n")
	wrapped := make([]string, 0, len(lines))
	for _, line := range lines {
		for len([]rune(line)) > m.log.Width {
			runes := []rune(line)
			wrapped = append(wrapped, string(runes[:m.log.Width]))
			line = string(runes[m.log.Width:])
		}
		wrapped = append(wrapped, line)
	}
	m.log.SetContent(strings.Join(wrapped, "\n"))
}
