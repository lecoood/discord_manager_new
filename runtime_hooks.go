package main

import wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

var (
	runtimeWindowShow       = wailsruntime.WindowShow
	runtimeWindowHide       = wailsruntime.WindowHide
	runtimeWindowUnminimise = wailsruntime.WindowUnminimise
	runtimeQuit             = wailsruntime.Quit
	runtimeEventsEmit       = wailsruntime.EventsEmit
	runtimeMessageDialog    = wailsruntime.MessageDialog
)
