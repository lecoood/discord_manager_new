package backend

import "testing"

func TestBuildDeviceCodeDeterministicAndNormalized(t *testing.T) {
	first := buildDeviceCode(deviceIdentity{
		MachineGuid:  " ABCD-1234 ",
		VolumeSerial: "00FFAA11",
		Hostname:     "MyHost",
	})
	second := buildDeviceCode(deviceIdentity{
		MachineGuid:  "abcd-1234",
		VolumeSerial: "00ffaa11",
		Hostname:     "myhost",
	})

	if first != second {
		t.Fatalf("device code should be stable after normalization: %q != %q", first, second)
	}
	if len(first) != 64 {
		t.Fatalf("device code should be 64 hex chars, got %d", len(first))
	}
}

func TestBuildDeviceCodeEmptyInputsStillReturnsStableHash(t *testing.T) {
	code := buildDeviceCode(deviceIdentity{})
	if len(code) != 64 {
		t.Fatalf("device code should be 64 hex chars, got %d", len(code))
	}

	again := buildDeviceCode(deviceIdentity{})
	if code != again {
		t.Fatalf("empty-input hash should be stable: %q != %q", code, again)
	}
}
