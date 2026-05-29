package license

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
)

var publicKey = ed25519.PublicKey{
	0x6c, 0x6f, 0x63, 0x6b, 0x65, 0x64, 0x20, 0x69,
	0x6e, 0x20, 0x74, 0x68, 0x65, 0x20, 0x76, 0x61,
	0x75, 0x6c, 0x74, 0x20, 0x6f, 0x66, 0x20, 0x74,
	0x68, 0x65, 0x20, 0x67, 0x6f, 0x64, 0x73, 0x0a,
}

func VerifySignature(code *ActivationCode) bool {
	payloadBytes, err := json.Marshal(code.Payload)
	if err != nil {
		return false
	}

	sig, err := base64.StdEncoding.DecodeString(code.Signature)
	if err != nil {
		return false
	}

	return ed25519.Verify(publicKey, payloadBytes, sig)
}

func SignPayload(payload interface{}, privateKey ed25519.PrivateKey) (string, error) {
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	sig := ed25519.Sign(privateKey, payloadBytes)
	return base64.StdEncoding.EncodeToString(sig), nil
}
