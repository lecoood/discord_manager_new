//go:build !windows

package browser

import "fmt"

func startChromeProcess(commandLine string, cfg launchConfig) (int, error) {
	return 0, fmt.Errorf("direct chrome process launch is only implemented on windows")
}
