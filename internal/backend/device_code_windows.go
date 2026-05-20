//go:build windows

package backend

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func generateDeviceCode() (string, deviceCodeMeta, error) {
	meta := deviceCodeMeta{
		SystemDrive: systemDriveRoot(),
	}
	identity := deviceIdentity{}
	var warnings []string

	machineGuid, err := readMachineGuid()
	if err != nil {
		warnings = append(warnings, "machine_guid="+err.Error())
	} else if machineGuid != "" {
		identity.MachineGuid = machineGuid
		meta.HasMachineGuid = true
	}

	volumeSerial, err := readVolumeSerial(meta.SystemDrive)
	if err != nil {
		warnings = append(warnings, "volume_serial="+err.Error())
	} else if volumeSerial != "" {
		identity.VolumeSerial = volumeSerial
		meta.HasVolumeSerial = true
	}

	hostname, err := os.Hostname()
	if err != nil {
		warnings = append(warnings, "hostname="+err.Error())
	} else if strings.TrimSpace(hostname) != "" {
		identity.Hostname = hostname
		meta.HasHostname = true
	}

	code := buildDeviceCode(identity)
	if len(warnings) == 0 {
		return code, meta, nil
	}
	return code, meta, errors.New(strings.Join(warnings, "; "))
}

func systemDriveRoot() string {
	drive := strings.TrimSpace(os.Getenv("SystemDrive"))
	if drive == "" {
		drive = "C:"
	}
	if !strings.HasSuffix(drive, "\\") {
		drive += "\\"
	}
	return drive
}

func readMachineGuid() (string, error) {
	key, err := openMachineGuidKey()
	if err != nil {
		return "", err
	}
	defer key.Close()

	value, _, err := key.GetStringValue("MachineGuid")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(value), nil
}

func openMachineGuidKey() (registry.Key, error) {
	for _, access := range []uint32{
		registry.QUERY_VALUE | registry.WOW64_64KEY,
		registry.QUERY_VALUE,
	} {
		key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Cryptography`, access)
		if err == nil {
			return key, nil
		}
	}
	return 0, fmt.Errorf("open HKLM\\SOFTWARE\\Microsoft\\Cryptography failed")
}

func readVolumeSerial(root string) (string, error) {
	ptr, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return "", err
	}

	var serial uint32
	var maxComponentLength uint32
	var fileSystemFlags uint32
	if err := windows.GetVolumeInformation(ptr, nil, 0, &serial, &maxComponentLength, &fileSystemFlags, nil, 0); err != nil {
		return "", err
	}

	return fmt.Sprintf("%08x", serial), nil
}
