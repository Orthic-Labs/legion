//go:build windows

package council

import (
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

// credential is the CREDENTIALW structure of the Windows credential store.
type credential struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        syscall.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

// osCredential is read_windows_credential: a generic credential from the
// Windows credential store, or "" when there is none. The blob is UTF-16 when
// it holds a zero byte, else UTF-8.
func osCredential(name string) string {
	advapi := syscall.NewLazyDLL("advapi32.dll")
	read := advapi.NewProc("CredReadW")
	free := advapi.NewProc("CredFree")
	target, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return ""
	}
	var cred *credential
	ok, _, _ := read.Call(uintptr(unsafe.Pointer(target)), 1, 0, uintptr(unsafe.Pointer(&cred)))
	if ok == 0 || cred == nil {
		return ""
	}
	defer free.Call(uintptr(unsafe.Pointer(cred)))
	size := int(cred.CredentialBlobSize)
	if size == 0 || cred.CredentialBlob == nil {
		return ""
	}
	raw := append([]byte(nil), unsafe.Slice(cred.CredentialBlob, size)...)
	var text string
	if hasZero(raw) {
		units := make([]uint16, 0, len(raw)/2)
		for i := 0; i+1 < len(raw); i += 2 {
			units = append(units, uint16(raw[i])|uint16(raw[i+1])<<8)
		}
		text = string(utf16.Decode(units))
	} else {
		text = strings.ToValidUTF8(string(raw), "�")
	}
	return strings.TrimSpace(text)
}

func hasZero(b []byte) bool {
	for _, c := range b {
		if c == 0 {
			return true
		}
	}
	return false
}
