//go:build windows && cgo

package main

import (
	"strings"
	"sync"

	"github.com/energye/systray"
)

type desktopTrayManager struct {
	app *App

	mu       sync.RWMutex
	language string
	started  bool
	ready    bool
	endLoop  func()

	showItem *systray.MenuItem
	exitItem *systray.MenuItem
}

type trayMenuLabels struct {
	show    string
	exit    string
	tooltip string
}

func newDesktopTrayManager(app *App) *desktopTrayManager {
	return &desktopTrayManager{
		app: app,
	}
}

func (t *desktopTrayManager) Start(language string) error {
	if t == nil {
		return nil
	}

	t.UpdateLanguage(language)

	t.mu.Lock()
	if t.started {
		t.mu.Unlock()
		return nil
	}
	startLoop, endLoop := systray.RunWithExternalLoop(t.onReady, t.onExit)
	t.started = true
	t.endLoop = endLoop
	t.mu.Unlock()

	if startLoop != nil {
		startLoop()
	}
	return nil
}

func (t *desktopTrayManager) Shutdown() {
	if t == nil {
		return
	}

	t.mu.Lock()
	if !t.started {
		t.mu.Unlock()
		return
	}
	endLoop := t.endLoop
	t.started = false
	t.ready = false
	t.endLoop = nil
	t.showItem = nil
	t.exitItem = nil
	t.mu.Unlock()

	if endLoop != nil {
		endLoop()
	}
}

func (t *desktopTrayManager) UpdateLanguage(language string) {
	if t == nil {
		return
	}
	if strings.TrimSpace(language) == "" {
		language = "zh-CN"
	}

	t.mu.Lock()
	t.language = language
	labels := t.labelsLocked()
	ready := t.ready
	showItem := t.showItem
	exitItem := t.exitItem
	t.mu.Unlock()

	if ready {
		systray.SetTooltip(labels.tooltip)
	}
	if showItem != nil {
		showItem.SetTitle(labels.show)
		showItem.SetTooltip(labels.show)
	}
	if exitItem != nil {
		exitItem.SetTitle(labels.exit)
		exitItem.SetTooltip(labels.exit)
	}
}

func (t *desktopTrayManager) labels() trayMenuLabels {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.labelsLocked()
}

func (t *desktopTrayManager) labelsLocked() trayMenuLabels {
	if strings.EqualFold(strings.TrimSpace(t.language), "en-US") {
		return trayMenuLabels{
			show:    "Show Window",
			exit:    "Exit Application",
			tooltip: "Discord Manager",
		}
	}

	return trayMenuLabels{
		show:    "\u663e\u793a\u7a97\u53e3",
		exit:    "\u9000\u51fa\u7a0b\u5e8f",
		tooltip: "Discord Manager",
	}
}

func (t *desktopTrayManager) onReady() {
	if len(desktopTrayIconICO) > 0 {
		systray.SetIcon(desktopTrayIconICO)
	}

	systray.SetOnClick(func(menu systray.IMenu) {
		if t != nil && t.app != nil {
			go t.app.showWindow("")
		}
	})
	systray.SetOnRClick(func(menu systray.IMenu) {
		if menu != nil {
			_ = menu.ShowMenu()
		}
	})

	systray.ResetMenu()
	labels := t.labels()

	showItem := systray.AddMenuItem(labels.show, labels.show)
	showItem.Click(func() {
		if t != nil && t.app != nil {
			go t.app.showWindow("")
		}
	})

	exitItem := systray.AddMenuItem(labels.exit, labels.exit)
	exitItem.Click(func() {
		if t != nil && t.app != nil {
			go t.app.ExitApplication()
		}
	})

	t.mu.Lock()
	t.ready = true
	t.showItem = showItem
	t.exitItem = exitItem
	t.mu.Unlock()

	systray.SetTooltip(labels.tooltip)
}

func (t *desktopTrayManager) onExit() {}
