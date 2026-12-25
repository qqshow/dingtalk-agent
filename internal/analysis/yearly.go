package analysis

import (
	"fmt"
	"sort"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/qqshow/dingtalk-agent/internal/store"
)

// YearReview is the "year in review": a year of work on DingTalk in numbers.
//
// DingTalk's desktop client only keeps the messages it synced on this
// computer, so a year often starts with sparse months. Message figures are
// counted over the months with complete data (Coverage) and say so; the
// calendar is kept in full and counts the whole year.
type YearReview struct {
	Year     int        `json:"year"`
	Me       Person     `json:"me"`
	DataAsOf string     `json:"data_as_of"`
	InYear   bool       `json:"in_progress"` // the year is not over yet
	Coverage Coverage   `json:"coverage"`
	Messages YearMsgs   `json:"messages"`
	Mentions YearAt     `json:"mentions"`
	Social   YearSocial `json:"social"`
	Rhythm   YearRhythm `json:"rhythm"`
	Meetings YearMeet   `json:"meetings"`
	Leave    YearLeave  `json:"leave"`
	Agent    YearAgent  `json:"agent"` // filled by the caller from agent.db
	Titles   []Title    `json:"titles"`
}

// Coverage says which months the message figures are based on.
type Coverage struct {
	From     string `json:"from"` // YYYY-MM, "" when there are no messages
	To       string `json:"to"`
	Months   int    `json:"months"`
	Partial  bool   `json:"partial"` // fewer months than the year has had
	Monthly  []int  `json:"monthly_messages"`
	Messages int    `json:"messages"` // all messages in the covered months
}

type YearMsgs struct {
	Sent       int   `json:"sent"`
	Received   int   `json:"received"`
	Chars      int   `json:"chars"` // characters typed in text and rich-text messages
	Images     int   `json:"images"`
	Files      int   `json:"files"`
	Calls      int   `json:"calls"`
	Quotes     int   `json:"quotes"`
	ActiveDays int   `json:"active_days"`
	Monthly    []int `json:"monthly_sent"` // 12 months, sent by me
}

type YearAt struct {
	OfMe          int     `json:"of_me"`   // @me by people (not @all, not bots)
	OfAll         int     `json:"of_all"`  // @all messages I received
	ByMe          int     `json:"by_me"`   // my messages that @ someone
	Replied       int     `json:"replied"` // @me I answered in the same chat within a day
	MedianMinutes int     `json:"median_reply_minutes"`
	ReplyRate     float64 `json:"reply_rate"`
	TopBy         []Named `json:"top_by"` // who @ me most (shown in the app, never in the share image)
}

type YearSocial struct {
	People    int     `json:"people"`   // people I talked with
	Groups    int     `json:"groups"`   // groups I spoke or was @ in
	Projects  int     `json:"projects"` // project groups among them
	NewGroups int     `json:"new_groups"`
	TopPeople []Named `json:"top_people"`
	TopGroups []Named `json:"top_groups"`
}

type Named struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type YearRhythm struct {
	Hourly   [24]int `json:"hourly"`
	PeakHour int     `json:"peak_hour"`
	// From message times, not attendance: DingTalk keeps punch records on
	// its servers. Typical first / last message of a weekday, "HH:MM".
	FirstMsg      string   `json:"first_msg,omitempty"`
	LastMsg       string   `json:"last_msg,omitempty"`
	Earliest      *Moment  `json:"earliest,omitempty"` // earliest message of the day in the year
	Latest        *Moment  `json:"latest,omitempty"`   // latest one (past midnight counts as the day before)
	LateNights    int      `json:"late_nights"`        // days with messages from 22:00 to 04:00
	WeekendDays   int      `json:"weekend_days"`       // Saturdays and Sundays with messages
	LongestStreak int      `json:"longest_streak"`
	StreakFrom    string   `json:"streak_from,omitempty"`
	BusiestDay    *DayStat `json:"busiest_day,omitempty"`
	BusiestMonth  int      `json:"busiest_month"` // 1-12, 0 when none
}

// Moment is a message time: Date of the working day, Time "HH:MM".
type Moment struct {
	Date string `json:"date"`
	Time string `json:"time"`
}

// minutesOfDay is minutes since 00:00 of the working day (past midnight
// gives more than 1440).
func minutesOfDay(t time.Time) int { return int(t.Sub(workday(t)) / time.Minute) }

func hhmm(min int) string { return fmt.Sprintf("%02d:%02d", (min/60)%24, min%60) }

type DayStat struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
}

type YearMeet struct {
	Available    bool     `json:"available"`
	Count        int      `json:"count"`
	Minutes      int      `json:"minutes"`
	Organized    int      `json:"organized"`
	Video        int      `json:"video"`
	Cancelled    int      `json:"cancelled"`
	Monthly      []int    `json:"monthly"`
	BusiestDay   *DayStat `json:"busiest_day,omitempty"`
	LongestMins  int      `json:"longest_minutes"`
	DaysWithMeet int      `json:"days_with_meetings"`
}

type YearLeave struct {
	Entries int `json:"entries"`
	Days    int `json:"days"`
}

// YearAgent comes from agent.db: what the assistant helped with.
type YearAgent struct {
	TodosCreated   int `json:"todos_created"`
	TodosDone      int `json:"todos_done"`
	DailyReports   int `json:"daily_reports"`
	WeeklyReports  int `json:"weekly_reports"`
	MonthlyReports int `json:"monthly_reports"`
}

// Title is a playful "年度称号" earned from the numbers.
type Title struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	Why  string `json:"why"`
}

// dayCut: activity before 04:00 belongs to the previous working day.
const dayCut = 4 * time.Hour

func workday(t time.Time) time.Time { return dayStart(t.Add(-dayCut)) }

func median(v []int) int {
	if len(v) == 0 {
		return 0
	}
	s := append([]int(nil), v...)
	sort.Ints(s)
	return s[len(s)/2]
}

// coverageStart finds the first month from which every month with data is
// reasonably full: at least a fifth of the busiest month. Earlier months are
// what the client happened to cache, not the real year.
func coverageStart(monthly []int, last int) int {
	peak := 0
	for _, n := range monthly[:last+1] {
		peak = max(peak, n)
	}
	if peak == 0 {
		return -1
	}
	start := last
	for m := last; m >= 0; m-- {
		if monthly[m]*5 < peak {
			break
		}
		start = m
	}
	return start
}

// BuildYearReview computes the year in review from the snapshot. now is the
// current time; a year in progress is counted up to now.
func BuildYearReview(s *store.Snapshot, year int, now time.Time) (*YearReview, error) {
	from := time.Date(year, 1, 1, 0, 0, 0, 0, time.Local)
	end := from.AddDate(1, 0, 0)
	if !now.Before(from) && now.Before(end) {
		end = now
	}
	if !end.After(from) {
		return nil, fmt.Errorf("%d 年还没有开始", year)
	}
	yr := &YearReview{Year: year, Me: Person{UID: s.MyUID, Name: s.MyName()}, InYear: end.Before(from.AddDate(1, 0, 0)),
		DataAsOf: time.UnixMilli(s.LatestMessageTime()).Format("2006-01-02 15:04"),
		Titles:   []Title{}}
	lastMonth := int(end.Add(-time.Millisecond).Month()) - 1

	all, err := s.Range(store.RangeQuery{From: from.UnixMilli(), To: end.UnixMilli()})
	if err != nil {
		return nil, err
	}
	monthly := make([]int, 12)
	for _, m := range all {
		if !m.IsSystem {
			monthly[time.UnixMilli(m.CreatedAt).Month()-1]++
		}
	}
	yr.Coverage.Monthly = monthly
	start := coverageStart(monthly, lastMonth)
	var msgs []*store.Message
	if start >= 0 {
		cut := time.Date(year, time.Month(start+1), 1, 0, 0, 0, 0, time.Local).UnixMilli()
		for _, m := range all {
			if m.CreatedAt >= cut {
				msgs = append(msgs, m)
			}
		}
		yr.Coverage.From = fmt.Sprintf("%d-%02d", year, start+1)
		yr.Coverage.To = fmt.Sprintf("%d-%02d", year, lastMonth+1)
		yr.Coverage.Months = lastMonth - start + 1
		yr.Coverage.Partial = start > 0
		yr.Coverage.Messages = len(msgs)
	}

	p := Period{From: from, To: end}
	if start >= 0 {
		p.From = time.Date(year, time.Month(start+1), 1, 0, 0, 0, 0, time.Local)
	}
	buildYearMessages(yr, s, p, msgs)
	buildYearMeetings(yr, s, from, end)
	yr.Titles = YearTitles(yr)
	return yr, nil
}

func buildYearMessages(yr *YearReview, s *store.Snapshot, p Period, msgs []*store.Message) {
	me := s.MyUID
	rep := BuildReport(&Input{Snap: s, Period: p, Msgs: msgs})
	yr.Messages.Sent, yr.Messages.Received = rep.Totals.SentByMe, rep.Totals.Received
	yr.Social.People = rep.People.Count
	yr.Social.Groups = rep.Groups.InvolvedCount
	yr.Social.Projects = rep.Projects.InvolvedCount
	for i, ps := range rep.People.List {
		if i == 5 {
			break
		}
		yr.Social.TopPeople = append(yr.Social.TopPeople, Named{ps.Name, ps.DirectSent + ps.DirectReceived + ps.MentionedMe + ps.MentionedByMe})
	}
	groups := append([]GroupStat(nil), rep.Groups.List...)
	sort.SliceStable(groups, func(i, j int) bool { return groups[i].MyMessages > groups[j].MyMessages })
	for _, g := range groups {
		if len(yr.Social.TopGroups) == 5 || g.MyMessages == 0 {
			break
		}
		yr.Social.TopGroups = append(yr.Social.TopGroups, Named{g.Title, g.MyMessages})
	}
	for _, c := range s.Convs {
		if c.Type == "group" && c.CreateAt >= p.FromMS() && c.CreateAt < p.ToMS() {
			yr.Social.NewGroups++
		}
	}

	yr.Messages.Monthly = make([]int, 12)
	mineByConv := map[string][]int64{}
	dayCount := map[string]int{}
	lateDays, weekendDays := map[string]bool{}, map[string]bool{}
	dayFirst, dayLast := map[string]int{}, map[string]int{}
	earliest, latest := 1<<30, -1
	for _, m := range msgs {
		if !m.IsMine || m.IsSystem {
			continue
		}
		t := time.UnixMilli(m.CreatedAt)
		yr.Messages.Monthly[t.Month()-1]++
		switch m.ContentType {
		case store.CTText, store.CTRichText:
			yr.Messages.Chars += utf8.RuneCountInString(m.Text)
		case store.CTImage:
			yr.Messages.Images++
		case store.CTFile, 4, 503:
			yr.Messages.Files++
		case store.CTCall:
			yr.Messages.Calls++
		case store.CTQuote:
			yr.Messages.Quotes++
		}
		if len(m.AtIDs) > 0 {
			yr.Mentions.ByMe++
		}
		mineByConv[m.CID] = append(mineByConv[m.CID], m.CreatedAt)
		yr.Rhythm.Hourly[t.Hour()]++

		wd := workday(t)
		key := wd.Format("2006-01-02")
		dayCount[key]++
		min := minutesOfDay(t)
		if v, ok := dayFirst[key]; !ok || min < v {
			dayFirst[key] = min
		}
		if v, ok := dayLast[key]; !ok || min > v {
			dayLast[key] = min
		}
		if min < earliest {
			earliest, yr.Rhythm.Earliest = min, &Moment{key, t.Format("15:04")}
		}
		if min > latest {
			latest, yr.Rhythm.Latest = min, &Moment{key, t.Format("15:04")}
		}
		if h := t.Hour(); h >= 22 || h < 4 {
			lateDays[key] = true
		}
		if wd.Weekday() == time.Saturday || wd.Weekday() == time.Sunday {
			weekendDays[key] = true
		}
	}
	yr.Messages.ActiveDays = len(dayCount)
	yr.Rhythm.LateNights, yr.Rhythm.WeekendDays = len(lateDays), len(weekendDays)

	peak := 0
	for h, n := range yr.Rhythm.Hourly {
		if n > peak {
			peak, yr.Rhythm.PeakHour = n, h
		}
	}
	busiest := 0
	for m, n := range yr.Messages.Monthly {
		if n > busiest {
			busiest, yr.Rhythm.BusiestMonth = n, m+1
		}
	}

	// Weekdays only, so a quick weekend reply does not move them.
	var firsts, lasts []int
	days := make([]string, 0, len(dayCount))
	for d, n := range dayCount {
		days = append(days, d)
		if !weekendDays[d] {
			firsts, lasts = append(firsts, dayFirst[d]), append(lasts, dayLast[d])
		}
		if yr.Rhythm.BusiestDay == nil || n > yr.Rhythm.BusiestDay.Count ||
			(n == yr.Rhythm.BusiestDay.Count && d < yr.Rhythm.BusiestDay.Date) {
			yr.Rhythm.BusiestDay = &DayStat{d, n}
		}
	}
	if len(firsts) > 0 {
		yr.Rhythm.FirstMsg, yr.Rhythm.LastMsg = hhmm(median(firsts)), hhmm(median(lasts))
	}
	sort.Strings(days)
	run, best := 0, 0
	var prev, runFrom, bestFrom time.Time
	for _, d := range days {
		t, _ := time.ParseInLocation("2006-01-02", d, time.Local)
		if run > 0 && t.Equal(prev.AddDate(0, 0, 1)) {
			run++
		} else {
			run, runFrom = 1, t
		}
		if run > best {
			best, bestFrom = run, runFrom
		}
		prev = t
	}
	yr.Rhythm.LongestStreak = best
	if best > 0 {
		yr.Rhythm.StreakFrom = bestFrom.Format("2006-01-02")
	}

	// @me: how often, how fast I answered.
	for _, ts := range mineByConv {
		sort.Slice(ts, func(i, j int) bool { return ts[i] < ts[j] })
	}
	atBy := map[int64]int{}
	var delays []int
	for _, m := range msgs {
		if m.IsMine || m.IsSystem {
			continue
		}
		if m.MentionsAll {
			yr.Mentions.OfAll++
		}
		if !m.MentionsMe || s.IsBot(m.SenderID) || m.SenderID == me {
			continue
		}
		yr.Mentions.OfMe++
		atBy[m.SenderID]++
		mine := mineByConv[m.CID]
		i := sort.Search(len(mine), func(i int) bool { return mine[i] > m.CreatedAt })
		if i < len(mine) && mine[i]-m.CreatedAt <= 24*time.Hour.Milliseconds() {
			yr.Mentions.Replied++
			delays = append(delays, int((mine[i]-m.CreatedAt)/time.Minute.Milliseconds()))
		}
	}
	if yr.Mentions.OfMe > 0 {
		yr.Mentions.ReplyRate = float64(yr.Mentions.Replied) / float64(yr.Mentions.OfMe)
		yr.Mentions.MedianMinutes = median(delays)
	}
	type kv struct {
		uid int64
		n   int
	}
	var by []kv
	for u, n := range atBy {
		by = append(by, kv{u, n})
	}
	sort.Slice(by, func(i, j int) bool {
		if by[i].n != by[j].n {
			return by[i].n > by[j].n
		}
		return by[i].uid < by[j].uid
	})
	for i, x := range by {
		if i == 3 {
			break
		}
		name := s.UserName("", x.uid)
		if name == "" {
			name = strconv.FormatInt(x.uid, 10)
		}
		yr.Mentions.TopBy = append(yr.Mentions.TopBy, Named{name, x.n})
	}
}

func buildYearMeetings(yr *YearReview, s *store.Snapshot, from, end time.Time) {
	yr.Meetings.Monthly = make([]int, 12)
	if s.Cal == nil {
		return
	}
	yr.Meetings.Available = true
	evs, _ := s.Events(store.EventQuery{From: from.UnixMilli(), To: end.UnixMilli(), IncludeClosed: true})
	perDay := map[string]int{}
	leaveDays := map[string]bool{}
	for _, e := range evs {
		switch e.Kind {
		case "leave":
			yr.Leave.Entries++
			for d := dayStart(time.UnixMilli(e.Start)); d.Before(time.UnixMilli(max(e.End, e.Start+1))) && d.Before(end); d = d.AddDate(0, 0, 1) {
				if wd := d.Weekday(); wd != time.Saturday && wd != time.Sunday {
					leaveDays[d.Format("2006-01-02")] = true
				}
			}
			continue
		case "meeting":
		default:
			continue
		}
		if e.Status == "cancelled" {
			yr.Meetings.Cancelled++
			continue
		}
		yr.Meetings.Count++
		t := time.UnixMilli(e.Start)
		yr.Meetings.Monthly[t.Month()-1]++
		if !e.AllDay {
			mins := min(e.Minutes, 12*60) // a forgotten end time should not count as a day of meetings
			yr.Meetings.Minutes += mins
			yr.Meetings.LongestMins = max(yr.Meetings.LongestMins, mins)
		}
		if e.IOrganized {
			yr.Meetings.Organized++
		}
		if e.HasVideo {
			yr.Meetings.Video++
		}
		perDay[t.Format("2006-01-02")]++
	}
	yr.Leave.Days = len(leaveDays)
	yr.Meetings.DaysWithMeet = len(perDay)
	for d, n := range perDay {
		if yr.Meetings.BusiestDay == nil || n > yr.Meetings.BusiestDay.Count ||
			(n == yr.Meetings.BusiestDay.Count && d < yr.Meetings.BusiestDay.Date) {
			yr.Meetings.BusiestDay = &DayStat{d, n}
		}
	}
}
