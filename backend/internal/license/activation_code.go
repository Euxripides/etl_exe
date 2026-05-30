package license

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

func GenerateActivationCode(customer, machineID string, validHours int, licenseExpiresAt string, privateKey ed25519.PrivateKey) (*ActivationCode, string, error) {
	now := time.Now()
	issuedAt := now.Format(time.RFC3339)
	expiresAt := now.Add(time.Duration(validHours) * time.Hour).Format(time.RFC3339)

	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return nil, "", err
	}
	if licenseExpiresAt == "" {
		licenseExpiresAt = "2099-12-31T23:59:59+08:00"
	}

	payload := ActivationPayload{
		Product:          "etl-flow",
		ActivationID:     fmt.Sprintf("ACT-%s-%04d", now.Format("20060102"), 1),
		MachineID:        machineID,
		Customer:         customer,
		IssuedAt:         issuedAt,
		ExpiresAt:        expiresAt,
		ValidHours:       validHours,
		Features:         []string{"flow_graph"},
		LicenseExpiresAt: licenseExpiresAt,
		Nonce:            fmt.Sprintf("%x", nonce),
	}

	code, err := SignActivationPayload(payload, privateKey)
	if err != nil {
		return nil, "", err
	}

	formatted, err := EncodeActivationCode(code)
	if err != nil {
		return nil, "", err
	}

	return code, formatted, nil
}

func SignActivationPayload(payload ActivationPayload, privateKey ed25519.PrivateKey) (*ActivationCode, error) {
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	sig := ed25519.Sign(privateKey, payloadBytes)
	return &ActivationCode{
		Payload:   payload,
		Signature: base64.StdEncoding.EncodeToString(sig),
	}, nil
}

func EncodeActivationCode(code *ActivationCode) (string, error) {
	codeBytes, err := json.Marshal(code)
	if err != nil {
		return "", err
	}
	encoded := base64.RawURLEncoding.EncodeToString(codeBytes)
	return FormatActivationCode(encoded), nil
}

func FormatActivationCode(encoded string) string {
	const prefix = "ETL-ACT-"
	const chunkSize = 4

	var parts []string
	for i := 0; i < len(encoded); i += chunkSize {
		end := i + chunkSize
		if end > len(encoded) {
			end = len(encoded)
		}
		parts = append(parts, encoded[i:end])
	}

	return prefix + strings.Join(parts, "-")
}

func ParseActivationCode(input string) (*ActivationCode, error) {
	input = strings.TrimSpace(input)

	var data []byte
	if strings.HasPrefix(input, "ETL-ACT-") {
		encoded := strings.TrimPrefix(input, "ETL-ACT-")
		encoded = strings.NewReplacer("-", "", " ", "", "\r", "", "\n", "", "\t", "").Replace(encoded)

		decoded, err := base64.RawURLEncoding.DecodeString(encoded)
		if err != nil {
			decoded, err = base64.StdEncoding.DecodeString(encoded)
			if err != nil {
				return nil, ErrInvalidFormat
			}
		}
		data = decoded
	} else {
		var err error
		data, err = base64.RawURLEncoding.DecodeString(input)
		if err != nil {
			data, err = base64.StdEncoding.DecodeString(input)
			if err != nil {
				data = []byte(input)
			}
		}
	}

	var code ActivationCode
	if err := json.Unmarshal(data, &code); err != nil {
		var direct struct {
			Payload   ActivationPayload `json:"payload"`
			Signature string            `json:"signature"`
		}
		if err := json.Unmarshal(data, &direct); err != nil {
			return nil, fmt.Errorf("parse activation code failed: %w", err)
		}
		code = ActivationCode(direct)
	}

	return &code, nil
}

func GenerateKeyPair() (ed25519.PrivateKey, ed25519.PublicKey, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	return priv, pub, err
}
