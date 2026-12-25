package agentdb

import (
	"fmt"
	"strings"
	"time"
)

// YearCounts is what the assistant helped with in a year.
type YearCounts struct {
	TodosCreated   int
	TodosDone      int
	DailyReports   int
	WeeklyReports  int
	MonthlyReports int
}

// YearCounts counts todos created / done and reports saved for year.
// A report belongs to the year its period starts in.
func (d *DB) YearCounts(year int) (YearCounts, error) {
	var c YearCounts
	prefix := fmt.Sprintf("%d-", year)
	err := d.db.QueryRow(`SELECT
		COUNT(CASE WHEN substr(created_at,1,5) = ? THEN 1 END),
		COUNT(CASE WHEN status='done' AND substr(done_at,1,5) = ? THEN 1 END)
		FROM todos`, prefix, prefix).Scan(&c.TodosCreated, &c.TodosDone)
	if err != nil {
		return c, err
	}
	rows, err := d.db.Query(`SELECT date_key FROM summaries WHERE substr(date_key,1,5) = ?`, prefix)
	if err != nil {
		return c, err
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return c, err
		}
		from, to, ok := strings.Cut(k, "~")
		if !ok {
			c.DailyReports++
			continue
		}
		f, err1 := time.Parse(time.DateOnly, from)
		t, err2 := time.Parse(time.DateOnly, to)
		switch {
		case err1 != nil || err2 != nil:
		case f.Day() == 1 && t.AddDate(0, 0, 1).Day() == 1 && t.Sub(f) > 20*24*time.Hour:
			c.MonthlyReports++
		case t.Sub(f) == 6*24*time.Hour:
			c.WeeklyReports++
		}
	}
	return c, rows.Err()
}
