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

func GenerateActivationCode(customer string, validHours int, privateKey ed25519.PrivateKey) (*ActivationCode, string, error) {
	now := time.Now()
	issuedAt := now.Format(time.RFC3339)
	expiresAt := now.Add(time.Duration(validHours) * time.Hour).Format(time.RFC3339)

	nonce := make([]byte, 16)
	rand.Read(nonce)

	activationID := fmt.Sprintf("ACT-%s-%04d", now.Format("20060102"), 1)

	payload := ActivationPayload{
		Product:          "etl-flow",
		ActivationID:     activationID,
		Customer:         customer,
		IssuedAt:         issuedAt,
		ExpiresAt:        expiresAt,
		ValidHours:       validHours,
		Features:         []string{"flow_graph"},
		LicenseExpiresAt: "2099-12-31T23:59:59+08:00",
		Nonce:            fmt.Sprintf("%x", nonce),
	}

	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, "", err
	}

	sig := ed25519.Sign(privateKey, payloadBytes)
	signature := base64.StdEncoding.EncodeToString(sig)

	code := &ActivationCode{
		Payload:   payload,
		Signature: signature,
	}

	codeBytes, _ := json.Marshal(code)
	encoded := base64.RawURLEncoding.EncodeToString(codeBytes)

	formatted := formatActivationCode(encoded)

	return code, formatted, nil
}

func formatActivationCode(encoded string) string {
	const prefix = "ETL-ACT-"
	const chunkSize = 4

	maxLen := 24
	if len(encoded) > maxLen {
		encoded = encoded[:maxLen]
	}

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
	input = strings.TrimPrefix(input, "ETL-ACT-")
	input = strings.ReplaceAll(input, "-", "")

	data, err := base64.RawURLEncoding.DecodeString(input)
	if err != nil {
		data, err = base64.StdEncoding.DecodeString(input)
		if err != nil {
			data = []byte(input)
		}
	}

	var code ActivationCode
	if err := json.Unmarshal(data, &code); err != nil {
		var direct struct {
			Payload   ActivationPayload `json:"payload"`
			Signature string             `json:"signature"`
		}
		if err := json.Unmarshal(data, &direct); err != nil {
			return nil, fmt.Errorf("解析激活码失败: %w", err)
		}
		code = ActivationCode(direct)
	}

	return &code, nil
}

func GenerateKeyPair() (ed25519.PrivateKey, ed25519.PublicKey, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	return priv, pub, err
}
