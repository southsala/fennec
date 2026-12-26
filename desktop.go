package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"

	"fennec/internal/scan"
	"github.com/egoist/mygo"
)

//go:embed resources/tray.png
var foxIcon []byte

//go:embed resources/tray-updates.png
var updatesIcon []byte

var TrayAction = mygo.NewEvent[string]("trayAction")
var WindowVisible = mygo.NewEvent[bool]("windowVisible")

type Behavior struct {
	Tray        bool `json:"tray"`
	StartHidden bool `json:"startHidden"`
	Notify      bool `json:"notify"`
	Hours       int  `json:"hours"`
}

func (b Behavior) normalized() Behavior {
	if !b.Tray {
		b.StartHidden = false
	}
	switch b.Hours {
	case 0, 1, 6, 12, 24: // Zero explicitly disables background checks.
	default:
		b.Hours = 6
	}
	return b
}

func readBehavior(file string) Behavior {
	defaults := Behavior{Tray: true, Notify: true, Hours: 6}
	data, err := os.ReadFile(file)
	// Preserve explicit opt-outs from the earlier separate background switch.
	saved := struct {
		Behavior
		Background *bool `json:"background"`
	}{Behavior: defaults}
	if err != nil || json.Unmarshal(data, &saved) != nil {
		return defaults
	}
	if saved.Background != nil && !*saved.Background {
		saved.Hours = 0
	}
	// Do not start hidden if the stored settings are invalid.
	normalized := saved.Behavior.normalized()
	if saved.Hours != normalized.Hours {
		normalized.StartHidden = false
	}
	return normalized
}

func writeBehavior(file string, b Behavior) error {
	if file == "" {
		return errors.New("无法访问设置目录")
	}
	data, err := json.Marshal(b)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(file), "behavior-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), file)
}

// Native state is confined to the MyGo main thread.
type Desktop struct {
	scanner                 *Scanner
	window                  *mygo.Window
	tray                    *mygo.Tray
	behavior                Behavior
	file                    string
	quitting, english, busy bool
	count                   int
}

func (d *Desktop) start() {
	if runtime.GOOS == "windows" {
		if dir, err := mygo.App.Path(mygo.PathUserData); err == nil {
			d.file = filepath.Join(dir, "behavior.json")
		}
		d.behavior = readBehavior(d.file)
		if d.behavior.Tray {
			if err := d.createTray(); err != nil {
				log.Print(err)
				d.behavior.Tray = false
				d.behavior = d.behavior.normalized()
			}
		}
	}
	titleBar := mygo.TitleBarHidden
	if runtime.GOOS != "windows" {
		titleBar = mygo.TitleBarDefault
	}
	w := mygo.NewWindow(mygo.WindowOptions{
		Title: "Fennec", URL: "/", StateKey: "main", Hidden: d.behavior.StartHidden,
		Width: 1180, Height: 790, MinWidth: 860, MinHeight: 570,
		TitleBarStyle: titleBar, TitleBarHeight: 46, BackgroundColor: "#f2f4fb",
	})
	d.window = w
	w.OnShow(func() { WindowVisible.Emit(w, true) })
	w.OnHide(func() { WindowVisible.Emit(w, false) })
	w.OnClose(func(e *mygo.CloseEvent) {
		if d.tray != nil && !d.quitting {
			e.PreventDefault()
			w.Hide()
		}
	})
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { d.quitting = true })
	mygo.App.OnQuitCanceled(func() { d.quitting = false })
	mygo.App.OnQuit(d.removeTray)
	mygo.App.OnSecondInstance(func([]string, string) { d.open("") })
	mygo.App.OnNotificationClick(func(id string) {
		if id == "package-updates" {
			d.open("packages")
		}
	})
}

func (d *Desktop) open(action string) {
	w := d.window
	if w.IsMinimized() {
		w.Restore()
	}
	w.Show()
	// Windows may use the launcher's SW_HIDE for the first ShowWindow call.
	if !w.IsVisible() {
		w.Show()
	}
	w.Focus()
	if action != "" && !d.busy {
		TrayAction.Emit(w, action)
	}
}

func (d *Desktop) createTray() error {
	tray, err := mygo.NewTray(mygo.TrayOptions{ID: "fennec", Icon: foxIcon, ToolTip: "Fennec"})
	if err != nil {
		return err
	}
	d.tray = tray
	tray.OnClick(func() { d.open("") })
	d.renderTray()
	return nil
}

func (d *Desktop) removeTray() {
	if d.tray != nil {
		d.tray.Destroy()
		d.tray = nil
	}
}

func (d *Desktop) renderTray() {
	if d.tray == nil {
		return
	}
	label := func(zh, en string) string {
		if d.english {
			return en
		}
		return zh
	}
	packages := fmt.Sprintf(label("可更新软件包 (%d)", "Package updates (%d)"), d.count)
	item := func(text, action string) *mygo.MenuItem {
		return &mygo.MenuItem{Label: text, Disabled: d.busy && action != "", Click: func(*mygo.MenuItem, *mygo.Window) { d.open(action) }}
	}
	d.tray.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		item(label("打开主窗口", "Open Fennec"), ""), mygo.Separator(),
		item(label("检查软件包更新", "Check for package updates"), "refresh"), item(packages, "packages"), mygo.Separator(),
		item(label("设置", "Settings"), "settings"),
		{Label: label("退出", "Quit"), Disabled: d.busy, Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
	}))
	icon := foxIcon
	if d.count > 0 {
		icon = updatesIcon
	}
	if err := d.tray.SetIcon(icon, false); err != nil {
		log.Print(err)
	}
	d.tray.SetToolTip("Fennec · " + packages)
}

func (d *Desktop) Visible() bool { return d.window.IsVisible() }

func (d *Desktop) CheckAppUpdate(ctx context.Context, current string) (scan.AppRelease, error) {
	return scan.CheckAppUpdate(ctx, current)
}

func (d *Desktop) Behavior() (b Behavior) {
	mygo.RunOnMain(func() { b = d.behavior })
	return
}

func (d *Desktop) SaveBehavior(b Behavior) (Behavior, error) {
	b = b.normalized()
	var err error
	mygo.RunOnMain(func() {
		if b.Tray && d.tray == nil {
			if err = d.createTray(); err != nil {
				return
			}
		}
		if err = writeBehavior(d.file, b); err != nil {
			if !d.behavior.Tray {
				d.removeTray()
			}
			return
		}
		d.behavior = b
		if !b.Tray {
			if !d.window.IsVisible() {
				d.open("")
			}
			d.removeTray()
		}
	})
	return b, err
}

func (d *Desktop) OpenAtLogin() bool                 { return mygo.App.OpenAtLogin() }
func (d *Desktop) SetOpenAtLogin(enabled bool) error { return mygo.App.SetOpenAtLogin(enabled) }

func (d *Desktop) TrayStatus(english, busy bool, count int) {
	mygo.RunOnMain(func() {
		if d.english == english && d.busy == busy && d.count == count {
			return
		}
		d.english, d.busy, d.count = english, busy, count
		d.renderTray()
	})
}

func (d *Desktop) NotifyUpdates(ctx context.Context, count int) error {
	if count < 1 {
		return nil
	}
	var body string
	mygo.RunOnMain(func() {
		if !d.behavior.Tray || d.behavior.Hours == 0 || !d.behavior.Notify || d.busy || d.window.IsFocused() {
			return
		}
		body = fmt.Sprintf("Windows 上有 %d 个软件包可更新", count)
		if d.english {
			body = fmt.Sprintf("Windows package updates available: %d", count)
		}
	})
	if body == "" {
		return nil
	}
	return mygo.NewNotification(mygo.NotificationOptions{ID: "package-updates", Title: "Fennec", Body: body}).ShowContext(ctx)
}

func (d *Desktop) WindowStyle(ctx context.Context, dark, pinned bool) {
	if w := mygo.CallerWindow(ctx); w != nil {
		theme := mygo.ThemeLight
		if dark {
			theme = mygo.ThemeDark
		}
		w.SetWindowButtonsTheme(theme)
		w.SetAlwaysOnTop(pinned)
	}
}

func (d *Desktop) Copy(text string) { mygo.Clipboard.WriteText(text) }
