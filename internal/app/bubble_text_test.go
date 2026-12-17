package app

import (
	"testing"
	"unicode/utf8"
)

func TestEllipsize(t *testing.T) {
	fits := func(n int) func(string) bool {
		return func(s string) bool { return utf8.RuneCountInString(s) <= n }
	}
	if got := ellipsize("short", fits(10)); got != "short" {
		t.Fatal(got)
	}
	if got := ellipsize("hello wonderful world", fits(12)); got != "hello…" {
		t.Fatal(got)
	}
	if got := ellipsize("가나다라마바사아자차", fits(5)); got != "가나다라…" {
		t.Fatal(got)
	}
}
