//go:build darwin && cgo

package desktop

import "C"

import (
	_ "embed"
	"encoding/json"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/unix"
)

//go:embed icon.ico
var iconICO []byte

// Cocoa requires the event loop on the main thread: keep the main goroutine
// there so Run (called from main) can host it.
func init() { runtime.LockOSThread() }

// Supported reports whether this build can show a native window.
func Supported() bool { return true }

// Prepare reports whether the program was opened as an app (from Finder,
// Launchpad or `open dingtalk-agent.app`) rather than run in a terminal.
// DINGTALK_AGENT_WINDOW=1 forces the window, e.g. for a bare binary.
func Prepare() bool {
	if os.Getenv("DINGTALK_AGENT_WINDOW") != "" {
		return true
	}
	if !InAppBundle() {
		return false
	}
	return !isTerminal(os.Stdin) && !isTerminal(os.Stderr)
}

// InAppBundle reports whether the executable runs from a .app bundle.
func InAppBundle() bool {
	exe, err := os.Executable()
	return err == nil && strings.Contains(exe, ".app/Contents/MacOS/")
}

func isTerminal(f *os.File) bool {
	_, err := unix.IoctlGetTermios(int(f.Fd()), unix.TIOCGETA)
	return err == nil
}

// MessageBox shows a dialog. It goes through osascript so it works from any
// goroutine, whether or not the event loop is running.
func MessageBox(title, text string, isError bool) {
	icon := "informational"
	if isError {
		icon = "critical"
	}
	err := exec.Command("osascript",
		"-e", "on run argv",
		"-e", "display alert (item 1 of argv) message (item 2 of argv) as "+icon,
		"-e", "end run", title, text).Run()
	if err != nil {
		os.Stderr.WriteString(title + ": " + text + "\n")
	}
}

// OpenBrowser opens url in the default browser.
func OpenBrowser(url string) {
	if err := exec.Command("open", url).Start(); err != nil {
		slog.Warn("open browser", "err", err)
	}
}

// RequestFullDiskAccess opens the Full Disk Access settings page and shows
// the app in Finder, so it can be dragged into the list. Apps cannot add or
// allow themselves there.
func RequestFullDiskAccess() {
	OpenBrowser("x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles")
	if exe, err := os.Executable(); err == nil {
		if i := strings.Index(exe, ".app/Contents/MacOS/"); i >= 0 {
			exec.Command("open", "-R", exe[:i+len(".app")]).Start()
		}
	}
}

// AllowForeground is a no-op: Show activates the app itself.
func AllowForeground() {}

var (
	opts     Options
	runOnce  sync.Once
	quitOnce sync.Once
	running  atomic.Bool // Run was called: there is an app to quit
)

// Run shows the window and the menu bar icon and blocks until Quit is
// called or the user quits (⌘Q, 退出 in a menu). It must be called from the
// main goroutine.
func Run(o Options) {
	runOnce.Do(func() {
		running.Store(true)
		opts = o
		loadState()
		dark, bg := startTheme()
		html := ""
		if !isReady(o.Ready) {
			html = loadingHTML(dark, bg)
			go func() {
				waitReady(o.Ready)
				cocoaNavigate(o.URL)
			}()
		}
		cocoaRun(o.Title, o.URL, html, dark, bg)
	})
}

// Show brings the window to the front.
func Show() { cocoaShow() }

// Quit closes the window and removes the menu bar icon; Run returns, or the
// process exits when the user asked to quit.
// Without a window (-no-window) there is nothing to do.
func Quit() {
	if running.Load() {
		quitOnce.Do(cocoaQuit)
	}
}

//export goQuitRequested
func goQuitRequested() {
	go func() {
		if opts.OnQuit != nil {
			opts.OnQuit() // the server shuts down, then calls Quit
		}
		// Don't hang if the shutdown stalls.
		time.AfterFunc(8*time.Second, cocoaQuit)
	}()
}

//export goNotificationClicked
func goNotificationClicked(route *C.char) {
	cocoaShowAndRun(openRouteJS(C.GoString(route)))
}

//export goSetTheme
func goSetTheme(dark C.int, r, g, b C.int) {
	rememberTheme(dark != 0, [3]int{int(r), int(g), int(b)})
}

// ---- remembered theme ---------------------------------------------------------

// state keeps the last page theme so the next start paints the right colors
// before the page has loaded. Window size and position are kept by Cocoa.
type state struct {
	Dark *bool   `json:"dark,omitempty"`
	BG   *[3]int `json:"bg,omitempty"`
}

var (
	stMu sync.Mutex
	st   state
)

func statePath() string { return filepath.Join(opts.StateDir, "window.json") }

func loadState() {
	if opts.StateDir == "" {
		return
	}
	if b, err := os.ReadFile(statePath()); err == nil {
		stMu.Lock()
		json.Unmarshal(b, &st)
		stMu.Unlock()
	}
}

func saveState() {
	if opts.StateDir == "" {
		return
	}
	stMu.Lock()
	b, _ := json.MarshalIndent(st, "", "  ")
	stMu.Unlock()
	if err := os.WriteFile(statePath(), b, 0o644); err != nil {
		slog.Warn("save window state", "err", err)
	}
}

// startTheme returns the last page theme, else the system appearance.
func startTheme() (bool, [3]int) {
	stMu.Lock()
	d, c := st.Dark, st.BG
	stMu.Unlock()
	if d != nil && c != nil {
		return *d, *c
	}
	if cocoaSystemDark() {
		return true, darkBG
	}
	return false, lightBG
}

func rememberTheme(dark bool, c [3]int) {
	stMu.Lock()
	changed := st.Dark == nil || *st.Dark != dark || st.BG == nil || *st.BG != c
	if changed {
		st.Dark, st.BG = &dark, &c
	}
	stMu.Unlock()
	if changed {
		saveState()
	}
}
