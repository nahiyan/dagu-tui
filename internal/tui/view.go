package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/nahiyan/dagu-tui/internal/dagu"
)

var (
	titleStyle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("12"))
	dimStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	errorStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
	successStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	warnStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("11"))
	selectedStyle = lipgloss.NewStyle().Bold(true).Background(lipgloss.Color("4")).Foreground(lipgloss.Color("15"))
)

func (m Model) View() string {
	if m.width == 0 {
		return "Starting dagu-tui…"
	}
	var body string
	switch m.screen {
	case workflowsScreen:
		body = m.workflowsView()
	case detailsScreen:
		body = m.detailsView()
	case logsScreen:
		body = m.logsView()
	case paramsScreen:
		body = m.paramsView()
	case retryScreen:
		body = m.retryView()
	case confirmStopScreen:
		body = m.stopView()
	case helpScreen:
		body = m.helpView()
	}
	header := titleStyle.Render("dagu-tui") + dimStyle.Render("  Dagu 2.8.x orchestration")
	if m.loading {
		header += "  " + warnStyle.Render("refreshing…")
	}
	if m.err != nil {
		header += "\n" + errorStyle.Render("Error: "+m.err.Error()) + dimStyle.Render("  (showing last successful data)")
	}
	if m.status != "" {
		header += "\n" + successStyle.Render(m.status)
	}
	return header + "\n\n" + body
}

func (m Model) workflowsView() string {
	var b strings.Builder
	if m.searching {
		b.WriteString(m.search.View() + "\n\n")
	} else if m.search.Value() != "" {
		b.WriteString(dimStyle.Render("Filter: "+m.search.Value()) + "\n\n")
	}
	fmt.Fprintf(&b, "%-2s %-28s %-14s %-20s %-16s %-10s\n", "", "NAME", "STATUS", "SCHEDULE", "LAST RUN", "DURATION")
	b.WriteString(strings.Repeat("─", max(1, min(m.width-2, 96))) + "\n")
	items := m.filteredWorkflows()
	if len(items) == 0 {
		b.WriteString(dimStyle.Render("No workflows found."))
		return b.String() + "\n\n" + m.footer()
	}
	visible := max(1, m.height-8)
	start := 0
	if m.cursor >= visible {
		start = m.cursor - visible + 1
	}
	end := min(len(items), start+visible)
	for i := start; i < end; i++ {
		w := items[i]
		r := w.LatestRun
		name := truncate(w.DAG.Name, 28)
		if name == "" {
			name = truncate(w.FileName, 28)
		}
		status := statusText(r, w.Suspended)
		schedule := scheduleText(w)
		last := relativeTime(dagu.ParseTime(r.StartedAt))
		duration := durationText(r)
		line := fmt.Sprintf("%-2s %-28s %-14s %-20s %-16s %-10s", cursor(i == m.cursor), name, status, truncate(schedule, 20), last, duration)
		if i == m.cursor {
			line = selectedStyle.Render(line)
		} else if w.Suspended {
			line = dimStyle.Render(line)
		} else {
			line = colorStatus(line, r.Status)
		}
		b.WriteString(line + "\n")
	}
	b.WriteString("\n" + m.footer())
	return b.String()
}

func (m Model) detailsView() string {
	r := m.details
	if r.ID == "" {
		return dimStyle.Render("No run history for this workflow.") + "\n\n" + m.footer()
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s  %s\n", titleStyle.Render(r.Name), colorStatus(r.StatusLabel, r.Status))
	fmt.Fprintf(&b, "Run ID: %s\nStarted: %s\nFinished: %s\nDuration: %s\n", r.ID, formatTime(r.StartedAt), formatTime(r.FinishedAt), durationText(r))
	if r.Params != "" && r.Params != "{}" {
		fmt.Fprintf(&b, "Parameters: %s\n", r.Params)
	}
	b.WriteString("\nSteps\n")
	for _, n := range r.Nodes {
		line := fmt.Sprintf("  %-28s %-18s %s", truncate(n.Step.Name, 28), n.StatusLabel, n.Error)
		b.WriteString(colorStatus(line, n.Status) + "\n")
	}
	b.WriteString("\nRecent runs\n")
	for i, run := range m.history {
		line := fmt.Sprintf("%s %-24s %-18s %s", cursor(i == m.historyCursor), run.ID, run.StatusLabel, formatTime(run.StartedAt))
		if i == m.historyCursor {
			line = selectedStyle.Render(line)
		}
		b.WriteString(line + "\n")
	}
	b.WriteString("\n" + m.footer())
	return b.String()
}

func (m Model) logsView() string {
	r, _ := m.selectedRun()
	target := "All steps"
	if m.logStep < len(m.logTargets) {
		target = m.logTargets[m.logStep]
	}
	return fmt.Sprintf("%s  %s  [%s]\n\n%s\n\n%s", titleStyle.Render(r.Name), dimStyle.Render(r.ID), target, m.log.View(), m.footer())
}
func (m Model) paramsView() string {
	w, _ := m.selectedWorkflow()
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n%s\n\n", titleStyle.Render("Start "+w.DAG.Name), dimStyle.Render("Edit values, then press ctrl+s to start."))
	for i, f := range m.params {
		marker := "  "
		if i == m.paramCursor {
			marker = "> "
		}
		fmt.Fprintf(&b, "%s%-24s %s\n", marker, f.name, f.input.View())
	}
	b.WriteString("\n[tab] next  [shift+tab] previous  [ctrl+s] start  [esc] cancel")
	return b.String()
}
func (m Model) retryView() string {
	r, _ := m.selectedRun()
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n%s\n\n", titleStyle.Render("Retry "+r.Name), dimStyle.Render("Choose the whole run or a failed step."))
	for i, o := range m.retryOptions {
		line := cursor(i == m.retryCursor) + " " + o
		if i == m.retryCursor {
			line = selectedStyle.Render(line)
		}
		b.WriteString(line + "\n")
	}
	b.WriteString("\n[enter] retry  [esc] cancel")
	return b.String()
}
func (m Model) stopView() string {
	r, _ := m.selectedRun()
	return warnStyle.Render(fmt.Sprintf("Stop %s run %s?", r.Name, r.ID)) + "\n\n[y/enter] confirm  [n/esc] cancel"
}
func (m Model) helpView() string {
	return `Keys

j/k or arrows  Move selection or scroll
enter          Open workflow details
r              Start selected workflow
x              Stop active run (with confirmation)
R              Retry failed run
l              Open logs
/              Filter workflows
g              Refresh now
tab or [/]     Switch log target
esc            Go back
?              Toggle this help
q              Quit from workflow list`
}

func (m Model) footer() string {
	switch m.screen {
	case workflowsScreen:
		return dimStyle.Render("enter details  r run  x stop  R retry  l logs  / search  g refresh  ? help  q quit")
	case detailsScreen:
		return dimStyle.Render("j/k runs  l logs  x stop  R retry  g refresh  esc back  ? help")
	case logsScreen:
		return dimStyle.Render("j/k scroll  tab or [/] step  g refresh  esc back  ? help")
	}
	return ""
}

func statusText(r dagu.Run, suspended bool) string {
	if suspended {
		return "Suspended"
	}
	if r.ID == "" {
		return "Never run"
	}
	return r.StatusLabel
}
func scheduleText(w dagu.Workflow) string {
	if w.Suspended {
		return "suspended"
	}
	if len(w.DAG.Schedule) == 0 {
		return "manual"
	}
	s := w.DAG.Schedule[0]
	if s.Expression != "" {
		return s.Expression
	}
	return s.At
}
func durationText(r dagu.Run) string {
	start := dagu.ParseTime(r.StartedAt)
	if start.IsZero() {
		return "-"
	}
	end := dagu.ParseTime(r.FinishedAt)
	if end.IsZero() && r.Active() {
		end = time.Now()
	}
	if end.IsZero() {
		return "-"
	}
	return end.Sub(start).Round(time.Second).String()
}
func relativeTime(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	d := time.Since(t)
	if d < time.Minute {
		return "just now"
	}
	if d < 24*time.Hour {
		return d.Round(time.Minute).String() + " ago"
	}
	return t.Local().Format("Jan 02 15:04")
}
func formatTime(s string) string {
	t := dagu.ParseTime(s)
	if t.IsZero() {
		return "-"
	}
	return t.Local().Format("2006-01-02 15:04:05")
}
func colorStatus(s string, status int) string {
	switch status {
	case 1, 5, 7:
		return warnStyle.Render(s)
	case 2, 3, 8:
		return errorStyle.Render(s)
	case 4, 6:
		return successStyle.Render(s)
	default:
		return s
	}
}
func cursor(selected bool) string {
	if selected {
		return ">"
	}
	return " "
}
func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	if n < 2 {
		return string(r[:n])
	}
	return string(r[:n-1]) + "…"
}
