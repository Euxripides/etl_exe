package license

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
)

var publicKeyHex = "6c6f636b656420696e20746865207661756c74206f662074686520676f64730a"

func VerifySignature(code *ActivationCode) bool {
	payloadBytes, err := json.Marshal(code.Payload)
	if err != nil {
		return false
	}

	sig, err := decodeSignature(code.Signature)
	if err != nil {
		return false
	}

	publicKeyBytes, err := hex.DecodeString(publicKeyHex)
	if err != nil || len(publicKeyBytes) != ed25519.PublicKeySize {
		return false
	}

	return ed25519.Verify(ed25519.PublicKey(publicKeyBytes), payloadBytes, sig)
}

func SignPayload(payload interface{}, privateKey ed25519.PrivateKey) (string, error) {
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	sig := ed25519.Sign(privateKey, payloadBytes)
	return base64.StdEncoding.EncodeToString(sig), nil
}

func decodeSignature(signature string) ([]byte, error) {
	sig, err := base64.StdEncoding.DecodeString(signature)
	if err == nil && len(sig) == ed25519.SignatureSize {
		return sig, nil
	}
	return hex.DecodeString(signature)
}
