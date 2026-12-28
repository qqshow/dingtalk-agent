package config

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// fakeAccounts creates DingTalk account dirs under a temporary macOS home
// and returns their paths.
func fakeAccounts(t *testing.T, names ...string) []string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", "")
	t.Setenv("LOCALAPPDATA", "")
	base := filepath.Join(home, "Library", "Containers", "X.com.dingtalk.mac",
		"Data", "Library", "Application Support", "DingTalkMac")
	var dirs []string
	for _, n := range names {
		d := filepath.Join(base, n)
		if err := os.MkdirAll(filepath.Join(d, "DBFiles"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "DBFiles", "dingtalk.db"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		dirs = append(dirs, d)
	}
	return dirs
}

func TestSelectAccount(t *testing.T) {
	dirs := fakeAccounts(t, "111_v2", "222_v2")
	c, err := Load(Overrides{DataDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.SetAccount(dirs[0], "111"); err != nil {
		t.Fatal(err)
	}
	check := func(dir, uid string) bool { return filepath.Base(dir) == uid+"_v2" }

	if err := c.SelectAccount(dirs[1], check); err != nil {
		t.Fatalf("SelectAccount: %v", err)
	}
	if c.DingTalkDir() != dirs[1] || c.UID() != "222" {
		t.Errorf("got dir %s uid %s", c.DingTalkDir(), c.UID())
	}
	reloaded, _ := Load(Overrides{DataDir: c.DataDir})
	if reloaded.UID() != "222" {
		t.Errorf("selection not persisted: uid %q", reloaded.UID())
	}

	// An unknown dir or an undecryptable account leaves the selection alone.
	if err := c.SelectAccount(filepath.Join(t.TempDir(), "999_v2"), check); err == nil {
		t.Error("unknown dir should fail")
	}
	if err := c.SelectAccount(dirs[0], func(string, string) bool { return false }); err == nil {
		t.Error("undecryptable account should fail")
	}
	if c.DingTalkDir() != dirs[1] || c.UID() != "222" {
		t.Errorf("failed selection changed the account: %s %s", c.DingTalkDir(), c.UID())
	}
}

func TestRememberAccountName(t *testing.T) {
	c, err := Load(Overrides{DataDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.RememberAccountName("/x/111_v2", "张三"); err != nil {
		t.Fatal(err)
	}
	reloaded, _ := Load(Overrides{DataDir: c.DataDir})
	if got := reloaded.AccountName("/y/111_v2"); got != "张三" {
		t.Errorf("AccountName = %q, want 张三 (keyed by dir name)", got)
	}
}

func TestCheckReadable(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "DBFiles", "dingtalk.db")
	os.MkdirAll(filepath.Dir(db), 0o755)
	if err := checkReadable(dir); err != nil {
		t.Errorf("missing database should be left to the caller, got %v", err)
	}
	os.WriteFile(db, []byte("x"), 0o000)
	if os.Geteuid() == 0 || runtime.GOOS == "windows" {
		t.Skip("file modes do not deny reading here")
	}
	if err := checkReadable(dir); !errors.Is(err, ErrNoPermission) {
		t.Errorf("unreadable database: got %v, want ErrNoPermission", err)
	}
	os.Chmod(db, 0o644)
	if err := checkReadable(dir); err != nil {
		t.Errorf("readable database: got %v", err)
	}
}
