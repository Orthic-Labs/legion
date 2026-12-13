package legioncli

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/Orthic-Labs/legion/internal/identity"
)

const initialKeyID = "host-primary"

func runKeys(args []string, out, errOut io.Writer) int {
	if len(args) == 0 || args[0] != "init" || !(len(args) == 1 || len(args) == 3 && args[1] == "--key-dir" && args[2] != "") {
		fmt.Fprintln(errOut, "Usage: legion keys init [--key-dir DIR]")
		return 2
	}
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		fmt.Fprintln(errOut, "legion keys init: owner-only provisioning unsupported on this platform; no key written")
		return 1
	}
	cfg := identity.Current()
	dir, source := "", "canonical"
	if len(args) == 3 {
		dir, source = args[2], "--key-dir"
	} else if value := os.Getenv(cfg.KeyEnvVar); value != "" {
		dir, source = value, cfg.KeyEnvVar
	} else {
		home := os.Getenv("USERPROFILE")
		if home == "" {
			home = os.Getenv("HOME")
		}
		if home == "" {
			fmt.Fprintln(errOut, "legion keys init: host home unavailable")
			return 1
		}
		dir = filepath.Join(append([]string{home}, cfg.KeyHomeRelativeDir...)...)
	}
	if err := initKeyRing(dir); err != nil {
		fmt.Fprintln(errOut, "legion keys init:", err)
		return 1
	}
	return writeJSON(out, map[string]any{"kind": "legion-keys-init", "keyDir": dir, "source": source, "keyId": initialKeyID, "created": true})
}

func initKeyRing(dir string) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0700); err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("key directory must be a real directory")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	opened, err := root.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		return fmt.Errorf("key directory changed")
	}
	entries, err := root.Open(".")
	if err != nil {
		return err
	}
	defer entries.Close()
	names, err := entries.Readdirnames(-1)
	if err != nil {
		return err
	}
	for _, name := range names {
		if filepath.Ext(name) == ".key" {
			return fmt.Errorf("key ring already initialized")
		}
	}
	if opened.Mode().Perm() != 0700 {
		// An explicit path can point at an unrelated directory. Tighten
		// permissions only on an empty directory, via its open handle.
		if len(names) != 0 {
			return fmt.Errorf("refusing to change permissions of a nonempty key directory")
		}
		if err := entries.Chmod(0700); err != nil {
			return err
		}
	}
	private, err := entries.Stat()
	if err != nil || !os.SameFile(info, private) || private.Mode().Perm() != 0700 {
		return fmt.Errorf("could not establish private key directory")
	}
	var secret [32]byte
	defer clear(secret[:])
	if _, err := rand.Read(secret[:]); err != nil {
		return fmt.Errorf("could not generate key")
	}
	meta, err := json.Marshal(map[string]string{"keyId": initialKeyID, "createdAt": time.Now().UTC().Format(time.RFC3339), "status": "active"})
	if err != nil {
		return err
	}
	create := func(name string, data []byte) error {
		f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		if err == nil {
			err = f.Sync()
		}
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			_ = root.Remove(name)
		}
		return err
	}
	if err := create(initialKeyID+".json", meta); err != nil {
		return err
	}
	encoded := make([]byte, hex.EncodedLen(len(secret)))
	defer clear(encoded)
	hex.Encode(encoded, secret[:])
	if err := create(initialKeyID+".key", encoded); err != nil {
		_ = root.Remove(initialKeyID + ".json")
		return err
	}
	return nil
}
