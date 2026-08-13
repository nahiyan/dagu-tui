package dagu

import "time"

type Workflow struct {
	FileName     string    `json:"fileName"`
	DAG          DAG       `json:"dag"`
	LatestRun    Run       `json:"latestDAGRun"`
	NextRun      string    `json:"nextRun"`
	Suspended    bool      `json:"suspended"`
	Errors       []string  `json:"errors"`
	LastActivity time.Time `json:"-"`
}

type DAG struct {
	Name          string     `json:"name"`
	Schedule      []Schedule `json:"schedule"`
	Params        []string   `json:"params"`
	DefaultParams string     `json:"defaultParams"`
}

type Schedule struct {
	Kind       string `json:"kind"`
	Expression string `json:"expression"`
	At         string `json:"at"`
}

type Run struct {
	ID           string `json:"dagRunId"`
	Name         string `json:"name"`
	Status       int    `json:"status"`
	StatusLabel  string `json:"statusLabel"`
	QueuedAt     string `json:"queuedAt"`
	ScheduleTime string `json:"scheduleTime"`
	StartedAt    string `json:"startedAt"`
	FinishedAt   string `json:"finishedAt"`
	Params       string `json:"params"`
	Nodes        []Node `json:"nodes"`
	RootName     string `json:"rootDAGRunName"`
	RootID       string `json:"rootDAGRunId"`
}

type Node struct {
	Step        Step   `json:"step"`
	StartedAt   string `json:"startedAt"`
	FinishedAt  string `json:"finishedAt"`
	Status      int    `json:"status"`
	StatusLabel string `json:"statusLabel"`
	Error       string `json:"error"`
}

type Step struct {
	Name string `json:"name"`
}

type Log struct {
	Content    string `json:"content"`
	LineCount  int    `json:"lineCount"`
	TotalLines int    `json:"totalLines"`
	HasMore    bool   `json:"hasMore"`
}

func (r Run) Active() bool { return r.Status == 1 || r.Status == 5 || r.Status == 7 }
func (r Run) Failed() bool { return r.Status == 2 || r.Status == 3 || r.Status == 8 }

func ParseTime(value string) time.Time {
	t, _ := time.Parse(time.RFC3339Nano, value)
	return t
}
