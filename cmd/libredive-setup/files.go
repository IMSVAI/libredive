package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/IMSVAI/libredive/cmd/libredive-setup/internal/bundle"
)

const remover = "libredive-remove.exe"
const receipt = ".libredive-files.json"

type hashes map[string][32]byte

func ownedNames() []string { return append(append([]string{}, bundle.Names...), remover) }

// Only fixed paths are used. The receipt supplies hashes, never deletion paths.
func inspect(root *os.Root) (hashes, error) {
	b, err := root.ReadFile(receipt)
	if errors.Is(err, os.ErrNotExist) {
		return hashes{}, nil
	}
	if err != nil {
		return nil, err
	}
	var h hashes
	if err = json.Unmarshal(b, &h); err != nil {
		return nil, err
	}
	names := ownedNames()
	if len(h) == len(bundle.LegacyNames)+1 {
		names = append(append([]string{}, bundle.LegacyNames...), remover)
	}
	if len(h) == len(bundle.CPUNames)+1 {
		names = append(append([]string{}, bundle.CPUNames...), remover)
	}
	if len(h) != len(names) {
		return nil, errors.New("invalid install receipt")
	}
	for _, n := range names {
		if _, ok := h[n]; !ok {
			return nil, errors.New("incomplete install receipt")
		}
	}
	return h, nil
}

func matches(root *os.Root, name string, h hashes) (bool, error) {
	fi, err := root.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if !fi.Mode().IsRegular() {
		return false, nil
	}
	sum, ok := h[name]
	if !ok {
		return false, nil
	}
	b, err := root.ReadFile(name)
	return sha256.Sum256(b) == sum, err
}

func place(root *os.Root, files map[string][]byte, register func() error) (err error) {
	old, err := inspect(root)
	if err != nil {
		return err
	}
	names := ownedNames()
	next := hashes{}
	for _, n := range names {
		ok, e := matches(root, n, old)
		if e != nil {
			return e
		}
		if !ok {
			return fmt.Errorf("refusing to replace an unrecognized file: %s", n)
		}
		if len(files[n]) == 0 {
			return fmt.Errorf("missing %s", n)
		}
		next[n] = sha256.Sum256(files[n])
	}
	if err = root.MkdirAll("ultravnc", 0755); err != nil {
		return err
	}
	if err = root.MkdirAll("whisper/vulkan", 0755); err != nil {
		return err
	}
	files[receipt], err = json.Marshal(next)
	if err != nil {
		return err
	}
	// Move previous files aside on the same volume until registration succeeds.
	backup, err := os.MkdirTemp(root.Name(), ".backup-")
	if err != nil {
		return err
	}
	defer os.Remove(backup)
	for _, dir := range []string{"ultravnc", "whisper", "whisper/vulkan"} {
		sub := filepath.Join(backup, dir)
		if err = os.Mkdir(sub, 0700); err != nil {
			return err
		}
		defer os.Remove(sub)
	}
	var saved, written []string
	defer func() {
		for _, n := range written {
			if err != nil {
				_ = root.Remove(n)
			}
		}
		for _, n := range saved {
			tmp := filepath.Join(filepath.Base(backup), n)
			if err != nil {
				err = errors.Join(err, root.Rename(tmp, n))
			} else {
				_ = root.Remove(tmp)
			}
		}
	}()
	for _, n := range append(names, receipt) {
		tmp := filepath.Join(filepath.Base(backup), n)
		if e := root.Rename(n, tmp); e == nil {
			saved = append(saved, n)
		} else if !errors.Is(e, os.ErrNotExist) {
			return e
		}
		f, e := root.OpenFile(n, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0755)
		if e != nil {
			return e
		}
		written = append(written, n)
		_, e = f.Write(files[n])
		if e = errors.Join(e, f.Close()); e != nil {
			return e
		}
	}
	return register()
}

func removePayload(root *os.Root) error {
	h, err := inspect(root)
	if err != nil {
		return err
	}
	if len(h) == 0 {
		return errors.New("missing install receipt")
	}
	for _, n := range bundle.Names {
		ok, e := matches(root, n, h)
		if e != nil {
			return e
		}
		if ok {
			if e = root.Remove(n); e != nil && !errors.Is(e, os.ErrNotExist) {
				return e
			}
		}
	}
	if _, owned := h["whisper/vulkan/whisper.dll"]; owned {
		_ = root.Remove("whisper/vulkan")
	}
	if _, owned := h["whisper/whisper.dll"]; owned {
		_ = root.Remove("whisper")
	}
	_ = root.Remove("ultravnc") // only if empty
	return nil
}
