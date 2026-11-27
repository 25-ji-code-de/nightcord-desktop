package desktop

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"io"
	"time"

	"github.com/egoist/mygo/ui"
	"golang.org/x/image/webp"
)

// Container layout: https://developers.google.com/speed/webp/docs/riff_container
// Frame bitstreams stay compressed; only the current canvas is retained here.
type webpFrame struct {
	data             []byte
	rect             image.Rectangle
	delay            time.Duration
	replace, dispose bool
}
type webpAnimation struct {
	frames              []webpFrame
	width, height, next int
	background          color.NRGBA
	canvas              *image.RGBA
}

var errWebPAnimation = errors.New("WebP 动图损坏或超过播放限制，可打开原图查看。")

func webpUint24(p []byte) int { return int(p[0]) | int(p[1])<<8 | int(p[2])<<16 }
func webpChunk(data []byte) (kind string, payload, rest []byte, err error) {
	if len(data) < 8 {
		return "", nil, nil, errWebPAnimation
	}
	n := uint64(binary.LittleEndian.Uint32(data[4:]))
	end := 8 + n + (n & 1)
	if end > uint64(len(data)) {
		return "", nil, nil, errWebPAnimation
	}
	return string(data[:4]), data[8 : 8+n], data[end:], nil
}
func appendWebPChunk(dst []byte, kind string, payload []byte) []byte {
	dst = append(dst, kind...)
	dst = binary.LittleEndian.AppendUint32(dst, uint32(len(payload)))
	dst = append(dst, payload...)
	if len(payload)%2 != 0 {
		dst = append(dst, 0)
	}
	return dst
}
func webpStillFrame(data []byte, w, h int) ([]byte, error) {
	var alpha, bitstream []byte
	format := ""
	for len(data) > 0 {
		kind, payload, rest, err := webpChunk(data)
		if err != nil {
			return nil, err
		}
		data = rest
		switch kind {
		case "ALPH":
			if alpha != nil || format != "" {
				return nil, errWebPAnimation
			}
			alpha = payload
		case "VP8 ", "VP8L":
			if format != "" || kind == "VP8L" && alpha != nil {
				return nil, errWebPAnimation
			}
			format, bitstream = kind, payload
		}
	}
	if format == "" {
		return nil, errWebPAnimation
	}
	// Check bitstream dimensions independently of VP8X before any pixel allocation.
	simple := appendWebPChunk([]byte("RIFF\x00\x00\x00\x00WEBP"), format, bitstream)
	binary.LittleEndian.PutUint32(simple[4:], uint32(len(simple)-8))
	cfg, err := webp.DecodeConfig(bytes.NewReader(simple))
	if err != nil || cfg.Width != w || cfg.Height != h {
		return nil, errWebPAnimation
	}
	if alpha == nil {
		return simple, nil
	}
	header := []byte{16, 0, 0, 0, byte(w - 1), byte((w - 1) >> 8), byte((w - 1) >> 16), byte(h - 1), byte((h - 1) >> 8), byte((h - 1) >> 16)}
	result := appendWebPChunk([]byte("RIFF\x00\x00\x00\x00WEBP"), "VP8X", header)
	result = appendWebPChunk(result, "ALPH", alpha)
	result = appendWebPChunk(result, format, bitstream)
	binary.LittleEndian.PutUint32(result[4:], uint32(len(result)-8))
	return result, nil
}
func parseWebPAnimation(data []byte) (*webpAnimation, error) {
	if len(data) < 12 || len(data) > animationBytes || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" || uint64(binary.LittleEndian.Uint32(data[4:]))+8 != uint64(len(data)) {
		return nil, errWebPAnimation
	}
	a := &webpAnimation{}
	rest := data[12:]
	header, anim := false, false
	for len(rest) > 0 {
		kind, payload, next, err := webpChunk(rest)
		if err != nil {
			return nil, err
		}
		rest = next
		if !header && kind != "VP8X" {
			return nil, errWebPAnimation
		}
		switch kind {
		case "VP8X":
			if header || len(payload) != 10 || payload[0]&2 == 0 {
				return nil, errWebPAnimation
			}
			a.width, a.height = webpUint24(payload[4:])+1, webpUint24(payload[7:])+1
			if int64(a.width)*int64(a.height) > animationPixels {
				return nil, errWebPAnimation
			}
			header = true
		case "ANIM":
			if anim || len(payload) != 6 || len(a.frames) > 0 {
				return nil, errWebPAnimation
			}
			a.background = color.NRGBA{R: payload[2], G: payload[1], B: payload[0], A: payload[3]}
			anim = true
		case "ANMF":
			if !anim || len(payload) < 16 || len(a.frames) >= 300 {
				return nil, errWebPAnimation
			}
			x, y := webpUint24(payload)*2, webpUint24(payload[3:])*2
			w, h := webpUint24(payload[6:])+1, webpUint24(payload[9:])+1
			if x+w > a.width || y+h > a.height {
				return nil, errWebPAnimation
			}
			frame, err := webpStillFrame(payload[16:], w, h)
			if err != nil {
				return nil, err
			}
			delay := time.Duration(webpUint24(payload[12:])) * time.Millisecond
			if delay <= 10*time.Millisecond {
				delay = 100 * time.Millisecond
			}
			a.frames = append(a.frames, webpFrame{data: frame, rect: image.Rect(x, y, x+w, y+h), delay: delay, replace: payload[15]&2 != 0, dispose: payload[15]&1 != 0})
		case "VP8 ", "VP8L", "ALPH":
			return nil, errWebPAnimation
		}
	}
	if len(a.frames) < 1 {
		return nil, errWebPAnimation
	}
	return a, nil
}
func (a *webpAnimation) Next() (ui.VideoFrame, error) {
	if a.next >= len(a.frames) {
		return ui.VideoFrame{}, io.EOF
	}
	if a.canvas == nil {
		a.canvas = image.NewRGBA(image.Rect(0, 0, a.width, a.height))
		a.Rewind()
	}
	frame := a.frames[a.next]
	decoded, err := webp.Decode(bytes.NewReader(frame.data))
	if err != nil {
		return ui.VideoFrame{}, err
	}
	if a.next > 0 && a.frames[a.next-1].dispose {
		draw.Draw(a.canvas, a.frames[a.next-1].rect, image.NewUniform(a.background), image.Point{}, draw.Src)
	}
	op := draw.Over
	if frame.replace {
		op = draw.Src
	}
	draw.Draw(a.canvas, frame.rect, decoded, decoded.Bounds().Min, op)
	a.next++
	return ui.VideoFrame{Image: a.canvas, Duration: frame.delay}, nil
}
func (a *webpAnimation) Rewind() error {
	a.next = 0
	if a.canvas != nil {
		draw.Draw(a.canvas, a.canvas.Bounds(), image.NewUniform(a.background), image.Point{}, draw.Src)
	}
	return nil
}
func (a *webpAnimation) Duration() time.Duration {
	var d time.Duration
	for _, f := range a.frames {
		d += f.delay
	}
	return d
}
