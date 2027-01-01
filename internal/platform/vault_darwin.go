package platform

/*
#cgo LDFLAGS: "${SRCDIR}/vault/libkcvault.a" -L/usr/lib/swift -framework CryptoKit -framework Foundation
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
int32_t kcVaultSeal(const void *secret, intptr_t n, const void *label, intptr_t labelN, void **out, intptr_t *outN);
int32_t kcVaultOpen(const void *blob, intptr_t n, const void *label, intptr_t labelN, void **out, intptr_t *outN);
void kcVaultFree(void *p, intptr_t n);
*/
import "C"

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"unsafe"
)

// vault keeps each secret in its own encrypted file. There is deliberately no
// fallback: if the Secure Enclave cannot be used, nothing is written.
// The cryptography is in vault/vault.swift.
type vault struct{ dir string }

// NewSecrets returns the encrypted store in the app's support folder.
func NewSecrets(dir string) Secrets { return vault{dir} }

var (
	errNoEnclave = errors.New("This Mac has no Secure Enclave, so the key cannot be stored safely and was not saved.")
	errLocked    = errors.New("The saved key could not be unlocked on this Mac. Remove it and add it again in Settings.")
	errSeal      = errors.New("The Secure Enclave could not encrypt the key, so it was not saved.")
)

func (v vault) path(name string) string { return filepath.Join(v.dir, name+".sealed") }

func (v vault) Has(name string) bool {
	_, err := os.Stat(v.path(name))
	return err == nil
}

func (v vault) Get(name string) (string, error) {
	b, err := os.ReadFile(v.path(name))
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	s, err := unseal(name, b)
	var f struct{ Version int }
	if err == nil && json.Unmarshal(b, &f) == nil && f.Version < 2 {
		v.Set(name, s) // upgrade; the old file stays if this fails
	}
	return s, err
}

func (v vault) Set(name, value string) error {
	if value == "" {
		if err := os.Remove(v.path(name)); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	b, err := seal(name, value)
	if err != nil {
		return err
	}
	if got, err := unseal(name, b); err != nil || got != value { // never replace a good file with a bad one
		return errSeal
	}
	if err := os.MkdirAll(v.dir, 0o700); err != nil {
		return err
	}
	tmp := v.path(name) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil { // already encrypted
		return err
	}
	return os.Rename(tmp, v.path(name))
}

func label(name string) string { return "com.jamalxcode.kuwaitcocktail/v1/" + name }

func seal(name, value string) ([]byte, error) {
	in := C.CString(value)
	defer func() {
		C.memset_s(unsafe.Pointer(in), C.rsize_t(len(value)), 0, C.rsize_t(len(value)))
		C.free(unsafe.Pointer(in))
	}()
	out, st := call(label(name), func(l unsafe.Pointer, n C.intptr_t, o *unsafe.Pointer, on *C.intptr_t) C.int32_t {
		return C.kcVaultSeal(unsafe.Pointer(in), C.intptr_t(len(value)), l, n, o, on)
	})
	switch st {
	case 0:
		return []byte(out), nil
	case 1:
		return nil, errNoEnclave
	}
	return nil, errSeal
}

func unseal(name string, blob []byte) (string, error) {
	in := C.CBytes(blob)
	defer C.free(in)
	out, st := call(label(name), func(l unsafe.Pointer, n C.intptr_t, o *unsafe.Pointer, on *C.intptr_t) C.int32_t {
		return C.kcVaultOpen(in, C.intptr_t(len(blob)), l, n, o, on)
	})
	switch st {
	case 0:
		return out, nil
	case 1:
		return "", errNoEnclave
	}
	return "", errLocked
}

func call(l string, f func(unsafe.Pointer, C.intptr_t, *unsafe.Pointer, *C.intptr_t) C.int32_t) (string, int) {
	cl := C.CString(l)
	defer C.free(unsafe.Pointer(cl))
	var out unsafe.Pointer
	var n C.intptr_t
	st := f(unsafe.Pointer(cl), C.intptr_t(len(l)), &out, &n)
	if out == nil {
		return "", int(st)
	}
	s := C.GoStringN((*C.char)(out), C.int(n))
	C.kcVaultFree(out, n)
	return s, int(st)
}
