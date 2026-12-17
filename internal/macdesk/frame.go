package macdesk

// bgraToRGBA copies w×h BGRA pixels (rows of srcStride bytes) into RGBA.
// It is plain Go so it is tested on every platform.
func bgraToRGBA(dst []byte, dstStride int, src []byte, srcStride, w, h int) {
	for y := 0; y < h; y++ {
		s := src[y*srcStride : y*srcStride+4*w]
		d := dst[y*dstStride : y*dstStride+4*w]
		for x := 0; x < 4*w; x += 4 {
			d[x], d[x+1], d[x+2], d[x+3] = s[x+2], s[x+1], s[x], s[x+3]
		}
	}
}
