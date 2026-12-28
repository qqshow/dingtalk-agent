package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeDB(t *testing.T, acct string, mod time.Time) {
	t.Helper()
	db := filepath.Join(acct, "DBFiles", "dingtalk.db")
	if err := os.MkdirAll(filepath.Dir(db), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(db, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(db, mod, mod); err != nil {
		t.Fatal(err)
	}
}

// setupMoved reproduces a DingTalk storage move: the data root is copied to
// a new folder, redirectAppData.dat points there, and the old account
// directory stays behind with a database that no longer changes.
func setupMoved(t *testing.T) (oldAcct, newAcct string) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("LOCALAPPDATA", "")
	base := filepath.Join(home, "Roaming", "DingTalk")
	t.Setenv("APPDATA", filepath.Join(home, "Roaming"))

	newBase := filepath.Join(t.TempDir(), "Dingtalk data")
	oldAcct = filepath.Join(base, "a1b2c3d4e5f60718293a_v3")
	newAcct = filepath.Join(newBase, "a1b2c3d4e5f60718293a_v3")
	writeDB(t, oldAcct, time.Now().Add(-72*time.Hour))
	writeDB(t, newAcct, time.Now())
	redirect := newBase + string(filepath.Separator) // DingTalk writes a trailing separator
	if err := os.WriteFile(filepath.Join(base, "redirectAppData.dat"), []byte(redirect), 0o600); err != nil {
		t.Fatal(err)
	}
	return oldAcct, newAcct
}

func TestDiscoverAccountsFollowsRedirect(t *testing.T) {
	_, newAcct := setupMoved(t)

	got := DiscoverAccounts()

	// The leftover in the old root must not be offered as a second account.
	if len(got) != 1 || !samePath(got[0].Dir, newAcct) {
		t.Fatalf("DiscoverAccounts() = %+v, want only %s", got, newAcct)
	}
}

func TestResolveAccountLeavesStaleRememberedDir(t *testing.T) {
	oldAcct, newAcct := setupMoved(t)
	c := &Config{DataDir: t.TempDir(), dingTalkDir: oldAcct, uid: "123456"}

	if err := c.ResolveAccount(func(string, string) bool { return true }); err != nil {
		t.Fatal(err)
	}

	if !samePath(c.DingTalkDir(), newAcct) {
		t.Fatalf("DingTalkDir() = %s, want %s", c.DingTalkDir(), newAcct)
	}
}

func TestResolveAccountKeepsDirGivenByUser(t *testing.T) {
	oldAcct, _ := setupMoved(t)
	c := &Config{DataDir: t.TempDir(), dingTalkDir: oldAcct, dirFromUser: true, uid: "123456"}

	if err := c.ResolveAccount(func(string, string) bool { return true }); err != nil {
		t.Fatal(err)
	}

	if !samePath(c.DingTalkDir(), oldAcct) {
		t.Fatalf("DingTalkDir() = %s, want %s", c.DingTalkDir(), oldAcct)
	}
}
