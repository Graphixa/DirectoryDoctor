//go:build windows

package config

import (
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	credTypeGeneric         = 1
	credPersistLocalMachine = 2
)

var credTarget = "DirectoryDoctor/llmAPIKey"

var (
	modadvapi32     = windows.NewLazySystemDLL("advapi32.dll")
	procCredWriteW  = modadvapi32.NewProc("CredWriteW")
	procCredReadW   = modadvapi32.NewProc("CredReadW")
	procCredDeleteW = modadvapi32.NewProc("CredDeleteW")
	procCredFree    = modadvapi32.NewProc("CredFree")
)

type credentialW struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        windows.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

func platformSet(secret string) error {
	if secret == "" {
		return platformDelete()
	}
	target, err := windows.UTF16PtrFromString(credTarget)
	if err != nil {
		return err
	}
	blob := []byte(secret)
	cred := credentialW{
		Type:               credTypeGeneric,
		TargetName:         target,
		CredentialBlobSize: uint32(len(blob)),
		CredentialBlob:     &blob[0],
		Persist:            credPersistLocalMachine,
	}
	r1, _, e := procCredWriteW.Call(uintptr(unsafe.Pointer(&cred)), 0)
	runtime.KeepAlive(cred)
	runtime.KeepAlive(blob)
	if r1 == 0 {
		return errno(e)
	}
	return nil
}

func platformGet() (string, error) {
	target, err := windows.UTF16PtrFromString(credTarget)
	if err != nil {
		return "", err
	}
	var cred *credentialW
	r1, _, e := procCredReadW.Call(uintptr(unsafe.Pointer(target)), credTypeGeneric, 0, uintptr(unsafe.Pointer(&cred)))
	if r1 == 0 {
		if e == windows.ERROR_NOT_FOUND {
			return "", nil
		}
		return "", errno(e)
	}
	defer procCredFree.Call(uintptr(unsafe.Pointer(cred)))
	if cred == nil || cred.CredentialBlob == nil || cred.CredentialBlobSize == 0 {
		return "", nil
	}
	return string(unsafe.Slice(cred.CredentialBlob, cred.CredentialBlobSize)), nil
}

func platformDelete() error {
	target, err := windows.UTF16PtrFromString(credTarget)
	if err != nil {
		return err
	}
	r1, _, e := procCredDeleteW.Call(uintptr(unsafe.Pointer(target)), credTypeGeneric, 0)
	if r1 == 0 {
		if e == windows.ERROR_NOT_FOUND {
			return nil
		}
		return errno(e)
	}
	return nil
}

func errno(e error) error {
	if e == nil || e == syscall.Errno(0) {
		return syscall.EINVAL
	}
	return e
}
