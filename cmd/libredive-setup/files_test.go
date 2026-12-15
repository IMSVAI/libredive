package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"github.com/IMSVAI/libredive/cmd/libredive-setup/internal/bundle"
	"os"
	"testing"
)

func sample(s string) map[string][]byte {
	m := map[string][]byte{}
	for _, n := range ownedNames() {
		m[n] = []byte(s)
	}
	return m
}
func TestOwnership(t *testing.T) {
	r, e := os.OpenRoot(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	ok := func() error { return nil }
	if e = place(r, sample("one"), ok); e != nil {
		t.Fatal(e)
	}
	failure := errors.New("registration")
	if e = place(r, sample("two"), func() error { return failure }); !errors.Is(e, failure) {
		t.Fatal(e)
	}
	if b, _ := r.ReadFile("libredive.exe"); string(b) != "one" {
		t.Fatal("rollback")
	}
	if e = place(r, sample("two"), ok); e != nil {
		t.Fatal(e)
	}
	for _, n := range []string{"paddock.exe", "ultravnc/extra.txt", "whisper/extra.txt"} {
		if e = r.WriteFile(n, []byte("user"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	if place(r, sample("three"), ok) == nil {
		t.Fatal("overwrote modified file")
	}
	if e = removePayload(r); e != nil {
		t.Fatal(e)
	}
	for _, n := range []string{"paddock.exe", "ultravnc/extra.txt", "whisper/extra.txt"} {
		if b, _ := r.ReadFile(n); string(b) != "user" {
			t.Fatal(n)
		}
	}
	if _, e = r.Stat("libredive.exe"); !errors.Is(e, os.ErrNotExist) {
		t.Fatal(e)
	}
}
func TestInvalidArchive(t *testing.T) {
	if _, e := bundle.Decode([]byte("broken")); e == nil {
		t.Fatal("accepted damaged archive")
	}
}

func TestLegacyWhisperUpgrade(t *testing.T) {
	r, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	h := hashes{remover: sha256.Sum256([]byte("old"))}
	for _, n := range bundle.LegacyNames {
		h[n] = sha256.Sum256([]byte("old"))
	}
	b, _ := json.Marshal(h)
	if err = r.WriteFile(receipt, b, 0600); err != nil {
		t.Fatal(err)
	}
	if err = r.Mkdir("whisper", 0755); err != nil {
		t.Fatal(err)
	}
	const dll = "whisper/whisper.dll"
	if err = r.WriteFile(dll, []byte("foreign"), 0600); err != nil {
		t.Fatal(err)
	}
	ok := func() error { return nil }
	if place(r, sample("new"), ok) == nil {
		t.Fatal("replaced unowned DLL")
	}
	if err = r.Remove(dll); err != nil {
		t.Fatal(err)
	}
	if err = place(r, sample("new"), ok); err != nil {
		t.Fatal(err)
	}
	if err = removePayload(r); err != nil {
		t.Fatal(err)
	}
	if _, err = r.Stat("whisper"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("runtime left behind", err)
	}
}

func TestCPUWhisperUpgrade(t *testing.T) {
	r, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	h := hashes{remover: sha256.Sum256([]byte("old"))}
	for _, n := range bundle.CPUNames {
		h[n] = sha256.Sum256([]byte("old"))
	}
	b, _ := json.Marshal(h)
	if err = r.WriteFile(receipt, b, 0600); err != nil {
		t.Fatal(err)
	}
	if err = r.MkdirAll("whisper/vulkan", 0755); err != nil {
		t.Fatal(err)
	}
	const dll = "whisper/vulkan/whisper.dll"
	if err = r.WriteFile(dll, []byte("foreign"), 0600); err != nil {
		t.Fatal(err)
	}
	ok := func() error { return nil }
	if place(r, sample("new"), ok) == nil {
		t.Fatal("replaced unowned DLL")
	}
	if err = r.Remove(dll); err != nil {
		t.Fatal(err)
	}
	if err = place(r, sample("new"), ok); err != nil {
		t.Fatal(err)
	}
	if err = removePayload(r); err != nil {
		t.Fatal(err)
	}
	if _, err = r.Stat("whisper"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("runtime left behind", err)
	}
}
