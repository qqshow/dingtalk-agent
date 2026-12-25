package ai

import (
	"strings"
	"testing"
	"time"

	"github.com/qqshow/dingtalk-agent/internal/agentdb"
	"github.com/qqshow/dingtalk-agent/internal/analysis"
)

func TestSystemPromptsUseDefaultFormat(t *testing.T) {
	d := dailySystem("")
	for _, want := range []string{dailyProtocol, DefaultDailyFormat, dailyRules} {
		if !strings.Contains(d, want) {
			t.Fatalf("daily prompt is missing %.40q", want)
		}
	}
	w := weeklySystem("  ")
	for _, want := range []string{weeklyProtocol, DefaultWeeklyFormat, weeklyRules} {
		if !strings.Contains(w, want) {
			t.Fatalf("weekly prompt is missing %.40q", want)
		}
	}
}

func TestCustomFormatKeepsProtocolAndRules(t *testing.T) {
	custom := "按「今日完成 / 明日计划 / 风险」三段写，每段不超过 5 条。"

	d := dailySystem(custom)

	if !strings.Contains(d, custom) {
		t.Fatal("custom daily format not used")
	}
	if strings.Contains(d, DefaultDailyFormat) {
		t.Fatal("default daily format still present")
	}
	// The JSON contract and extraction rules must survive any custom format.
	if !strings.HasPrefix(d, dailyProtocol) || !strings.HasSuffix(d, dailyRules) {
		t.Fatal("custom daily format dropped the protocol or rules")
	}

	w := weeklySystem(custom)
	if !strings.Contains(w, custom) || strings.Contains(w, DefaultWeeklyFormat) ||
		!strings.HasPrefix(w, weeklyProtocol) || !strings.HasSuffix(w, weeklyRules) {
		t.Fatalf("weekly prompt not assembled as expected:\n%s", w)
	}
}

func TestMonthlySystemPrompt(t *testing.T) {
	if d := monthlySystem(""); !strings.Contains(d, DefaultMonthlyFormat) || !strings.HasSuffix(d, monthlyRules) {
		t.Fatal("default monthly prompt not assembled")
	}
	custom := "按 OKR 写：目标、关键结果、完成度。"
	m := monthlySystem(custom)
	if !strings.Contains(m, custom) || strings.Contains(m, DefaultMonthlyFormat) ||
		!strings.HasPrefix(m, monthlyProtocol) || !strings.HasSuffix(m, monthlyRules) {
		t.Fatalf("custom monthly prompt not assembled as expected:\n%s", m)
	}
}

func TestMonthlyUserPromptPrefersWeeklyAndFitsBudget(t *testing.T) {
	long := strings.Repeat("项目推进顺利。\n", 2000) // ~16k runes each
	m := monthlyInput{
		From: "2026-12-01", To: "2026-12-31", Report: &analysis.Report{}, MaxChars: 6000,
		Weeks: []monthlyWeek{
			{Label: "2026-12-01 ~ 2026-12-06", Weekly: &agentdb.Summary{Summary: "WEEKLY-ONE\n" + long}},
			{Label: "2026-12-07 ~ 2026-12-13", Days: []string{"2026-12-08"},
				Daily: map[string]*agentdb.Summary{"2026-12-08": {Summary: "DAILY-EIGHT\n" + long}}},
			{Label: "2026-12-14 ~ 2026-12-20"},
		},
	}

	got := monthlyUserPrompt(m)

	for _, want := range []string{"WEEKLY-ONE", "（周报）", "2026-12-08 日报", "DAILY-EIGHT", "（没有周报和日报）", "## 下月日程"} {
		if !strings.Contains(got, want) {
			t.Errorf("monthly prompt is missing %q", want)
		}
	}
	if n := len([]rune(got)); n > 9000 {
		t.Errorf("monthly prompt is %d runes, want the report texts clipped to the budget", n)
	}
	if !strings.Contains(got, "（已截断）") {
		t.Error("long reports were not marked as clipped")
	}
}

func TestMonthlyTarget(t *testing.T) {
	d := func(s string) time.Time {
		v, err := time.ParseInLocation("2006-01-02", s, time.Local)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	tests := []struct {
		today, wantMonth string
		catchUp, ok      bool
	}{
		{"2026-12-31", "2026-12", false, true}, // last day: this month
		{"2028-02-29", "2028-02", false, true}, // leap year
		{"2027-01-01", "2026-12", true, true},  // catch up last month
		{"2027-01-03", "2026-12", true, true},
		{"2027-01-04", "", false, false},
		{"2026-12-30", "", false, false},
	}
	for _, tt := range tests {
		day, catchUp, ok := monthlyTarget(d(tt.today))
		if ok != tt.ok || catchUp != tt.catchUp || (ok && day.Format("2006-01") != tt.wantMonth) {
			t.Errorf("monthlyTarget(%s) = %s, %v, %v; want %s, %v, %v",
				tt.today, day.Format("2006-01-02"), catchUp, ok, tt.wantMonth, tt.catchUp, tt.ok)
		}
	}
}
