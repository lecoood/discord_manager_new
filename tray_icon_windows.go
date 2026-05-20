//go:build windows

package main

import _ "embed"

var (
	//go:embed build/windows/icon.ico
	desktopTrayIconICO []byte
)
