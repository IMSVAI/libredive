package macdesk

import "testing"

func TestBGRAToRGBA(t *testing.T) {
	// Two rows of two pixels with row padding in the source.
	src := []byte{
		1, 2, 3, 4, 5, 6, 7, 8, 0, 0,
		9, 10, 11, 12, 13, 14, 15, 16, 0, 0,
	}
	dst := make([]byte, 16)
	bgraToRGBA(dst, 8, src, 10, 2, 2)
	want := []byte{3, 2, 1, 4, 7, 6, 5, 8, 11, 10, 9, 12, 15, 14, 13, 16}
	for i := range want {
		if dst[i] != want[i] {
			t.Fatalf("dst = %v", dst)
		}
	}
}
