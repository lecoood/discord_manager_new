//go:build windows && cgo

package main

import "testing"

func TestDesktopTrayLabelsFollowLanguage(t *testing.T) {
	manager := &desktopTrayManager{}

	manager.UpdateLanguage("en-US")
	english := manager.labels()
	if english.show != "Show Window" || english.exit != "Exit Application" {
		t.Fatalf("unexpected english labels: %+v", english)
	}

	manager.UpdateLanguage("")
	chinese := manager.labels()
	if chinese.show != "\u663e\u793a\u7a97\u53e3" || chinese.exit != "\u9000\u51fa\u7a0b\u5e8f" {
		t.Fatalf("unexpected chinese labels: %+v", chinese)
	}
}
