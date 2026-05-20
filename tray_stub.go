//go:build !windows || !cgo

package main

type desktopTrayManager struct{}

func newDesktopTrayManager(app *App) *desktopTrayManager {
	return &desktopTrayManager{}
}

func (t *desktopTrayManager) Start(language string) error {
	return nil
}

func (t *desktopTrayManager) Shutdown() {}

func (t *desktopTrayManager) UpdateLanguage(language string) {}
