package analysis

import (
	"fmt"
	"hash/fnv"
	"sort"
	"strings"
)

// Titles and the built-in letter turn the numbers into a few warm words.
// They work offline; the AI letter replaces the letter when configured.
// Long hours are never praised as such: late nights and weekends get care,
// not applause.

type titleRule struct {
	key, name string
	value     func(*YearReview) float64
	need      float64 // value that earns the title
	why       func(*YearReview) string
}

var titleRules = []titleRule{
	{"meetings", "会议掌舵人", func(y *YearReview) float64 { return float64(y.Meetings.Count) }, 150,
		func(y *YearReview) string {
			return fmt.Sprintf("全年 %d 场会议，约 %d 小时", y.Meetings.Count, y.Meetings.Minutes/60)
		}},
	{"writer", "码字达人", func(y *YearReview) float64 { return float64(y.Messages.Chars) }, 100000,
		func(y *YearReview) string { return "敲下 " + wanChars(y.Messages.Chars) }},
	{"hub", "沟通枢纽", func(y *YearReview) float64 { return float64(y.Social.People) }, 80,
		func(y *YearReview) string { return fmt.Sprintf("和 %d 位同事打过交道", y.Social.People) }},
	{"needed", "大家的依靠", func(y *YearReview) float64 { return float64(y.Mentions.OfMe) }, 300,
		func(y *YearReview) string { return fmt.Sprintf("被 @ 了 %d 次", y.Mentions.OfMe) }},
	{"fast", "及时雨", func(y *YearReview) float64 {
		if y.Mentions.OfMe < 30 || y.Mentions.ReplyRate < 0.7 {
			return 0
		}
		return 15 / float64(max(y.Mentions.MedianMinutes, 1))
	}, 1, func(y *YearReview) string {
		return fmt.Sprintf("被 @ 后一般 %s内回复", minutesText(y.Mentions.MedianMinutes))
	}},
	{"multi", "多线程高手", func(y *YearReview) float64 { return float64(y.Social.Groups) }, 50,
		func(y *YearReview) string { return fmt.Sprintf("活跃在 %d 个群里", y.Social.Groups) }},
	{"projects", "项目操盘手", func(y *YearReview) float64 { return float64(y.Social.Projects) }, 8,
		func(y *YearReview) string { return fmt.Sprintf("参与 %d 个项目", y.Social.Projects) }},
	{"steady", "稳定输出", func(y *YearReview) float64 { return float64(y.Rhythm.LongestStreak) }, 14,
		func(y *YearReview) string { return fmt.Sprintf("连续 %d 天在线", y.Rhythm.LongestStreak) }},
	{"visual", "一图胜千言", func(y *YearReview) float64 { return float64(y.Messages.Images) }, 300,
		func(y *YearReview) string { return fmt.Sprintf("发出 %d 张图片", y.Messages.Images) }},
	{"library", "移动资料库", func(y *YearReview) float64 { return float64(y.Messages.Files) }, 100,
		func(y *YearReview) string { return fmt.Sprintf("分享 %d 个文件", y.Messages.Files) }},
	{"closer", "事事有回音", func(y *YearReview) float64 { return float64(y.Agent.TodosDone) }, 50,
		func(y *YearReview) string { return fmt.Sprintf("完成 %d 项待办", y.Agent.TodosDone) }},
}

// YearTitles returns the titles earned, the most convincing first (at most 4).
// Everyone gets at least one.
func YearTitles(y *YearReview) []Title {
	type scored struct {
		t Title
		r float64
	}
	var got []scored
	for _, r := range titleRules {
		if v := r.value(y); v >= r.need {
			got = append(got, scored{Title{r.key, r.name, r.why(y)}, v / r.need})
		}
	}
	sort.SliceStable(got, func(i, j int) bool { return got[i].r > got[j].r })
	out := []Title{}
	for i, g := range got {
		if i == 4 {
			break
		}
		out = append(out, g.t)
	}
	if len(out) == 0 {
		why := "认真对待每一件事"
		if y.Messages.ActiveDays > 0 {
			why = fmt.Sprintf("%d 个在线的日子，每一天都算数", y.Messages.ActiveDays)
		}
		out = append(out, Title{"keep", "踏实前行", why})
	}
	return out
}

// TemplateLetter is the built-in one-sentence message, used when no AI is
// set up. No names: it goes on the share image. The wording is stable for a
// given person and year.
func TemplateLetter(y *YearReview) string {
	h := fnv.New32a()
	fmt.Fprintf(h, "%d-%d", y.Year, y.Me.UID)
	seed := int(h.Sum32())
	pick := func(opts ...string) string { return opts[seed%len(opts)] }
	next := y.Year + 1

	var head string
	switch {
	case y.Mentions.OfMe >= 100:
		head = fmt.Sprintf("被 @ 的 %d 次，是大家对你的信任", y.Mentions.OfMe)
	case y.Messages.Chars >= 50000:
		head = fmt.Sprintf("敲下的 %s，每一句都在把事情往前推", wanChars(y.Messages.Chars))
	case y.Meetings.Count >= 50:
		head = fmt.Sprintf("%d 场会议里，有你推动的每一个结论", y.Meetings.Count)
	case y.Social.People >= 30:
		head = fmt.Sprintf("和 %d 位同事并肩，你让很多事变得更顺", y.Social.People)
	default:
		head = "认真走过的每一天，都算数"
	}
	tail := pick(fmt.Sprintf("%d，愿你忙而有序，事事有回音。", next),
		fmt.Sprintf("%d，继续发光，也记得好好休息。", next),
		fmt.Sprintf("%d，愿所有努力都有好结果。", next))
	if y.Rhythm.LateNights >= 10 || y.Rhythm.WeekendDays >= 20 {
		tail = fmt.Sprintf("辛苦了，%d 记得把更多夜晚和周末留给自己。", next)
	}
	return head + "；" + tail
}

// wanChars writes a character count the Chinese way: "18.9 万字", "8000 字".
func wanChars(n int) string {
	if n < 10000 {
		return fmt.Sprintf("%d 字", n)
	}
	s := fmt.Sprintf("%.1f", float64(n)/10000)
	return strings.TrimSuffix(s, ".0") + " 万字"
}

func minutesText(m int) string {
	switch {
	case m < 1:
		return "1 分钟"
	case m < 60:
		return fmt.Sprintf("%d 分钟", m)
	default:
		return fmt.Sprintf("%.1f 小时", float64(m)/60)
	}
}
