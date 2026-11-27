package desktop

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"image/color"
	"io"
	"testing"
	"time"
)

// Self-generated solid colors encoded with Pillow/libwebp; no external artwork.
const webpTestAnimation = "UklGRrQAAABXRUJQVlA4WAoAAAACAAAAFwAADwAAQU5JTQYAAAAAAAAAAABBTk1GKAAAAAAAAAAAABcAAA8AAGQAAAJWUDhMDwAAAC8XwAMABxD9j/4HIqL/AQBBTk1GKAAAAAAAAAAAABcAAA8AAGQAAABWUDhMDwAAAC8XwAMAB9D/iP4HIqL/AQBBTk1GKAAAAAAAAAAAABcAAA8AAGQAAABWUDhMDwAAAC8XwAMABxDR//4HIqL/AQA="

func webpTestBytes(t *testing.T, s string) []byte {
	t.Helper()
	b, e := base64.StdEncoding.DecodeString(s)
	if e != nil {
		t.Fatal(e)
	}
	return b
}
func TestWebPFramesAndDisposal(t *testing.T) {
	d, err := parseWebPAnimation(webpTestBytes(t, webpTestAnimation))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []color.RGBA{{R: 255, A: 255}, {G: 255, A: 255}, {B: 255, A: 255}} {
		f, e := d.Next()
		if e != nil || f.Duration != 100*time.Millisecond || color.RGBAModel.Convert(f.Image.At(2, 2)) != c {
			t.Fatal("frame", e, f.Duration)
		}
	}
	if _, e := d.Next(); e != io.EOF {
		t.Fatal("end", e)
	}
	d.Rewind()
	if f, e := d.Next(); e != nil || color.RGBAModel.Convert(f.Image.At(2, 2)) != (color.RGBA{R: 255, A: 255}) {
		t.Fatal("rewind")
	}
	red := webpTestBytes(t, "UklGRhwAAABXRUJQVlA4TA8AAAAvAUAAAAcQ/Y/+ByKi/wEA")[12:]
	blue := webpTestBytes(t, "UklGRhwAAABXRUJQVlA4TA8AAAAvAUAAEAcQ0f8CBiKi/wEA")[12:]
	lossy := webpTestBytes(t, "UklGRmQAAABXRUJQVlA4WAoAAAAQAAAAAQAAAQAAQUxQSAUAAAAAgICAgABWUDggOAAAAFACAJ0BKgIAAgAAAAAloAJ0ugH4AfoB/AAHkAD++w+L/+6UJcmabn/7pQ//6eqTZ8kxl/+ncQAA")[30:]
	// Four-pixel canvas: offset, blending, replacement and disposal are observable.
	b := appendWebPChunk([]byte("RIFF\x00\x00\x00\x00WEBP"), "VP8X", []byte{18, 0, 0, 0, 3, 0, 0, 1, 0, 0})
	b = appendWebPChunk(b, "ANIM", []byte{0, 0, 0, 0, 0, 0})
	for _, f := range []struct {
		data     []byte
		x, flags byte
	}{{red, 0, 0}, {blue, 0, 1}, {lossy, 1, 2}, {red, 0, 2}} {
		control := []byte{f.x, 0, 0, 0, 0, 0, 1, 0, 0, 1, 0, 0, 20, 0, 0, f.flags}
		b = appendWebPChunk(b, "ANMF", append(control, f.data...))
	}
	binary.LittleEndian.PutUint32(b[4:], uint32(len(b)-8))
	d, err = parseWebPAnimation(b)
	if err != nil {
		t.Fatal(err)
	}
	d.Next()
	f, err := d.Next()
	if err != nil {
		t.Fatal(err)
	}
	c := color.NRGBAModel.Convert(f.Image.At(0, 0)).(color.NRGBA)
	if c.R < 126 || c.R > 128 || c.B < 127 || c.B > 129 || c.A != 255 {
		t.Fatal("alpha blend", c)
	}
	f, err = d.Next()
	if err != nil {
		t.Fatal(err)
	}
	c = color.NRGBAModel.Convert(f.Image.At(0, 0)).(color.NRGBA)
	if c.A != 0 {
		t.Fatal("disposal", c)
	}
	c = color.NRGBAModel.Convert(f.Image.At(2, 0)).(color.NRGBA)
	if c.G < 220 || c.R > 20 || c.B > 20 || c.A != 128 {
		t.Fatal("lossy ALPH offset", c)
	}
	f, err = d.Next()
	if err != nil {
		t.Fatal(err)
	}
	if color.NRGBAModel.Convert(f.Image.At(0, 0)) != (color.NRGBA{R: 255, A: 255}) {
		t.Fatal("replace")
	}
}
func TestWebPRejectsMalformedAndOversize(t *testing.T) {
	good := webpTestBytes(t, webpTestAnimation)
	for i := 0; i < len(good); i++ {
		if _, err := parseWebPAnimation(good[:i]); err == nil {
			t.Fatal("truncated", i)
		}
	}
	for _, mutate := range []func([]byte){
		func(b []byte) { copy(b[24:27], []byte{255, 255, 255}) },             // canvas
		func(b []byte) { binary.LittleEndian.PutUint32(b[34:], 0xffffffff) }, // chunk length
		func(b []byte) { copy(b[50:53], []byte{255, 255, 255}) },             // frame offset
		func(b []byte) { b[56] = 99 },                                        // frame/bitstream dimension mismatch
	} {
		bad := bytes.Clone(good)
		mutate(bad)
		if _, err := parseWebPAnimation(bad); err == nil {
			t.Fatal("invalid dimensions accepted")
		}
	}
	// Declared image fits, but an excessive number of compressed frames is rejected.
	frame := good[44:92]
	many := bytes.Clone(good[:44])
	for i := 0; i < 301; i++ {
		many = append(many, frame...)
	}
	binary.LittleEndian.PutUint32(many[4:], uint32(len(many)-8))
	if _, err := parseWebPAnimation(many); err == nil {
		t.Fatal("frame limit")
	}
}
