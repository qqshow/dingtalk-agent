package ai

import (
	"testing"
	"time"

	"github.com/qqshow/dingtalk-agent/internal/app"
)

func TestCleanLetter(t *testing.T) {
	for in, want := range map[string]string{
		"<think>想一想</think>\n```text\n# 寄语\n“被需要的每一次，\n都是信任。”\n```": "被需要的每一次，都是信任。",
		"「新的一年，继续发光。」": "新的一年，继续发光。",
	} {
		if got := cleanLetter(in); got != want {
			t.Errorf("cleanLetter(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestReviewSeason(t *testing.T) {
	for d, want := range map[string]int{"2026-12-14": 0, "2026-12-15": 2026, "2026-12-31": 2026, "2027-01-31": 2026, "2027-02-01": 0} {
		day, _ := time.ParseInLocation(time.DateOnly, d, time.Local)
		y, ok := app.ReviewSeason(day)
		if (want == 0) == ok || (ok && y != want) {
			t.Errorf("%s: got %d %v, want %d", d, y, ok, want)
		}
	}
}
