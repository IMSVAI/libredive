package main

import (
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
	for _, n := range []string{"paddock.exe", "ultravnc/extra.txt"} {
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
	for _, n := range []string{"paddock.exe", "ultravnc/extra.txt"} {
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
