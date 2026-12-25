package ai

import (
	"strings"
	"testing"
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
