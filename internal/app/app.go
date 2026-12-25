// Package app wires the components together and exposes the operations shared
// by the HTTP API and the MCP server.
package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/qqshow/dingtalk-agent/internal/agentdb"
	"github.com/qqshow/dingtalk-agent/internal/analysis"
	"github.com/qqshow/dingtalk-agent/internal/config"
	"github.com/qqshow/dingtalk-agent/internal/export"
	"github.com/qqshow/dingtalk-agent/internal/notify"
	"github.com/qqshow/dingtalk-agent/internal/store"
	"github.com/qqshow/dingtalk-agent/internal/syncer"
)

type App struct {
	Cfg      *config.Config
	Store    *store.Store
	Syncer   *syncer.Syncer
	Agent    *agentdb.DB
	Exporter *export.Exporter
	Notifier *notify.Notifier
	Version  string
}

// notifySource gives the notifier the syncer and the store.
type notifySource struct {
	*syncer.Syncer
	*store.Store
}

func New(cfg *config.Config, version string) (*App, error) {
	st := store.New(cfg)
	store.AccountDir = cfg.DingTalkDir
	adb, err := agentdb.Open(cfg.AgentDBPath())
	if err != nil {
		return nil, err
	}
	sy := syncer.New(cfg, st)
	return &App{
		Cfg: cfg, Store: st, Syncer: sy, Agent: adb,
		Exporter: &export.Exporter{Dir: cfg.ExportDir()}, Version: version,
		Notifier: notify.New(cfg, notifySource{sy, st}, adb),
	}, nil
}

func (a *App) Close() { a.Agent.Close() }

// FreshnessForAgents: agent-facing reads sync first when data is older.
const FreshnessForAgents = 5 * time.Minute

// Snapshot returns the active snapshot; with refresh it first syncs when the
// data is older than FreshnessForAgents. A missing snapshot triggers a sync.
func (a *App) Snapshot(refresh bool) (*store.Snapshot, error) {
	if refresh || a.Store.CurrentPath() == "" {
		maxAge := FreshnessForAgents
		if !refresh {
			maxAge = 100 * 365 * 24 * time.Hour
		}
		if err := a.Syncer.EnsureFresh(maxAge); err != nil {
			if a.Store.CurrentPath() == "" {
				return nil, fmt.Errorf("sync failed: %w", err)
			}
		}
	}
	return a.Store.Snapshot()
}

func (a *App) load(date, from, to string, refresh bool) (*analysis.Input, error) {
	p, err := analysis.ParsePeriod(date, from, to)
	if err != nil {
		return nil, err
	}
	if p.To.Sub(p.From) > 93*24*time.Hour {
		return nil, fmt.Errorf("period too long (max 93 days)")
	}
	s, err := a.Snapshot(refresh)
	if err != nil {
		return nil, err
	}
	return analysis.Load(s, p)
}

// ReportWithExtras is the report plus the agent-written summary and todos.
type ReportWithExtras struct {
	*analysis.Report
	Summary *agentdb.Summary `json:"saved_summary"`
	Weekly  *agentdb.Summary `json:"weekly_summary"`  // weekly report of the week containing the day
	Monthly *agentdb.Summary `json:"monthly_summary"` // monthly report of the month containing the day
	Todos   []agentdb.Todo   `json:"open_todos"`
}

func (a *App) Report(date, from, to string, refresh bool) (*ReportWithExtras, error) {
	in, err := a.load(date, from, to, refresh)
	if err != nil {
		return nil, err
	}
	r := analysis.BuildReport(in)
	sum, _ := a.Agent.GetSummary(r.Period.DateKey)
	todos, _ := a.Agent.ListTodos(agentdb.TodoFilter{Status: "open"})
	var weekly, monthly *agentdb.Summary
	if !strings.Contains(r.Period.DateKey, "~") {
		weekly, _ = a.Agent.GetSummary(analysis.WeekKey(in.Period.From))
		monthly, _ = a.Agent.GetSummary(analysis.MonthKey(in.Period.From))
	}
	return &ReportWithExtras{Report: r, Summary: sum, Weekly: weekly, Monthly: monthly, Todos: todos}, nil
}

// WorkReportsResult lists 日志 reports received in a period.
type WorkReportsResult struct {
	Period  string             `json:"period"`
	Reports []store.WorkReport `json:"reports"`
}

// WorkReports returns the 日志 reports received in a period; with no date it
// covers the last 7 days.
func (a *App) WorkReports(date, from, to, author string, limit int, refresh bool) (*WorkReportsResult, error) {
	p := analysis.RecentPeriod(7, time.Now())
	if date != "" || from != "" || to != "" {
		var err error
		if p, err = analysis.ParsePeriod(date, from, to); err != nil {
			return nil, err
		}
	}
	s, err := a.Snapshot(refresh)
	if err != nil {
		return nil, err
	}
	rs, err := s.WorkReports(p.FromMS(), p.ToMS(), author, limit)
	if err != nil {
		return nil, err
	}
	return &WorkReportsResult{Period: p.Label, Reports: rs}, nil
}

// NoticesResult lists announcements received in a period.
type NoticesResult struct {
	Period  string         `json:"period"`
	Notices []store.Notice `json:"notices"`
}

// Notices returns the announcements received in a period; with no date it
// covers the last 30 days.
func (a *App) Notices(date, from, to, keyword string, limit int, refresh bool) (*NoticesResult, error) {
	p := analysis.RecentPeriod(30, time.Now())
	if date != "" || from != "" || to != "" {
		var err error
		if p, err = analysis.ParsePeriod(date, from, to); err != nil {
			return nil, err
		}
	}
	s, err := a.Snapshot(refresh)
	if err != nil {
		return nil, err
	}
	ns, err := s.Notices(p.FromMS(), p.ToMS(), keyword, limit)
	if err != nil {
		return nil, err
	}
	return &NoticesResult{Period: p.Label, Notices: ns}, nil
}

// Unread lists conversations with unread messages, most important first.
func (a *App) Unread(maxMsgs int, refresh bool) ([]store.UnreadConv, error) {
	s, err := a.Snapshot(refresh)
	if err != nil {
		return nil, err
	}
	return s.UnreadConversations(maxMsgs)
}

// CalendarResult lists calendar entries of a period.
type CalendarResult struct {
	Period    string        `json:"period"`
	Available bool          `json:"available"`
	Events    []store.Event `json:"events"`
}

func (a *App) Calendar(date, from, to string, includeClosed, refresh bool) (*CalendarResult, error) {
	p, err := analysis.ParsePeriod(date, from, to)
	if err != nil {
		return nil, err
	}
	s, err := a.Snapshot(refresh)
	if err != nil {
		return nil, err
	}
	evs, err := s.Events(store.EventQuery{From: p.FromMS(), To: p.ToMS(), IncludeClosed: includeClosed})
	if err != nil {
		return nil, err
	}
	return &CalendarResult{Period: p.Label, Available: s.Cal != nil, Events: evs}, nil
}

func (a *App) Digest(date, from, to string, o analysis.DigestOptions, refresh bool) (*analysis.Digest, error) {
	in, err := a.load(date, from, to, refresh)
	if err != nil {
		return nil, err
	}
	return analysis.BuildDigest(in, analysis.BuildReport(in), o), nil
}
