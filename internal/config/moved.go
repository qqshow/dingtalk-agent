package config

import (
	"os"
	"path/filepath"
	"strings"
)

// DingTalk can move its data to another folder (the storage location in the
// client settings). It copies the whole data root there, writes the new
// path into <old root>/redirectAppData.dat (plain text, e.g. "D:\DingTalkCache\")
// and deletes most of the old root, but the account directory is left behind
// with a dingtalk.db that simply stops changing. Reading that one shows old
// chats, so a redirected root is followed and its leftovers are ignored.

const redirectFile = "redirectAppData.dat"

// redirectTarget returns the folder DingTalk moved base to, or "".
func redirectTarget(base string) string {
	b, err := os.ReadFile(filepath.Join(base, redirectFile))
	if err != nil || len(b) > 4096 {
		return ""
	}
	p := strings.TrimSpace(strings.Trim(string(b), "\x00\ufeff"))
	if p == "" {
		return ""
	}
	p = filepath.Clean(p)
	if !filepath.IsAbs(p) || samePath(p, base) {
		return ""
	}
	return p
}

// accountBases returns the folders to look for account directories in: the
// default locations, each replaced by the folder it was redirected to.
func accountBases() []string {
	seen := map[string]bool{}
	var out []string
	add := func(b string) {
		if k := strings.ToLower(filepath.Clean(b)); !seen[k] {
			seen[k] = true
			out = append(out, b)
		}
	}
	for _, b := range SearchBases() {
		// Follow a chain of moves, but never loop.
		for hops := 0; hops < 4; hops++ {
			t := redirectTarget(b)
			if t == "" {
				break
			}
			b = t
		}
		add(b)
	}
	return out
}

// movedAccount returns where the account in dir lives now when DingTalk moved
// its data away from dir: the same account directory name under another
// root, written more recently. "" when dir is current.
func movedAccount(dir string) string {
	name := filepath.Base(filepath.Clean(dir))
	cur := dbModTime(dir)
	for _, a := range DiscoverAccounts() { // newest first
		if !strings.EqualFold(a.DirName, name) || samePath(a.Dir, dir) {
			continue
		}
		if a.Modified.After(cur) {
			return a.Dir
		}
		return ""
	}
	return ""
}

func samePath(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

// uidCandidatesFor gathers UID candidates from the logs next to dir and from
// the default locations.
func uidCandidatesFor(dir string) []string {
	seen := map[string]bool{}
	var out []string
	for _, base := range append([]string{filepath.Dir(dir)}, accountBases()...) {
		for _, c := range UIDCandidates(base) {
			if !seen[c] {
				seen[c] = true
				out = append(out, c)
			}
		}
	}
	return out
}
