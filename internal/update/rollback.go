package update

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// The previous version stays next to the program after an update:
// <exe>.old, or <bundle>.app.old for the macOS desktop app. Rolling back
// swaps the two, so the newer version is kept in turn and can be restored by
// simply updating again.

// previousPaths returns the kept copy (a file or a bundle), the program to
// run inside it, and the current program or bundle it replaces.
func (u *Updater) previousPaths() (kept, bin, cur string, err error) {
	exe, err := u.exePath()
	if err != nil {
		return "", "", "", err
	}
	if bundle := appBundle(exe); bundle != "" && u.GOOS == "darwin" {
		kept = bundle + ".old"
		return kept, filepath.Join(kept, "Contents", "MacOS", binName("darwin")), bundle, nil
	}
	return exe + ".old", exe + ".old", exe, nil
}

// RefreshPrevious looks up the version of the kept copy (running it once
// with "version"; cached while the file is unchanged).
func (u *Updater) RefreshPrevious(ctx context.Context) string {
	_, bin, _, err := u.previousPaths()
	st, serr := os.Stat(bin)
	if err != nil || serr != nil || st.Size() < 1<<20 {
		u.mu.Lock()
		u.prev.key, u.prev.version = "", ""
		u.mu.Unlock()
		return ""
	}
	key := fmt.Sprintf("%s|%d|%d", bin, st.Size(), st.ModTime().UnixNano())
	u.mu.Lock()
	if u.prev.key == key {
		v := u.prev.version
		u.mu.Unlock()
		return v
	}
	u.mu.Unlock()
	versionOf := u.VersionOf
	if versionOf == nil {
		versionOf = runVersion
	}
	v, err := versionOf(ctx, bin)
	if err != nil || !IsRelease(v) || v == u.Current {
		v = ""
	}
	u.mu.Lock()
	u.prev.key, u.prev.version = key, v
	u.mu.Unlock()
	return v
}

func runVersion(ctx context.Context, bin string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "version").Output()
	return strings.TrimSpace(string(out)), err
}

// Rollback puts the kept previous version back in place. On success the
// caller should restart; it returns the version rolled back to.
func (u *Updater) Rollback(ctx context.Context) (to string, err error) {
	u.mu.Lock()
	if u.st.Applying || u.st.Restarting {
		u.mu.Unlock()
		return "", errors.New("正在升级或回退中")
	}
	u.st.Applying, u.st.ApplyError, u.st.Stage = true, "", "检查旧版本"
	u.mu.Unlock()
	defer func() {
		u.set(func(s *Status) {
			s.Applying, s.Stage = false, ""
			if err != nil {
				s.ApplyError = err.Error()
				s.RollingTo = ""
			}
		})
	}()
	if ok, reason := u.supported(); !ok {
		return "", errors.New(reason)
	}
	to = u.RefreshPrevious(ctx)
	if to == "" {
		return "", errors.New("没有可以回退的旧版本")
	}
	kept, bin, cur, err := u.previousPaths()
	if err != nil {
		return "", err
	}
	verify := u.Verify
	if verify == nil {
		verify = verifyBinary
	}
	if err := verify(ctx, bin, to); err != nil {
		return "", fmt.Errorf("旧版本无法运行，已取消回退: %w", err)
	}
	u.set(func(s *Status) { s.Stage, s.RollingTo = "替换程序", to })
	if kept == bin {
		err = swapBack(cur, kept)
	} else {
		err = swapBundleBack(cur, kept)
	}
	if err != nil {
		return "", err
	}
	u.mu.Lock()
	u.prev.key, u.prev.version = "", ""
	u.mu.Unlock()
	u.set(func(s *Status) { s.Restarting = true; s.Stage = "正在重启" })
	return to, nil
}

// swapBack exchanges exe and kept (<exe>.old): exe is renamed aside (allowed
// while it runs), kept is copied into place (see swap for why copying), and
// the version that was running becomes the new kept copy.
func swapBack(exe, kept string) error {
	aside := exe + ".rollback"
	removeRetry(aside)
	if err := renameRetry(exe, aside); err != nil {
		return fmt.Errorf("无法替换程序文件: %w", err)
	}
	if err := copyFile(kept, exe); err != nil {
		os.Remove(exe)
		if rerr := renameRetry(aside, exe); rerr != nil {
			return fmt.Errorf("无法写入旧版本（%v），恢复也失败（%v）：请把 %s 改名为 %s", err, rerr,
				filepath.Base(aside), filepath.Base(exe))
		}
		return fmt.Errorf("无法写入旧版本: %w", err)
	}
	removeRetry(kept)
	if err := renameRetry(aside, kept); err != nil {
		go removeRetry(aside) // the newer version can be downloaded again
	}
	return nil
}

// swapBundleBack exchanges the macOS app bundle with the kept one.
func swapBundleBack(bundle, kept string) error {
	if _, err := os.Stat(filepath.Join(kept, "Contents", "Info.plist")); err != nil {
		return errors.New("旧版本应用不完整，已取消回退")
	}
	aside := bundle + ".rollback"
	if err := os.RemoveAll(aside); err != nil {
		return err
	}
	if err := os.Rename(bundle, aside); err != nil {
		return fmt.Errorf("无法替换应用: %w", err)
	}
	if err := os.Rename(kept, bundle); err != nil {
		if rerr := os.Rename(aside, bundle); rerr != nil {
			return fmt.Errorf("无法放回旧版本（%v），恢复也失败（%v）：请把 %s 改名为 %s", err, rerr,
				filepath.Base(aside), filepath.Base(bundle))
		}
		return fmt.Errorf("无法放回旧版本: %w", err)
	}
	if err := os.Rename(aside, kept); err != nil {
		go os.RemoveAll(aside)
	}
	return nil
}
