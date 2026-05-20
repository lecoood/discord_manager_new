//go:build !windows

package backend

import (
	"fmt"
	"os"
	"strings"
)

func generateDeviceCode() (string, deviceCodeMeta, error) {
	meta := deviceCodeMeta{}
	identity := deviceIdentity{}

	hostname, err := os.Hostname()
	if err == nil && strings.TrimSpace(hostname) != "" {
		identity.Hostname = hostname
		meta.HasHostname = true
	}

	code := buildDeviceCode(identity)
	if meta.HasHostname {
		return code, meta, nil
	}
	if err != nil {
		return code, meta, err
	}
	return code, meta, fmt.Errorf("hostname unavailable")
}
