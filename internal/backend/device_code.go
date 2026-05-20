package backend

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

type deviceIdentity struct {
	MachineGuid  string
	VolumeSerial string
	Hostname     string
}

type deviceCodeMeta struct {
	SystemDrive     string
	HasMachineGuid  bool
	HasVolumeSerial bool
	HasHostname     bool
}

func buildDeviceCode(identity deviceIdentity) string {
	raw := strings.Join([]string{
		normalizeFingerprintPart(identity.MachineGuid),
		normalizeFingerprintPart(identity.VolumeSerial),
		normalizeFingerprintPart(identity.Hostname),
	}, "|")

	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func normalizeFingerprintPart(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}
