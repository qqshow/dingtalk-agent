package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/qqshow/dingtalk-agent/internal/analysis"
	"github.com/qqshow/dingtalk-agent/internal/app"
)

// The year-end message: one sentence written by the model from the numbers,
// prepared in the background during the review season so the popup opens
// with it. Without an AI the built-in sentence is used.

const yearLetterSystem = `你是用户身边一位温暖、真诚的同事。用户会给你他这一年在钉钉上的工作数据（JSON）。请据此写一句年度寄语。

要求：
- 只写一句话，中文，30 到 60 个字，直接输出这句话本身：不要引号、不要标题、不要解释。
- 从数据里挑一个最有代表性的点（比如被需要、写下的字、开过的会、一起做事的人），说出它的意义，让人觉得被看见；结尾带一点对新一年的祝福或打气。
- 深夜（late_nights）、周末（weekend_days）只能用来表达心疼、提醒休息，绝不能夸奖加班、熬夜或"拼"。
- 不要出现任何人名、群名、公司名，也不要编造数据里没有的事情。这句话会印在分享图上。
- coverage.partial 为 true 时，消息数字只覆盖部分月份，不要说成"全年"。`

// LetterInfo is a stored message.
type LetterInfo struct {
	Year        int    `json:"year"`
	Text        string `json:"text"`
	Source      string `json:"source"` // ai | template
	Model       string `json:"model,omitempty"`
	GeneratedAt string `json:"generated_at,omitempty"`
}

var letterMu sync.Mutex

func (r *Runner) letterPath(year int) string {
	return filepath.Join(r.a.Cfg.DataDir, "year_review", fmt.Sprintf("letter_%d.json", year))
}

// SavedLetter returns the AI message written earlier for year, or nil.
func (r *Runner) SavedLetter(year int) *LetterInfo {
	b, err := os.ReadFile(r.letterPath(year))
	if err != nil {
		return nil
	}
	var l LetterInfo
	if json.Unmarshal(b, &l) != nil || strings.TrimSpace(l.Text) == "" {
		return nil
	}
	return &l
}

// LetterFor is the saved AI message, else the built-in one.
func (r *Runner) LetterFor(y *analysis.YearReview) *LetterInfo {
	if l := r.SavedLetter(y.Year); l != nil {
		return l
	}
	return &LetterInfo{Year: y.Year, Text: analysis.TemplateLetter(y), Source: "template"}
}

// YearLetter asks the model for the message and stores it. Only numbers and
// titles are sent: no names, not even the user's own, and no chat content.
func (r *Runner) YearLetter(ctx context.Context, y *analysis.YearReview) (*LetterInfo, error) {
	c := r.a.Cfg.AI()
	if !c.Ready() {
		return nil, ErrNotReady
	}
	if !letterMu.TryLock() {
		return nil, ErrBusy
	}
	defer letterMu.Unlock()

	data := *y
	data.Me.UID, data.Me.Name = 0, ""
	data.Social.TopPeople, data.Social.TopGroups, data.Mentions.TopBy = nil, nil, nil
	b, _ := json.Marshal(data)
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	out, _, err := r.client(c).Chat(ctx, []Message{{Role: "system", Content: yearLetterSystem},
		{Role: "user", Content: string(b)}}, nil)
	if err != nil {
		return nil, err
	}
	text := cleanLetter(out)
	if n := len([]rune(text)); n < 8 || n > 200 {
		return nil, errors.New("AI 没有写出合适的寄语，请稍后重试")
	}
	l := &LetterInfo{Year: y.Year, Text: text, Source: "ai", Model: c.Model, GeneratedAt: time.Now().Format(time.DateTime)}
	if err := os.MkdirAll(filepath.Dir(r.letterPath(y.Year)), 0o755); err != nil {
		return nil, err
	}
	js, _ := json.MarshalIndent(l, "", "  ")
	if err := os.WriteFile(r.letterPath(y.Year), js, 0o644); err != nil {
		return nil, err
	}
	return l, nil
}

// cleanLetter keeps the sentence: drops reasoning blocks, code fences,
// headings and wrapping quotes, and joins lines.
func cleanLetter(s string) string {
	if i := strings.Index(s, "</think>"); i >= 0 {
		s = s[i+len("</think>"):]
	}
	var parts []string
	for _, l := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "```") || strings.HasPrefix(l, "#") {
			continue
		}
		parts = append(parts, l)
	}
	s = strings.Join(parts, "")
	for _, q := range [][2]string{{"“", "”"}, {"\"", "\""}, {"「", "」"}, {"『", "』"}} {
		if strings.HasPrefix(s, q[0]) && strings.HasSuffix(s, q[1]) && len(s) > len(q[0])+len(q[1]) {
			s = strings.TrimSuffix(strings.TrimPrefix(s, q[0]), q[1])
		}
	}
	return strings.TrimSpace(s)
}

// Background preparation of the season's review: the numbers (so the popup
// opens instantly) and, with an AI, the message. A failed build is retried
// after 30 minutes; a failed AI message falls back to the built-in one.
var yearPrep struct {
	sync.Mutex
	running bool
	lastTry time.Time
	done    map[int]bool
}

// YearPrepared reports whether the season's review is ready to pop up.
func (r *Runner) YearPrepared(year int) bool {
	yearPrep.Lock()
	defer yearPrep.Unlock()
	return yearPrep.done[year] && r.a.YearReviewReady(year)
}

func (r *Runner) prepareYear() {
	year, ok := app.ReviewSeason(r.now())
	if !ok {
		return
	}
	yearPrep.Lock()
	switch {
	case yearPrep.running:
	case yearPrep.done[year] && r.a.YearReviewReady(year):
	case !yearPrep.done[year] && !yearPrep.lastTry.IsZero() && time.Since(yearPrep.lastTry) < 30*time.Minute:
	default:
		// First run, a retry, or a new snapshot to rebuild the numbers for.
		yearPrep.running, yearPrep.lastTry = true, time.Now()
		go func() {
			ok := r.prepareYearNow(year)
			yearPrep.Lock()
			yearPrep.running = false
			if ok {
				if yearPrep.done == nil {
					yearPrep.done = map[int]bool{}
				}
				yearPrep.done[year] = true
			}
			yearPrep.Unlock()
		}()
	}
	yearPrep.Unlock()
}

func (r *Runner) prepareYearNow(year int) bool {
	y, err := r.a.YearReview(year)
	if err != nil {
		slog.Warn("year review: build failed", "year", year, "err", err)
		return false
	}
	if !r.a.Cfg.AI().Ready() || r.SavedLetter(year) != nil {
		return true
	}
	if _, err := r.YearLetter(context.Background(), y); err != nil {
		slog.Warn("year review: AI message failed, using the built-in one", "year", year, "err", err)
	}
	return true
}
