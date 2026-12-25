package agentdb

import (
	"path/filepath"
	"testing"
	"time"
)

func TestYearCounts(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	res := db.UpsertTodos([]Todo{{Title: "a", Kind: "todo"}, {Title: "b", Kind: "todo"}, {Title: "c", Kind: "todo"}})
	done := "done"
	if _, err := db.UpdateTodo(res[0].Todo.ID, TodoPatch{Status: &done}); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"2026-03-02", "2026-03-03", "2026-03-02~2026-03-08", "2026-03-01~2026-03-31",
		"2026-02-01~2026-02-28", "2025-12-31", "2025-12-29~2027-01-04"} {
		if _, err := db.SaveSummary(Summary{DateKey: k, Summary: "x"}); err != nil {
			t.Fatal(err)
		}
	}
	year := time.Now().Year()
	c, err := db.YearCounts(year)
	if err != nil {
		t.Fatal(err)
	}
	if c.TodosCreated != 3 || c.TodosDone != 1 {
		t.Fatalf("todos this year: %+v", c)
	}
	c, _ = db.YearCounts(2026)
	want := YearCounts{DailyReports: 2, WeeklyReports: 1, MonthlyReports: 2}
	if year == 2026 {
		want.TodosCreated, want.TodosDone = 3, 1
	}
	if c != want {
		t.Fatalf("2026: got %+v want %+v", c, want)
	}
	if c, _ := db.YearCounts(2025); c.DailyReports != 1 || c.WeeklyReports != 0 {
		t.Fatalf("2025: %+v (an odd-length range is neither weekly nor monthly)", c)
	}
}
