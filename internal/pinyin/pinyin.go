// Package pinyin lets Latin letters find Chinese names: "zhangsan", "zs",
// "zhangs" and "sanf" all match 张三丰.
package pinyin

import (
	"strings"
	"unicode"

	gopinyin "github.com/mozillazg/go-pinyin"
)

var args = gopinyin.Args{Style: gopinyin.Normal, Heteronym: true}

// Syllables returns one entry per letter, digit or Han character of s:
// the readings of a Han character joined by "|" (多音字 keep every reading),
// or the lowercased character itself. Other characters are skipped. It
// returns nil when s has no Han character, since plain matching already
// covers it.
func Syllables(s string) []string {
	var out []string
	han := false
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Han, r):
			py := gopinyin.SinglePinyin(r, args)
			if len(py) == 0 {
				out = append(out, string(r))
				continue
			}
			han = true
			seen := map[string]bool{}
			var uniq []string
			for _, p := range py {
				p = strings.ReplaceAll(p, "ü", "v")
				if !seen[p] {
					seen[p] = true
					uniq = append(uniq, p)
				}
			}
			out = append(out, strings.Join(uniq, "|"))
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			out = append(out, strings.ToLower(string(r)))
		}
	}
	if !han {
		return nil
	}
	return out
}

// Query reduces a search box value to the letters and digits matched
// against Syllables, or "" when it is not a pinyin query (empty, or holding
// characters other than ASCII letters, digits, spaces and apostrophes).
func Query(q string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(q) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '\'':
		default:
			return ""
		}
	}
	return b.String()
}

// Match reports whether q (from Query) matches a run of consecutive
// characters, each written as its full pinyin or any prefix of it, the
// last one possibly cut short: "zhangs", "zs", "zhs" all match 张三.
func Match(syl []string, q string) bool {
	if q == "" || len(syl) == 0 {
		return false
	}
	alts := make([][]string, len(syl))
	for i, s := range syl {
		alts[i] = strings.Split(s, "|")
	}
	type key struct{ i, p int }
	memo := map[key]bool{}
	var walk func(i, p int) bool
	walk = func(i, p int) bool {
		if p == len(q) {
			return true
		}
		if i == len(alts) {
			return false
		}
		k := key{i, p}
		if v, ok := memo[k]; ok {
			return v
		}
		ok := false
		for _, a := range alts[i] {
			for n := min(len(a), len(q)-p); n >= 1 && !ok; n-- {
				if q[p:p+n] == a[:n] {
					ok = walk(i+1, p+n)
				}
			}
			if ok {
				break
			}
		}
		memo[k] = ok
		return ok
	}
	for i := range alts {
		if walk(i, 0) {
			return true
		}
	}
	return false
}

// Matches is Match on a title and a raw search box value.
func Matches(title, q string) bool {
	q = Query(q)
	return q != "" && Match(Syllables(title), q)
}
