package web

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/qqshow/dingtalk-agent/internal/ai"
	"github.com/qqshow/dingtalk-agent/internal/analysis"
	"github.com/qqshow/dingtalk-agent/internal/app"
)

// The year in review page: numbers, a letter (AI or built-in) and a share
// image drawn by the page and saved here so it downloads like an export.

func reviewYear(v string) (int, error) {
	if v == "" {
		return app.DefaultReviewYear(time.Now()), nil
	}
	y, err := strconv.Atoi(v)
	if err != nil || y < 2014 || y > time.Now().Year() {
		return 0, fmt.Errorf("年份不正确：%s", v)
	}
	return y, nil
}

func (s *Server) letterFor(y *analysis.YearReview) *ai.LetterInfo { return s.ai.LetterFor(y) }

// apiYearStatus tells the page whether to pop the review up: during the
// season, once it is prepared, and only once per year.
func (s *Server) apiYearStatus(w http.ResponseWriter, r *http.Request) {
	year, season := app.ReviewSeason(time.Now())
	out := map[string]any{"season": season, "year": year}
	if season {
		shown := s.a.YearReviewShown(year)
		out["shown"] = shown
		out["ready"] = !shown && s.ai.YearPrepared(year)
	}
	writeJSON(w, 200, out)
}

func (s *Server) apiYearShown(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Year string `json:"year"`
	}
	if err := decodeBody(r, &body); err != nil {
		writeErr(w, 400, err)
		return
	}
	year, err := reviewYear(body.Year)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	if err := s.a.MarkYearReviewShown(year); err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) apiYearReview(w http.ResponseWriter, r *http.Request) {
	year, err := reviewYear(r.URL.Query().Get("year"))
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	y, err := s.a.YearReview(year)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"review": y, "letter": s.letterFor(y), "ai_ready": s.a.Cfg.AI().Ready()})
}

func (s *Server) apiYearLetter(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Year string `json:"year"`
	}
	if err := decodeBody(r, &body); err != nil {
		writeErr(w, 400, err)
		return
	}
	year, err := reviewYear(body.Year)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	y, err := s.a.YearReview(year)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	l, err := s.ai.YearLetter(r.Context(), y)
	if err != nil {
		code := 502
		switch {
		case errors.Is(err, ai.ErrNotReady):
			code = 400
		case errors.Is(err, ai.ErrBusy):
			code = http.StatusConflict
		}
		writeErr(w, code, err)
		return
	}
	writeJSON(w, 200, l)
}

func (s *Server) yearImagePath(year int) string {
	return filepath.Join(s.a.Cfg.DataDir, "year_review", fmt.Sprintf("share_%d.png", year))
}

var pngMagic = []byte("\x89PNG\r\n\x1a\n")

// apiYearImageSave stores the share image the page drew (a PNG data URL).
func (s *Server) apiYearImageSave(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Year string `json:"year"`
		PNG  string `json:"png"`
	}
	if err := decodeBodyLimit(r, &body, 20<<20); err != nil {
		writeErr(w, 400, err)
		return
	}
	year, err := reviewYear(body.Year)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(body.PNG, "data:image/png;base64,"))
	if err != nil || !bytes.HasPrefix(raw, pngMagic) {
		writeErr(w, 400, errors.New("图片格式不正确"))
		return
	}
	p := s.yearImagePath(year)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		writeErr(w, 500, err)
		return
	}
	if err := os.WriteFile(p, raw, 0o644); err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]string{"url": fmt.Sprintf("/api/year-review/image/%d", year)})
}

func (s *Server) apiYearImage(w http.ResponseWriter, r *http.Request) {
	year, err := reviewYear(r.PathValue("year"))
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	b, err := os.ReadFile(s.yearImagePath(year))
	if err != nil {
		writeErr(w, 404, errors.New("还没有生成分享图片"))
		return
	}
	name := fmt.Sprintf("钉钉年度总结-%d.png", year)
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="year-review-%d.png"; filename*=UTF-8''%s`,
		year, url.PathEscape(name)))
	w.Write(b)
}
