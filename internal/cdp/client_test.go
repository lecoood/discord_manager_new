package cdp

import (
	"encoding/base64"
	"testing"
)

func TestNormalizeDiscordSuperPropertiesAcceptsCanonicalPayload(t *testing.T) {
	payload := base64.StdEncoding.EncodeToString([]byte(`{"os":"Windows","browser":"Chrome","client_build_number":523061}`))

	if got := normalizeDiscordSuperProperties(payload); got != payload {
		t.Fatalf("expected canonical payload to be preserved, got %q", got)
	}
}

func TestNormalizeDiscordSuperPropertiesRejectsIncompletePayload(t *testing.T) {
	payload := base64.StdEncoding.EncodeToString([]byte(`{"locale":"en-US","ast":[]}`))

	if got := normalizeDiscordSuperProperties(payload); got != "" {
		t.Fatalf("expected incomplete payload to be rejected, got %q", got)
	}
}
