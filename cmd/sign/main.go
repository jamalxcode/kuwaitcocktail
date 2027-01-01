// Command sign signs a release, so that the browser accepts it as an update:
//
//	go run ./cmd/sign build/Kuwait-Cocktail-1.2.3.dmg 1.2.3
//	go run ./cmd/sign -new    makes the key, once
//
// The private key stays outside the repository. Without it no update can be made that
// existing copies accept, so keep a backup in a safe place.
package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jamalxcode/kuwaitcocktail/internal/browser"
)

func main() {
	home, err := os.UserHomeDir()
	check(err)
	path := filepath.Join(home, ".config", "kuwaitcocktail", "update.key")
	if len(os.Args) == 2 && os.Args[1] == "-new" {
		pub, key, err := ed25519.GenerateKey(nil)
		check(err)
		check(os.MkdirAll(filepath.Dir(path), 0o700))
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) // never over an existing one
		check(err)
		_, err = f.WriteString(base64.StdEncoding.EncodeToString(key.Seed()) + "\n")
		check(err)
		check(f.Close())
		fmt.Println(base64.StdEncoding.EncodeToString(pub))
		return
	}
	if len(os.Args) != 3 {
		check(fmt.Errorf("usage: sign file version"))
	}
	b, err := os.ReadFile(path)
	check(err)
	seed := make([]byte, 64)
	n, err := base64.StdEncoding.Decode(seed, b)
	check(err)
	if n != ed25519.SeedSize {
		check(fmt.Errorf("%s is damaged", path))
	}
	key := ed25519.NewKeyFromSeed(seed[:n])
	if base64.StdEncoding.EncodeToString(key.Public().(ed25519.PublicKey)) != browser.UpdateKey {
		check(fmt.Errorf("the key in %s is not the one the browser trusts", path))
	}
	file, err := os.ReadFile(os.Args[1])
	check(err)
	sum := sha256.Sum256(file)
	sig := ed25519.Sign(key, browser.UpdateMessage(os.Args[2], sum[:]))
	check(os.WriteFile(os.Args[1]+".sig", []byte(base64.StdEncoding.EncodeToString(sig)+"\n"), 0o644))
	fmt.Println("Signed", os.Args[1])
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "sign:", err)
		os.Exit(1)
	}
}
