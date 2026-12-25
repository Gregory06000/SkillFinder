//go:build windows

package vault

import (
	"bytes"
	"fmt"
	"syscall"
	"unsafe"
)

// Sous Windows, la clé est chiffrée par DPAPI : le fichier copié sur un autre
// ordinateur, ou lu depuis un autre compte, est inutilisable.
const keyProtection = "dpapi"

const cryptProtectUIForbidden = 0x1

var (
	crypt32       = syscall.NewLazyDLL("crypt32.dll")
	procProtect   = crypt32.NewProc("CryptProtectData")
	procUnprotect = crypt32.NewProc("CryptUnprotectData")
)

type dataBlob struct {
	size uint32
	data *byte
}

func protectKey(key []byte) ([]byte, error) { return dpapi(procProtect, key) }

func unprotectKey(mode string, blob []byte) ([]byte, error) {
	if mode != keyProtection {
		return nil, fmt.Errorf("protection inconnue : %s", mode)
	}
	return dpapi(procUnprotect, blob)
}

func dpapi(proc *syscall.LazyProc, in []byte) ([]byte, error) {
	if len(in) == 0 {
		return nil, fmt.Errorf("données vides")
	}
	if err := proc.Find(); err != nil {
		return nil, err
	}
	src := dataBlob{size: uint32(len(in)), data: &in[0]}
	var dst dataBlob
	ok, _, err := proc.Call(
		uintptr(unsafe.Pointer(&src)), 0, 0, 0, 0,
		cryptProtectUIForbidden, uintptr(unsafe.Pointer(&dst)),
	)
	if ok == 0 {
		return nil, err
	}
	defer syscall.LocalFree(syscall.Handle(uintptr(unsafe.Pointer(dst.data))))
	return bytes.Clone(unsafe.Slice(dst.data, dst.size)), nil
}
