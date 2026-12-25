package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/qqshow/dingtalk-agent/internal/analysis"
)

// yearCache keeps the last review per year for the snapshot it came from:
// scanning a year of messages takes seconds.
var yearCache struct {
	sync.Mutex
	m map[int]yearEntry
}

type yearEntry struct {
	snap string
	r    *analysis.YearReview
}

// YearReview builds the year in review, cached per snapshot. The assistant's
// own counts (todos, reports) are read fresh each time.
func (a *App) YearReview(year int) (*analysis.YearReview, error) {
	s, err := a.Snapshot(false)
	if err != nil {
		return nil, err
	}
	path := a.Store.CurrentPath()
	yearCache.Lock()
	e, ok := yearCache.m[year]
	yearCache.Unlock()
	if !ok || e.snap != path {
		r, err := analysis.BuildYearReview(s, year, time.Now())
		if err != nil {
			return nil, err
		}
		e = yearEntry{path, r}
		yearCache.Lock()
		if yearCache.m == nil {
			yearCache.m = map[int]yearEntry{}
		}
		yearCache.m[year] = e
		yearCache.Unlock()
	}
	r := *e.r // the cached one stays untouched
	if c, err := a.Agent.YearCounts(year); err == nil {
		r.Agent = analysis.YearAgent{TodosCreated: c.TodosCreated, TodosDone: c.TodosDone,
			DailyReports: c.DailyReports, WeeklyReports: c.WeeklyReports, MonthlyReports: c.MonthlyReports}
	}
	r.Titles = analysis.YearTitles(&r)
	return &r, nil
}

// YearReviewReady reports whether the review for year is built for the
// current snapshot, so opening it is instant.
func (a *App) YearReviewReady(year int) bool {
	yearCache.Lock()
	defer yearCache.Unlock()
	e, ok := yearCache.m[year]
	return ok && e.snap == a.Store.CurrentPath()
}

// DefaultReviewYear is the year the review opens on: last year during
// January, otherwise this year.
func DefaultReviewYear(now time.Time) int {
	if now.Month() == time.January {
		return now.Year() - 1
	}
	return now.Year()
}

// ReviewSeason is when the review pops up by itself: December 15 to the end
// of January. It returns the year to show.
func ReviewSeason(now time.Time) (int, bool) {
	switch {
	case now.Month() == time.December && now.Day() >= 15:
		return now.Year(), true
	case now.Month() == time.January:
		return now.Year() - 1, true
	}
	return 0, false
}

// The popup shows once per year; this remembers that it did.
var shownMu sync.Mutex

func (a *App) shownPath() string { return filepath.Join(a.Cfg.DataDir, "year_review", "shown.json") }

func (a *App) readShown() map[string]string {
	m := map[string]string{}
	if b, err := os.ReadFile(a.shownPath()); err == nil {
		json.Unmarshal(b, &m)
	}
	return m
}

// YearReviewShown reports whether the popup for year was already shown.
func (a *App) YearReviewShown(year int) bool {
	shownMu.Lock()
	defer shownMu.Unlock()
	return a.readShown()[strconv.Itoa(year)] != ""
}

// MarkYearReviewShown records that the popup for year was shown.
func (a *App) MarkYearReviewShown(year int) error {
	shownMu.Lock()
	defer shownMu.Unlock()
	m := a.readShown()
	m[strconv.Itoa(year)] = time.Now().Format(time.DateTime)
	if err := os.MkdirAll(filepath.Dir(a.shownPath()), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(m, "", "  ")
	return os.WriteFile(a.shownPath(), b, 0o644)
}
