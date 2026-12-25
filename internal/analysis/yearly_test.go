package analysis

import (
	"strings"
	"testing"
)

func TestCoverageStart(t *testing.T) {
	cases := []struct {
		monthly []int
		last    int
		want    int
	}{
		{[]int{423, 190, 499, 466, 476, 1021, 4458, 9511, 11731, 9452, 8721, 8530}, 11, 6}, // sparse first half
		{[]int{900, 800, 1000, 950, 0, 0, 0, 0, 0, 0, 0, 0}, 3, 0},                         // year in progress, all full
		{[]int{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, 11, -1},                                // nothing at all
		{[]int{5000, 300, 5000, 5000, 0, 0, 0, 0, 0, 0, 0, 0}, 3, 2},                       // a gap breaks it
	}
	for _, c := range cases {
		if got := coverageStart(c.monthly, c.last); got != c.want {
			t.Errorf("coverageStart(%v, %d) = %d, want %d", c.monthly, c.last, got, c.want)
		}
	}
}

func sampleYear() *YearReview {
	y := &YearReview{Year: 2026}
	y.Me.UID, y.Me.Name = 42, "小王"
	y.Messages = YearMsgs{Sent: 3935, Chars: 188864, Images: 327, Files: 127, ActiveDays: 143}
	y.Mentions = YearAt{OfMe: 633, Replied: 443, MedianMinutes: 4, ReplyRate: 0.69}
	y.Social = YearSocial{People: 104, Groups: 74, Projects: 3}
	y.Rhythm = YearRhythm{LateNights: 13, WeekendDays: 20, LongestStreak: 20}
	y.Meetings = YearMeet{Available: true, Count: 243, Minutes: 24285}
	y.Leave = YearLeave{Days: 25}
	y.Titles = YearTitles(y)
	return y
}

func TestYearTitles(t *testing.T) {
	y := sampleYear()
	if len(y.Titles) != 4 || y.Titles[0].Key != "needed" {
		t.Fatalf("titles: %+v", y.Titles)
	}
	for _, ti := range y.Titles {
		if ti.Name == "" || ti.Why == "" {
			t.Fatalf("empty title: %+v", ti)
		}
	}
	quiet := &YearReview{Year: 2026}
	if ts := YearTitles(quiet); len(ts) != 1 || ts[0].Key != "keep" {
		t.Fatalf("everyone gets a title: %+v", ts)
	}
	y.Mentions.ReplyRate = 0.8
	if ts := YearTitles(y); ts[0].Key != "fast" || ts[0].Why != "被 @ 后一般 4 分钟内回复" {
		t.Fatalf("fast replier: %+v", ts[0])
	}
	// Fast replies only count with enough @s and a decent reply rate.
	few := &YearReview{Mentions: YearAt{OfMe: 10, ReplyRate: 1, MedianMinutes: 1}}
	for _, ti := range YearTitles(few) {
		if ti.Key == "fast" {
			t.Fatal("fast title from 10 mentions")
		}
	}
}

func TestTemplateLetter(t *testing.T) {
	y := sampleYear()
	l := TemplateLetter(y)
	if !strings.Contains(l, "被 @ 的 633 次") || !strings.Contains(l, "2027") || !strings.Contains(l, "辛苦了") {
		t.Errorf("letter: %s", l)
	}
	if strings.Contains(l, "小王") || strings.Contains(l, "\n") || len([]rune(l)) > 60 {
		t.Errorf("one sentence, no names (it goes on the share image): %s", l)
	}
	for _, bad := range []string{"加班", "熬夜", "拼"} {
		if strings.Contains(l, bad) {
			t.Errorf("letter praises long hours (%q): %s", bad, l)
		}
	}
	if TemplateLetter(y) != l {
		t.Fatal("letter must be stable for the same person and year")
	}
	calm := sampleYear()
	calm.Rhythm = YearRhythm{}
	if strings.Contains(TemplateLetter(calm), "辛苦了") {
		t.Fatal("no late-night line without late nights")
	}
	if l := TemplateLetter(&YearReview{Year: 2026}); !strings.Contains(l, "2027") {
		t.Fatalf("empty-year letter: %s", l)
	}
}

func TestMedianAndClock(t *testing.T) {
	if m := median([]int{560, 600, 580}); m != 580 {
		t.Fatalf("median = %d", m)
	}
	if hhmm(24*60+34) != "00:34" || hhmm(9*60+5) != "09:05" {
		t.Fatal("hhmm")
	}
}

func TestWanChars(t *testing.T) {
	for n, want := range map[int]string{8000: "8000 字", 10000: "1 万字", 188864: "18.9 万字"} {
		if got := wanChars(n); got != want {
			t.Errorf("wanChars(%d) = %q, want %q", n, got, want)
		}
	}
}
