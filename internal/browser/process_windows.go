//go:build windows

package browser

import (
	"fmt"
	"syscall"
	"unsafe"
)

var (
	user32DLL            = syscall.NewLazyDLL("user32.dll")
	waitForInputIdleProc = user32DLL.NewProc("WaitForInputIdle")
)

func startChromeProcess(commandLine string, cfg launchConfig) (int, error) {
	commandLinePtr, err := syscall.UTF16PtrFromString(commandLine)
	if err != nil {
		return 0, fmt.Errorf("encode command line: %w", err)
	}

	var startupInfo syscall.StartupInfo
	var processInfo syscall.ProcessInformation
	startupInfo.Cb = uint32(unsafe.Sizeof(startupInfo))
	startupInfo.Flags = syscall.STARTF_USESHOWWINDOW
	startupInfo.ShowWindow = showModeValue(cfg.ShowMode)

	if err := syscall.CreateProcess(
		nil,
		commandLinePtr,
		nil,
		nil,
		false,
		0,
		nil,
		nil,
		&startupInfo,
		&processInfo,
	); err != nil {
		return 0, err
	}
	defer syscall.CloseHandle(processInfo.Thread)
	defer syscall.CloseHandle(processInfo.Process)

	if cfg.WaitForExit {
		if _, err := syscall.WaitForSingleObject(processInfo.Process, syscall.INFINITE); err != nil {
			return 0, fmt.Errorf("wait for chrome exit: %w", err)
		}
	} else {
		_, _, _ = waitForInputIdleProc.Call(uintptr(processInfo.Process), uintptr(1000))
	}

	return int(processInfo.ProcessId), nil
}

func showModeValue(mode int) uint16 {
	switch mode {
	case 1:
		return 0
	case 2:
		return 1
	case 3:
		return 2
	case 4:
		return 3
	case 5:
		return 4
	default:
		return 6
	}
}
