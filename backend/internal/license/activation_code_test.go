package license

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"testing"
	"time"
)

func withTestPublicKey(t *testing.T) ed25519.PrivateKey {
	t.Helper()

	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey() error = %v", err)
	}

	oldPublicKeyHex := publicKeyHex
	publicKeyHex = hex.EncodeToString(pub)
	t.Cleanup(func() {
		publicKeyHex = oldPublicKeyHex
	})

	return priv
}

func TestActivationCodeRoundTrip(t *testing.T) {
	priv := withTestPublicKey(t)

	code, formatted, err := GenerateActivationCode("Customer", "MACHINE-123", 24, "2099-12-31T23:59:59+08:00", priv)
	if err != nil {
		t.Fatalf("GenerateActivationCode() error = %v", err)
	}
	if code.Payload.MachineID != "MACHINE-123" {
		t.Fatalf("MachineID = %q, want MACHINE-123", code.Payload.MachineID)
	}

	parsed, err := ParseActivationCode(formatted)
	if err != nil {
		t.Fatalf("ParseActivationCode() error = %v", err)
	}
	if !VerifySignature(parsed) {
		t.Fatal("VerifySignature() = false")
	}
	if err := ValidateActivationCodeForMachine(parsed, "MACHINE-123"); err != nil {
		t.Fatalf("ValidateActivationCodeForMachine() error = %v", err)
	}
}

func TestParseActivationJSONPreservesHyphenatedDates(t *testing.T) {
	priv := withTestPublicKey(t)

	payload := ActivationPayload{
		Product:          "etl-flow",
		ActivationID:     "ACT-20260530-0001",
		MachineID:        "MACHINE-123",
		Customer:         "Customer",
		IssuedAt:         time.Now().Add(-time.Hour).Format(time.RFC3339),
		ExpiresAt:        time.Now().Add(time.Hour).Format(time.RFC3339),
		ValidHours:       1,
		Features:         []string{"flow_graph"},
		LicenseExpiresAt: "2099-12-31T23:59:59+08:00",
		Nonce:            "nonce",
	}
	code, err := SignActivationPayload(payload, priv)
	if err != nil {
		t.Fatalf("SignActivationPayload() error = %v", err)
	}

	data, err := json.MarshalIndent(code, "", "  ")
	if err != nil {
		t.Fatalf("MarshalIndent() error = %v", err)
	}
	parsed, err := ParseActivationCode(string(data))
	if err != nil {
		t.Fatalf("ParseActivationCode() error = %v", err)
	}
	if parsed.Payload.ActivationID != payload.ActivationID {
		t.Fatalf("ActivationID = %q, want %q", parsed.Payload.ActivationID, payload.ActivationID)
	}
	if !VerifySignature(parsed) {
		t.Fatal("VerifySignature() = false")
	}
}

func TestMachineMismatch(t *testing.T) {
	priv := withTestPublicKey(t)

	code, _, err := GenerateActivationCode("Customer", "MACHINE-123", 24, "", priv)
	if err != nil {
		t.Fatalf("GenerateActivationCode() error = %v", err)
	}

	if err := ValidateActivationCodeForMachine(code, "OTHER-MACHINE"); err != ErrMachineMismatch {
		t.Fatalf("ValidateActivationCodeForMachine() error = %v, want %v", err, ErrMachineMismatch)
	}
}
