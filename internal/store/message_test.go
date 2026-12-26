package store

import (
	"encoding/json"
	"testing"
)

// cardContent builds a message content column holding one attachment whose
// extension is the given fields, encoded as a JSON string the way DingTalk
// stores it.
func cardContent(t *testing.T, ext map[string]any) map[string]any {
	t.Helper()
	b, err := json.Marshal(ext)
	if err != nil {
		t.Fatal(err)
	}
	return map[string]any{"attachments": []any{map[string]any{"type": 300, "extension": string(b)}}}
}

func TestParseWorkCard(t *testing.T) {
	form, _ := json.Marshal([]map[string]string{
		{"k": "今日工作内容：", "v": "1 主备切换测试\r\n2 修复节点掉线"},
		{"k": "明日工作安排：", "v": ""},
		{"k": "需协调：", "v": "无"},
	})
	for _, tc := range []struct {
		name   string
		ext    map[string]any
		want   string
		isCard bool
	}{
		{
			name:   "report with form",
			ext:    map[string]any{"h_tl": "日志", "b_tl": "王斌的日报", "b_form": string(form)},
			want:   "【日志】王斌的日报\n今日工作内容： 1 主备切换测试\n2 修复节点掉线\n需协调： 无",
			isCard: true,
		},
		{
			name: "notice with body",
			ext: map[string]any{"h_tl": "公告", "b_tl": "关于财务封账的通知", "b_content": "封账时间：12月15日",
				"author": "航天壹进制", "b_file_count": "2"},
			want:   "【公告】关于财务封账的通知\n封账时间：12月15日",
			isCard: true,
		},
		{
			name:   "voice has no card fields",
			ext:    map[string]any{"duration": "3"},
			isCard: false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			card := parseWorkCard(cardContent(t, tc.ext))
			got := ""
			if card != nil {
				got = card.Text()
			}
			if (card != nil) != tc.isCard || got != tc.want {
				t.Errorf("parseWorkCard() = %q, card %v; want %q, %v", got, card != nil, tc.want, tc.isCard)
			}
		})
	}
}

func TestParseMessageWorkCard(t *testing.T) {
	s := &Snapshot{}
	raw, _ := json.Marshal(cardContent(t, map[string]any{"h_tl": "考勤打卡", "b_tl": "你有一次缺卡已改为正常"}))
	m := s.parseMessage(1, "c", 2, 0, CTWorkCard, string(raw), 0, "", "", false)
	if m.Text != "【考勤打卡】你有一次缺卡已改为正常" || m.ContentTypeName != "工作通知" {
		t.Errorf("card: text %q, type %q", m.Text, m.ContentTypeName)
	}
	m = s.parseMessage(1, "c", 2, 0, CTWorkCard, `{"attachments":[]}`, 0, "", "", false)
	if m.Text != "[语音]" || m.ContentTypeName != "语音" {
		t.Errorf("voice: text %q, type %q", m.Text, m.ContentTypeName)
	}
}

func TestReportAuthorKind(t *testing.T) {
	for _, tc := range []struct{ title, author, kind string }{
		{"王斌的日报", "王斌", "日报"},
		{"赵宇的周报（第48周）", "赵宇", "周报（第48周）"},
		{"项目月报", "", "项目月报"},
	} {
		a, k := reportAuthorKind(tc.title)
		if a != tc.author || k != tc.kind {
			t.Errorf("reportAuthorKind(%q) = %q, %q; want %q, %q", tc.title, a, k, tc.author, tc.kind)
		}
	}
}

func TestNoticeFromMessage(t *testing.T) {
	card := parseWorkCard(cardContent(t, map[string]any{"h_tl": "公告", "b_tl": "封账通知",
		"b_content": "12月15日封账", "author": "财务部", "b_file_count": "2"}))
	n, ok := NoticeFromMessage(&Message{ID: 7, CID: "c", CreatedAtStr: "2026-12-01 09:00:00", Card: card})
	if !ok || n.Title != "封账通知" || n.Author != "财务部" || n.Files != 2 || n.Body != "12月15日封账" || n.MsgID != 7 {
		t.Errorf("notice = %+v, %v", n, ok)
	}
	report := parseWorkCard(cardContent(t, map[string]any{"h_tl": "日志", "b_tl": "王斌的日报"}))
	if _, ok := NoticeFromMessage(&Message{Card: report}); ok {
		t.Error("a 日志 card is not a notice")
	}
}

func TestParseInteractiveCardMarkdown(t *testing.T) {
	s := &Snapshot{}
	// 家校本-style card: the extension is a JSON string holding the markdown.
	ext, _ := json.Marshal(map[string]any{
		"interactiveCardLastMessage": "[家校本] 12月25日语文",
		"markdown":                   "### 12月25日语文\n复习三单元\n完成1、2复习单\n> ###### 王老师 发布于 12-25 17:00",
		"deadline":                   "2026-12-26 08:00",
	})
	raw, _ := json.Marshal(map[string]any{"attachments": []any{map[string]any{"type": 2900, "extension": string(ext)}}})
	m := s.parseMessage(1, "c", 2, 0, 2900, string(raw), 0, "", "", false)
	want := "[家校本] 12月25日语文\n### 12月25日语文\n复习三单元\n完成1、2复习单"
	if m.Text != want {
		t.Errorf("text = %q, want %q", m.Text, want)
	}
	if m.CardData["deadline"] != "2026-12-26 08:00" {
		t.Errorf("card_data = %v", m.CardData)
	}

	// Without markdown the summary line is kept as before.
	ext, _ = json.Marshal(map[string]any{"searchDesc": "投票：周五聚餐"})
	raw, _ = json.Marshal(map[string]any{"attachments": []any{map[string]any{"extension": string(ext)}}})
	if m = s.parseMessage(1, "c", 2, 0, 2950, string(raw), 0, "", "", false); m.Text != "投票：周五聚餐" {
		t.Errorf("no markdown: text = %q", m.Text)
	}

	// An unknown type falls back to the markdown instead of an empty text.
	ext, _ = json.Marshal(map[string]any{"title": "作业", "markdown": "背诵古诗"})
	raw, _ = json.Marshal(map[string]any{"attachments": []any{map[string]any{"extension": string(ext)}}})
	if m = s.parseMessage(1, "c", 2, 0, 4321, string(raw), 0, "", "", false); m.Text != "背诵古诗" || m.CardData["title"] != "作业" {
		t.Errorf("unknown type: text = %q, card_data = %v", m.Text, m.CardData)
	}
	// Known types do not carry card_data.
	if m = s.parseMessage(1, "c", 2, 0, CTText, `{"text":"hi"}`, 0, "", "", false); m.CardData != nil {
		t.Errorf("text message has card_data")
	}
}

func TestAppLinksKeepLabel(t *testing.T) {
	s := &Snapshot{}
	md := "#### 昨天收到的1篇公告还未阅读，赶紧去看看吧\n" +
		"[公司2027年元旦放假通知](dingtalk://dingtalkclient/action/openapp?redirect_url=https%3A%2F%2Fapp.dingtalk.com%2Fblackboard%23%2Fdetail%2F817f)\n" +
		"[查看详情](https://example.com/a?b=1) [回复](dtmd://dingtalkclient/sendMessage?content=%E5%A5%BD)" +
		"\n表格：[生态-[POC]项目[695]](dingtalk://dingtalkclient/page/link?url=x)"
	ext, _ := json.Marshal(map[string]any{"markdown": md})
	raw, _ := json.Marshal(map[string]any{"attachments": []any{map[string]any{"extension": string(ext)}}})
	m := s.parseMessage(1, "c", 2, 0, CTRichText, string(raw), 0, "", "", false)
	want := "#### 昨天收到的1篇公告还未阅读，赶紧去看看吧\n公司2027年元旦放假通知\n[查看详情](https://example.com/a?b=1) 回复\n表格：生态-[POC]项目[695]"
	if m.Text != want {
		t.Errorf("text = %q\nwant  %q", m.Text, want)
	}
}
