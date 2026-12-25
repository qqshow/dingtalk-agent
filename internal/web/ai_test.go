package web

import (
	"strings"
	"testing"

	"github.com/qqshow/dingtalk-agent/internal/ai"
	"github.com/qqshow/dingtalk-agent/internal/config"
)

func strp(s string) *string { return &s }

func TestMergeReportPrompts(t *testing.T) {
	c, err := aiInput{DailyPrompt: strp("  只写三段：完成、计划、风险\r\n"), WeeklyPrompt: strp(ai.DefaultWeeklyFormat + "\n")}.
		merge(config.AIConfig{WeeklyPrompt: "old"})
	if err != nil {
		t.Fatal(err)
	}
	if c.DailyPrompt != "只写三段：完成、计划、风险" {
		t.Errorf("DailyPrompt = %q", c.DailyPrompt)
	}
	// Saving the unchanged default stores nothing, so later default changes apply.
	if c.WeeklyPrompt != "" {
		t.Errorf("WeeklyPrompt = %q, want empty", c.WeeklyPrompt)
	}

	// Not sent → kept.
	c2, err := aiInput{}.merge(c)
	if err != nil || c2.DailyPrompt != c.DailyPrompt {
		t.Errorf("prompt not kept when omitted: %q, %v", c2.DailyPrompt, err)
	}

	if _, err := (aiInput{DailyPrompt: strp(strings.Repeat("字", maxPromptChars+1))}).merge(c); err == nil {
		t.Error("over-long prompt accepted")
	}
}

func TestMergeMonthly(t *testing.T) {
	on := true
	c, err := aiInput{MonthlyEnabled: &on, MonthlyPrompt: strp("按 OKR 写")}.merge(config.AIConfig{})
	if err != nil || !c.MonthlyEnabled || c.MonthlyPrompt != "按 OKR 写" {
		t.Fatalf("merge = %+v, %v", c, err)
	}
	c, err = aiInput{MonthlyPrompt: strp(ai.DefaultMonthlyFormat)}.merge(c)
	if err != nil || c.MonthlyPrompt != "" {
		t.Fatalf("default monthly prompt stored as %q, %v", c.MonthlyPrompt, err)
	}
}
