package update

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// releasesServer serves /releases/latest (final releases only, like GitHub)
// and the full /releases list.
func releasesServer(t *testing.T, list []Release) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/x/releases/latest":
			for _, rel := range list {
				if !rel.Prerelease && !rel.Draft {
					json.NewEncoder(w).Encode(rel)
					return
				}
			}
			http.NotFound(w, r)
		case "/repos/x/releases":
			json.NewEncoder(w).Encode(list)
		default:
			http.NotFound(w, r)
		}
	}))
}

func TestBetaChannel(t *testing.T) {
	srv := releasesServer(t, []Release{
		{Tag: "v1.3.0-beta.2", Prerelease: true, Notes: "测试版"},
		{Tag: "v1.4.0", Draft: true},
		{Tag: "v1.3.0-beta.1", Prerelease: true},
		{Tag: "v1.2.0", Notes: "正式版"},
		{Tag: "v1.1.1"},
	})
	defer srv.Close()
	beta := false
	u := New("1.1.1")
	u.API = srv.URL + "/repos/x"
	u.Beta = func() bool { return beta }

	st, err := u.Check(context.Background())
	if err != nil || st.Latest.Tag != "v1.2.0" || !st.Available || st.Beta {
		t.Fatalf("stable: %+v %v", st, err)
	}
	beta = true
	st, err = u.Check(context.Background())
	if err != nil || st.Latest.Tag != "v1.3.0-beta.2" || !st.Available || !st.Beta || st.Latest.Notes != "测试版" {
		t.Fatalf("beta: %+v %v", st, err)
	}

	// A tester on a beta who leaves the channel gets the final release once
	// it is newer than the beta they run.
	u.Current, beta = "1.3.0-beta.2", false
	if st, _ = u.Check(context.Background()); st.Available {
		t.Fatalf("1.2.0 must not replace 1.3.0-beta.2: %+v", st)
	}
}

func TestSkipVersion(t *testing.T) {
	srv := releasesServer(t, []Release{{Tag: "v1.2.0"}})
	defer srv.Close()
	skip := "v1.2.0"
	u := New("1.1.1")
	u.API = srv.URL + "/repos/x"
	u.Skip = func() string { return skip }
	if st, _ := u.Check(context.Background()); st.Available || st.Skipped != "1.2.0" {
		t.Fatalf("skipped version offered: %+v", st)
	}
	skip = ""
	if st := u.Status(); !st.Available {
		t.Fatalf("unskipped version not offered: %+v", st)
	}
}

func TestRollback(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "dingtalk-agent.exe")
	big := func(s string) []byte { return append([]byte(s), bytes.Repeat([]byte{0}, 1<<20)...) }
	os.WriteFile(exe, big("v1.2.0"), 0o755)
	os.WriteFile(exe+".old", big("v1.1.1"), 0o755)

	u := New("1.2.0")
	u.Exe, u.GOOS, u.GOARCH = exe, "windows", "amd64"
	u.VersionOf = func(ctx context.Context, bin string) (string, error) {
		b, _ := os.ReadFile(bin)
		return string(bytes.TrimRight(b, "\x00"))[1:], nil
	}
	u.Verify = func(ctx context.Context, bin, want string) error {
		if v, _ := u.VersionOf(ctx, bin); v != want {
			return errors.New("bad version " + v)
		}
		return nil
	}
	if v := u.RefreshPrevious(context.Background()); v != "1.1.1" || u.Status().Previous != "1.1.1" {
		t.Fatalf("previous = %q, status %+v", v, u.Status())
	}
	to, err := u.Rollback(context.Background())
	if err != nil || to != "1.1.1" {
		t.Fatalf("rollback: %q %v", to, err)
	}
	if v, _ := u.VersionOf(context.Background(), exe); v != "1.1.1" {
		t.Fatalf("exe is %q after rollback", v)
	}
	if v, _ := u.VersionOf(context.Background(), exe+".old"); v != "1.2.0" {
		t.Fatalf("kept copy is %q after rollback, want the newer version", v)
	}
	if st := u.Status(); !st.Restarting || st.Previous != "" {
		t.Fatalf("status after rollback: %+v", st)
	}
	if _, err := os.Stat(exe + ".rollback"); !os.IsNotExist(err) {
		t.Fatalf("leftover .rollback: %v", err)
	}
}

func TestRollbackWithoutPrevious(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "dingtalk-agent.exe")
	os.WriteFile(exe, []byte("x"), 0o755)
	u := New("1.2.0")
	u.Exe, u.GOOS = exe, "windows"
	if _, err := u.Rollback(context.Background()); err == nil {
		t.Fatal("rollback without a kept copy should fail")
	}
	if st := u.Status(); st.Applying || st.ApplyError == "" {
		t.Fatalf("status: %+v", st)
	}
}
