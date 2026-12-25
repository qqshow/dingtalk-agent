package ai

import (
	"fmt"
	"sort"
	"strings"

	"github.com/qqshow/dingtalk-agent/internal/agentdb"
	"github.com/qqshow/dingtalk-agent/internal/analysis"
	"github.com/qqshow/dingtalk-agent/internal/store"
	"github.com/qqshow/dingtalk-agent/internal/textutil"
)

// The system prompts have two parts. The protocol (JSON shape, item
// extraction rules) is fixed because the results are parsed and stored; the
// format part says how to write the report and can be replaced by the user
// (config.AIConfig.DailyPrompt / WeeklyPrompt) to match their own template.

const dailyProtocol = `你是用户的工作助理。用户会给你他某一天的钉钉工作数据（统计、日程、与他相关的聊天记录摘要）以及他现有的未完成事项。
请据此写日报、找出需要他重点关注的事、提取新的待办和待跟踪事项，并判断现有事项的进展。

只输出一个 JSON 对象，不要输出任何其他文字，格式如下：
{
  "summary": "日报全文（Markdown）",
  "focus": ["需要重点关注的事项，每项一句话，按紧急程度排序"],
  "new_items": [
    {"kind": "todo 或 follow_up", "title": "动词开头、可执行的标题", "detail": "背景和原话摘录",
     "owner": "负责人姓名", "due": "YYYY-MM-DD，消息里提到截止时间才写，否则为空字符串",
     "priority": "high、medium 或 low", "conv_title": "来源会话名称，必须与摘要中的会话名完全一致"}
  ],
  "todo_updates": [
    {"id": 现有事项编号, "suggest": "done 或 dropped", "reason": "依据，引用聊天中的关键内容"}
  ]
}`

const dailyRules = `提取事项（new_items）的规则：
- kind="todo"：需要我亲自完成的事（别人请我做的、我承诺要做的、会议中分给我的）。
- kind="follow_up"：需要我跟踪或催办的事（我安排给别人的、别人承诺会回复我的、等待外部结果的）。
- 不要提取闲聊、通知、机器人消息、已经解决的问题；钉钉审批待办已在钉钉中跟踪，不要重复创建。
- 与现有未完成事项重复的不要再提取。

判断现有事项（todo_updates）的规则：
- 只有聊天记录明确显示已完成（例如对方确认收到、我说已经发了、问题已解决）才建议 done；明确取消或不再需要才建议 dropped。
- 没有明确依据的不要列出。你的建议需要用户确认后才会生效。`

// DefaultDailyFormat is how the daily report is written unless the user set their own.
const DefaultDailyFormat = `日报（summary）使用中文 Markdown，包含以下小节（没有内容的小节写“无”）：
## 今日概览
消息量、互动人数、参与的群/项目数、会议数和会议时长。直接使用数据中的统计数字，不要自己数。
## 今日会议
逐个列出会议，结合相关聊天说明结论或后续动作；看不出结论的如实写“聊天中未见结论”。
## 项目进展
按项目/群归纳关键进展、决定和风险，每项 1-3 句，注明群名。
## 团队日志
数据中有「收到的工作日志」时，按提交人各用 1-2 句归纳完成了什么、遇到的问题和明日计划，并指出需要我协调或决策的地方；没有则写“无”。
## 需要我重点关注
@我且未回复的、等待我回复的单聊、领导/客户的要求、临近截止的、出现问题或风险的事项、未处理的审批、未回复的会议邀请，以及「公司公告」中需要我配合或有截止时间的要求。按紧急程度排序。
## 我今天做了什么
根据我发送的消息和参加的会议归纳。
## 明日安排
列出明日日程；再结合未完成事项的截止日期和优先级，给出明天的时间安排建议（哪个时段做什么、会前要准备什么）。`

const weeklyProtocol = `你是用户的工作助理。用户会给你他一周的钉钉工作统计、每天的日报、事项变化和下周日程。请写一份周报。

只输出一个 JSON 对象，不要输出任何其他文字，格式如下：
{
  "summary": "周报全文（Markdown）",
  "focus": ["下周需要重点关注的事项，每项一句话，按重要程度排序"]
}`

// DefaultWeeklyFormat is how the weekly report is written unless the user set their own.
const DefaultWeeklyFormat = `周报（summary）使用中文 Markdown，包含以下小节（没有内容的小节写“无”）：
## 本周概览
消息量、互动人数、参与的群/项目数、会议数和会议时长。直接使用统计数字，不要自己数。
## 项目进展与风险
按项目归纳本周的进展、关键决定和风险。
## 重要会议与结论
## 本周完成
## 待处理与待跟踪
仍未完成的事项，标出已逾期或临近截止的。
## 下周安排
结合下周日程和未完成事项，给出下周的工作安排建议和需要提前准备的事。`

const weeklyRules = `某天没有日报时，只根据统计数字和事项变化概括，不要编造细节。`

const monthlyProtocol = `你是用户的工作助理。用户会给你他一个月的钉钉工作统计、这个月的周报（缺周报的周给出当周日报）、事项变化和下月日程。请写一份月报。

只输出一个 JSON 对象，不要输出任何其他文字，格式如下：
{
  "summary": "月报全文（Markdown）",
  "focus": ["下个月需要重点关注的事项，每项一句话，按重要程度排序"]
}`

// DefaultMonthlyFormat is how the monthly report is written unless the user set their own.
const DefaultMonthlyFormat = `月报（summary）使用中文 Markdown，包含以下小节（没有内容的小节写“无”）：
## 本月概览
消息量、互动人数、参与的群/项目数、会议数和会议时长。直接使用统计数字，不要自己数。
## 重点工作与成果
按项目归纳本月完成的主要工作、取得的成果和关键决定，每个项目 2-4 句。
## 问题与风险
本月出现的问题、仍未解决的风险，以及需要协调或决策的事。
## 重要会议与结论
## 待处理与待跟踪
仍未完成的事项，标出已逾期或临近截止的。
## 下月计划
结合下月日程和未完成事项，给出下个月的工作重点和需要提前准备的事。`

const monthlyRules = `某周既没有周报也没有日报时，只根据统计数字和事项变化概括，不要编造细节。`

// formatSection wraps the report-writing instructions. A custom format may
// ask for anything, but the answer must still be the JSON object above.
func formatSection(kind, custom, def string) string {
	f := strings.TrimSpace(custom)
	if f == "" {
		return def
	}
	return "以下是用户自定义的" + kind + "写法要求，summary 字段的内容按它来写（仍然只输出上面的 JSON 对象）：\n" + f
}

func dailySystem(custom string) string {
	return dailyProtocol + "\n\n" + formatSection("日报", custom, DefaultDailyFormat) + "\n\n" + dailyRules
}

func monthlySystem(custom string) string {
	return monthlyProtocol + "\n\n" + formatSection("月报", custom, DefaultMonthlyFormat) + "\n\n" + monthlyRules
}

func weeklySystem(custom string) string {
	return weeklyProtocol + "\n\n" + formatSection("周报", custom, DefaultWeeklyFormat) + "\n\n" + weeklyRules
}

func todoLine(t agentdb.Todo) string {
	kind := "待办"
	if t.Kind == "follow_up" {
		kind = "待跟踪"
	}
	prio := map[string]string{"high": "高", "medium": "中", "low": "低"}[t.Priority]
	var meta []string
	meta = append(meta, kind, prio+"优先级")
	if t.Due != "" {
		meta = append(meta, "截止 "+t.Due+dueNote(t))
	}
	if t.Owner != "" {
		meta = append(meta, "负责人 "+t.Owner)
	}
	if t.ConvTitle != "" {
		meta = append(meta, "来源 "+t.ConvTitle)
	}
	if t.SourceDate != "" {
		meta = append(meta, "提出于 "+t.SourceDate)
	}
	line := fmt.Sprintf("- [#%d] %s（%s）", t.ID, t.Title, strings.Join(meta, "，"))
	if d := strings.TrimSpace(t.Detail); d != "" {
		line += "\n  " + textutil.Snippet(d, 160)
	}
	return line
}

// dueNote marks open todos that are overdue or due soon.
func dueNote(t agentdb.Todo) string {
	switch t.DueState {
	case agentdb.DueOverdue:
		return fmt.Sprintf("（已逾期 %d 天）", -t.DueDays)
	case agentdb.DueToday:
		return "（今天到期）"
	case agentdb.DueSoon:
		return fmt.Sprintf("（%d 天后到期）", t.DueDays)
	}
	return ""
}

// dailyUserPrompt is the data part of the daily request.
func dailyUserPrompt(date string, open []agentdb.Todo, digestMD string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "日报日期：%s\n\n", date)
	b.WriteString("## 现有未完成事项（判断进展时用 [#编号] 中的数字作为 id）\n")
	if len(open) == 0 {
		b.WriteString("无\n")
	}
	for _, t := range open {
		b.WriteString(todoLine(t))
		b.WriteString("\n")
	}
	b.WriteString("\n")
	b.WriteString(digestMD)
	return b.String()
}

// weeklyInput is everything the weekly report is built from; no raw chat.
type weeklyInput struct {
	From, To  string
	Report    *analysis.Report
	Summaries map[string]*agentdb.Summary // by date
	Days      []string
	Todos     []agentdb.Todo
	NextWeek  []store.Event
	NextLabel string
}

func weeklyUserPrompt(w weeklyInput) string {
	var b strings.Builder
	r := w.Report
	fmt.Fprintf(&b, "周报区间：%s 至 %s\n\n## 本周统计\n", w.From, w.To)
	t := r.Totals
	fmt.Fprintf(&b, "- 消息 %d 条（我发送 %d / 收到 %d），活跃会话 %d 个（单聊 %d、群 %d）\n",
		t.Messages, t.SentByMe, t.Received, t.ActiveConversations, t.ActiveSingleChats, t.ActiveGroups)
	fmt.Fprintf(&b, "- 互动 %d 人，参与群 %d 个，参与项目 %d 个\n", r.People.Count, r.Groups.InvolvedCount, r.Projects.InvolvedCount)
	if r.Calendar.Available {
		fmt.Fprintf(&b, "- 会议 %d 个，共 %d 分钟\n", r.Calendar.MeetingCount, r.Calendar.MeetingMinutes)
	}
	var projects []string
	for _, g := range r.Projects.List {
		if g.Involved {
			projects = append(projects, fmt.Sprintf("%s（%d 条，我 %d 条）", g.Title, g.Messages, g.MyMessages))
		}
	}
	if len(projects) > 0 {
		fmt.Fprintf(&b, "- 参与的项目群：%s\n", strings.Join(projects, "、"))
	}
	if r.Calendar.Available && len(r.Calendar.Meetings) > 0 {
		b.WriteString("\n## 本周会议\n")
		for _, e := range r.Calendar.Meetings {
			fmt.Fprintf(&b, "- %s %s（%d 分钟）\n", e.StartStr, e.Subject, e.Minutes)
		}
	}

	b.WriteString("\n## 每日日报\n")
	for _, d := range w.Days {
		s := w.Summaries[d]
		if s == nil {
			fmt.Fprintf(&b, "\n### %s\n（没有日报）\n", d)
			continue
		}
		fmt.Fprintf(&b, "\n### %s\n%s\n", d, strings.TrimSpace(s.Summary))
	}

	var done, open, dropped []string
	for _, td := range w.Todos {
		switch td.Status {
		case "done":
			done = append(done, todoLine(td))
		case "dropped":
			dropped = append(dropped, todoLine(td))
		default:
			open = append(open, todoLine(td))
		}
	}
	section := func(title string, lines []string) {
		fmt.Fprintf(&b, "\n## %s\n", title)
		if len(lines) == 0 {
			b.WriteString("无\n")
			return
		}
		b.WriteString(strings.Join(lines, "\n"))
		b.WriteString("\n")
	}
	section("本周完成的事项", done)
	section("仍未完成的事项", open)
	section("本周放弃的事项", dropped)

	fmt.Fprintf(&b, "\n## 下周日程（%s）\n", w.NextLabel)
	if len(w.NextWeek) == 0 {
		b.WriteString("无\n")
	}
	for _, e := range w.NextWeek {
		when := e.StartStr
		if e.AllDay {
			when = e.StartStr[:10] + " 全天"
		}
		fmt.Fprintf(&b, "- %s %s\n", when, e.Subject)
	}
	return b.String()
}

// monthlyWeek is one week of the month: its weekly report, or the daily
// reports of the days that fall in the month when there is none.
type monthlyWeek struct {
	Label  string           // "2026-12-01 ~ 2026-12-07"
	Weekly *agentdb.Summary // nil when the week has no weekly report
	Days   []string
	Daily  map[string]*agentdb.Summary
}

// monthlyInput is everything the monthly report is built from; no raw chat.
type monthlyInput struct {
	From, To  string
	Report    *analysis.Report
	Weeks     []monthlyWeek
	Todos     []agentdb.Todo
	NextMonth []store.Event
	NextLabel string
	MaxChars  int // budget for the weekly/daily report texts
}

// clip shortens s to n runes, keeping line breaks (Markdown).
func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		return strings.TrimSpace(string(r[:n])) + "…（已截断）"
	}
	return s
}

func monthlyUserPrompt(m monthlyInput) string {
	var b strings.Builder
	r := m.Report
	fmt.Fprintf(&b, "月报区间：%s 至 %s\n\n## 本月统计\n", m.From, m.To)
	t := r.Totals
	fmt.Fprintf(&b, "- 消息 %d 条（我发送 %d / 收到 %d），活跃会话 %d 个（单聊 %d、群 %d）\n",
		t.Messages, t.SentByMe, t.Received, t.ActiveConversations, t.ActiveSingleChats, t.ActiveGroups)
	fmt.Fprintf(&b, "- 互动 %d 人，参与群 %d 个，参与项目 %d 个\n", r.People.Count, r.Groups.InvolvedCount, r.Projects.InvolvedCount)
	if r.Calendar.Available {
		fmt.Fprintf(&b, "- 会议 %d 个，共 %d 分钟\n", r.Calendar.MeetingCount, r.Calendar.MeetingMinutes)
	}
	var projects []string
	for _, g := range r.Projects.List {
		if g.Involved {
			projects = append(projects, fmt.Sprintf("%s（%d 条，我 %d 条）", g.Title, g.Messages, g.MyMessages))
		}
	}
	if len(projects) > 0 {
		fmt.Fprintf(&b, "- 参与的项目群：%s\n", strings.Join(projects, "、"))
	}
	if r.Calendar.Available && len(r.Calendar.Meetings) > 0 {
		b.WriteString("\n## 本月会议\n")
		for i, e := range r.Calendar.Meetings {
			if i == 80 {
				fmt.Fprintf(&b, "- ……另有 %d 个会议\n", len(r.Calendar.Meetings)-i)
				break
			}
			fmt.Fprintf(&b, "- %s %s（%d 分钟）\n", e.StartStr, e.Subject, e.Minutes)
		}
	}

	// A month of reports can be long: share the budget evenly when needed.
	var texts int
	pieces := 0
	for _, w := range m.Weeks {
		if w.Weekly != nil {
			texts += len([]rune(w.Weekly.Summary))
			pieces++
			continue
		}
		for _, d := range w.Days {
			if s := w.Daily[d]; s != nil {
				texts += len([]rune(s.Summary))
				pieces++
			}
		}
	}
	per := 1 << 30
	if m.MaxChars > 0 && texts > m.MaxChars && pieces > 0 {
		per = max(m.MaxChars/pieces, 400)
	}

	b.WriteString("\n## 每周情况\n")
	for _, w := range m.Weeks {
		fmt.Fprintf(&b, "\n### %s\n", w.Label)
		if w.Weekly != nil {
			b.WriteString("（周报）\n")
			b.WriteString(clip(w.Weekly.Summary, per))
			b.WriteString("\n")
			continue
		}
		wrote := false
		for _, d := range w.Days {
			if s := w.Daily[d]; s != nil {
				fmt.Fprintf(&b, "\n#### %s 日报\n%s\n", d, clip(s.Summary, per))
				wrote = true
			}
		}
		if !wrote {
			b.WriteString("（没有周报和日报）\n")
		}
	}

	// A month collects many items: one line each, no details, capped.
	var done, open, dropped []string
	for _, td := range m.Todos {
		line, _, _ := strings.Cut(todoLine(td), "\n")
		switch td.Status {
		case "done":
			done = append(done, line)
		case "dropped":
			dropped = append(dropped, line)
		default:
			open = append(open, line)
		}
	}
	section := func(title string, lines []string) {
		fmt.Fprintf(&b, "\n## %s\n", title)
		if len(lines) == 0 {
			b.WriteString("无\n")
			return
		}
		if len(lines) > monthlyMaxItems {
			b.WriteString(strings.Join(lines[:monthlyMaxItems], "\n"))
			fmt.Fprintf(&b, "\n- ……另有 %d 项\n", len(lines)-monthlyMaxItems)
			return
		}
		b.WriteString(strings.Join(lines, "\n"))
		b.WriteString("\n")
	}
	section("本月完成的事项", done)
	section("仍未完成的事项", byUrgency(open, m.Todos))
	section("本月放弃的事项", dropped)

	fmt.Fprintf(&b, "\n## 下月日程（%s）\n", m.NextLabel)
	if len(m.NextMonth) == 0 {
		b.WriteString("无\n")
	}
	for i, e := range m.NextMonth {
		if i == 60 {
			fmt.Fprintf(&b, "- ……另有 %d 个日程\n", len(m.NextMonth)-i)
			break
		}
		when := e.StartStr
		if e.AllDay {
			when = e.StartStr[:10] + " 全天"
		}
		fmt.Fprintf(&b, "- %s %s\n", when, e.Subject)
	}
	return b.String()
}

const monthlyMaxItems = 80

// byUrgency orders the open-item lines so the cap keeps what matters most:
// overdue and due soon first, then by priority.
func byUrgency(lines []string, todos []agentdb.Todo) []string {
	rank := map[string]int{}
	prio := map[string]int{"high": 0, "medium": 1, "low": 2}
	for _, t := range todos {
		if t.Status != "open" && t.Status != "" {
			continue
		}
		line, _, _ := strings.Cut(todoLine(t), "\n")
		r := 30 + prio[t.Priority]*10
		switch t.DueState {
		case agentdb.DueOverdue:
			r = 0
		case agentdb.DueToday:
			r = 1
		case agentdb.DueSoon:
			r = 2
		}
		rank[line] = r
	}
	out := append([]string(nil), lines...)
	sort.SliceStable(out, func(i, j int) bool { return rank[out[i]] < rank[out[j]] })
	return out
}
