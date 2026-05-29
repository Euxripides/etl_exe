//go:build windows

package license

import (
	"syscall"
	"unsafe"
)

var (
	crypt32 = syscall.NewLazyDLL("crypt32.dll")

	procCryptProtectData   = crypt32.NewProc("CryptProtectData")
	procCryptUnprotectData = crypt32.NewProc("CryptUnprotectData")
)

type dataBlob struct {
	cbData uint32
	pbData *byte
}

func dpapiEncrypt(plaintext []byte) ([]byte, error) {
	var inBlob dataBlob
	inBlob.cbData = uint32(len(plaintext))
	inBlob.pbData = &plaintext[0]

	var outBlob dataBlob

	ret, _, _ := procCryptProtectData.Call(
		uintptr(unsafe.Pointer(&inBlob)),
		0,
		0,
		0,
		0,
		1,
		uintptr(unsafe.Pointer(&outBlob)),
	)
	if ret == 0 {
		return plaintext, syscall.GetLastError()
	}

	defer syscall.LocalFree(syscall.Handle(unsafe.Pointer(outBlob.pbData)))

	result := make([]byte, outBlob.cbData)
	copy(result, unsafe.Slice(outBlob.pbData, outBlob.cbData))
	return result, nil
}

func dpapiDecrypt(ciphertext []byte) ([]byte, error) {
	var inBlob dataBlob
	inBlob.cbData = uint32(len(ciphertext))
	inBlob.pbData = &ciphertext[0]

	var outBlob dataBlob

	ret, _, _ := procCryptUnprotectData.Call(
		uintptr(unsafe.Pointer(&inBlob)),
		0,
		0,
		0,
		0,
		1,
		uintptr(unsafe.Pointer(&outBlob)),
	)
	if ret == 0 {
		return ciphertext, syscall.GetLastError()
	}

	defer syscall.LocalFree(syscall.Handle(unsafe.Pointer(outBlob.pbData)))

	result := make([]byte, outBlob.cbData)
	copy(result, unsafe.Slice(outBlob.pbData, outBlob.cbData))
	return result, nil
}
