package main

import (
	"crypto/rand"
	"errors"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"syscall"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"myclash/internal/client"
	"myclash/internal/desktop"
)

func vault(create bool) ([]byte, error) {
	secrets := mygo.Secrets.Service("dev.myclash.desktop")
	k, e := secrets.Get("profiles-v1")
	if create && errors.Is(e, mygo.ErrSecretNotFound) {
		k = make([]byte, 32)
		rand.Read(k)
		e = secrets.Set("profiles-v1", k)
	}
	return k, e
}

func main() {
	if client.WorkerMode() {
		os.Exit(client.RunWorker())
	}
	app := mygo.App
	app.SetName("myclash")
	app.SetVersion(desktop.Version)
	if !app.RequestSingleInstanceLock() {
		return
	}
	root, e := os.UserConfigDir()
	if e != nil {
		log.Fatal(e)
	}
	dir := filepath.Join(root, "myclash")
	var win atomic.Pointer[mygo.Window]
	var service *client.Service
	var tray *mygo.Tray
	var flyout *mygo.Window
	var quitting bool
	a := &desktop.App{}
	show := func(page int) {
		if w := win.Load(); w != nil {
			if page >= 0 {
				a.Navigate(page)
			}
			w.Show()
			w.Focus()
		}
	}
	app.OnSecondInstance(func([]string, string) { show(-1) })
	app.OnActivate(func(visible bool) {
		if !visible {
			show(-1)
		}
	})
	item := func(title string, fn func()) *mygo.MenuItem {
		return &mygo.MenuItem{Label: title, Click: func(*mygo.MenuItem, *mygo.Window) { fn() }}
	}
	if runtime.GOOS == "windows" {
		app.SetMenu(nil)
	} else {
		settings := item("设置…", func() { show(5) })
		settings.Accelerator = "CmdOrCtrl+,"
		app.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
			{Label: "myclash", Submenu: []*mygo.MenuItem{{Role: mygo.RoleAbout}, settings, mygo.Separator(), {Role: mygo.RoleQuit}}},
			{Label: "文件", Submenu: []*mygo.MenuItem{{Role: mygo.RoleClose}}},
			{Role: mygo.RoleEditMenu}, {Role: mygo.RoleWindowMenu},
		}))
	}
	app.WhenReady(func() {
		if runtime.GOOS == "darwin" && app.Dock != nil {
			_ = app.Dock.SetIcon(desktop.Icon(512, false))
		}
		toggle := item("连接", func() {
			v := service.View()
			if v.Active == "" || !v.Online() {
				show(0)
			}
			a.Toggle()
		})
		var lastTheme string
		syncToggle := func() {
			if quitting {
				return
			}
			v := service.View()
			if src := desktop.ThemeSource(v.Theme); string(src) != lastTheme {
				lastTheme = string(src)
				mygo.Theme.SetSource(src)
			}
			if flyout != nil {
				flyout.Invalidate()
			}
			label := "连接"
			if v.Active == "" {
				label = "导入订阅…"
			}
			if v.Online() {
				label = "断开连接"
			}
			if toggle.Label != label {
				toggle.SetLabel(label)
			}
			if toggle.Disabled != (v.Busy != "" || v.Locked) {
				toggle.SetEnabled(v.Busy == "" && !v.Locked)
			}
		}
		service = client.New(dir, client.CorePath(), vault, func() {
			if w := win.Load(); w != nil {
				w.Update(syncToggle)
			}
		})
		a.Backend = service
		opts := mygo.WindowOptions{Title: "myclash", Width: 1192, Height: 778, MinWidth: 900, MinHeight: 600, StateKey: "myclash-main", Content: ui.View(a.View)}
		if runtime.GOOS == "darwin" {
			opts.TitleBarStyle = mygo.TitleBarHiddenInset
			opts.TitleBarHeight = 46
		}
		w := mygo.NewWindow(opts)
		a.Window = w
		win.Store(w)
		syncToggle()
		menu := mygo.NewMenu([]*mygo.MenuItem{
			item("显示 myclash", func() { show(0) }),
			mygo.Separator(), toggle,
			item("代理节点", func() { show(1) }), item("订阅管理", func() { show(2) }),
			mygo.Separator(), item("设置…", func() { show(5) }), {Role: mygo.RoleQuit},
		})
		if runtime.GOOS == "darwin" {
			menu = nil
		}
		tray, e = mygo.NewTray(mygo.TrayOptions{ID: "myclash.main", Icon: desktop.Icon(36, true), IconIsTemplate: true, ToolTip: "myclash", Menu: menu})
		if e != nil {
			log.Println("tray:", e)
		} else if runtime.GOOS == "darwin" {
			flyout = a.NewTrayPanel(tray, show)
		}
		mygo.Theme.OnUpdated(func() {
			if quitting {
				return
			}
			if w := win.Load(); w != nil {
				w.Invalidate()
			}
			if flyout != nil {
				flyout.Invalidate()
			}
		})
		w.OnClose(func(ev *mygo.CloseEvent) {
			if quitting {
				return
			}
			if tray != nil {
				ev.PreventDefault()
				w.Hide()
			} else {
				app.Quit()
			}
		})
		w.Invalidate()
	})
	app.OnBeforeQuit(func(*mygo.QuitEvent) { quitting = true })
	app.OnQuitCanceled(func() { quitting = false })
	app.OnWillQuit(func(*mygo.QuitEvent) {
		win.Store(nil)
		if tray != nil {
			tray.Destroy()
		}
		if service != nil {
			service.Close()
		}
	})
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	go func() { <-ch; app.Quit() }()
	if e = app.Run(); e != nil {
		log.Fatal(e)
	}
}
