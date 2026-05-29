//go:build !windows

package license

func dpapiEncrypt(plaintext []byte) ([]byte, error) {
	return plaintext, nil
}

func dpapiDecrypt(ciphertext []byte) ([]byte, error) {
	return ciphertext, nil
}
