package desktop

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
)

const animationBytes = 16 << 20
const animationPixels = 4 << 20

var errAnimationFormat = errors.New("动图损坏或超过播放限制，可打开原图查看。")

// Check allocation bounds before handing compressed, untrusted frames to the
// toolkit. GIF retains all paletted frames; PNG retains compressed frames.
func animationFormat(data []byte) (string, error) {
	if len(data) > animationBytes {
		return "", errAnimationFormat
	}
	if len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		_, err := parseWebPAnimation(data)
		return "webp", err
	}
	if len(data) >= 13 && (string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a") {
		return gifAnimationFormat(data)
	}
	if bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
		return pngAnimationFormat(data)
	}
	return "", errors.New("当前支持 GIF、APNG 与 WebP 动图，其他格式可打开原图查看。")
}

func gifAnimationFormat(data []byte) (string, error) {
	le := binary.LittleEndian
	w, h := int(le.Uint16(data[6:])), int(le.Uint16(data[8:]))
	if w == 0 || h == 0 || int64(w)*int64(h) > animationPixels {
		return "", errAnimationFormat
	}
	pos := 13
	if data[10]&128 != 0 {
		pos += 3 * (1 << ((data[10] & 7) + 1))
	}
	blocks := func() bool {
		for pos < len(data) {
			n := int(data[pos])
			pos++
			if n == 0 {
				return true
			}
			pos += n
		}
		return false
	}
	frames, total := 0, int64(0)
	for pos < len(data) {
		tag := data[pos]
		pos++
		switch tag {
		case 0x21:
			if pos >= len(data) {
				return "", errAnimationFormat
			}
			pos++
			if !blocks() {
				return "", errAnimationFormat
			}
		case 0x2c:
			if pos+9 > len(data) {
				return "", errAnimationFormat
			}
			x, y, fw, fh := int(le.Uint16(data[pos:])), int(le.Uint16(data[pos+2:])), int(le.Uint16(data[pos+4:])), int(le.Uint16(data[pos+6:]))
			if fw == 0 || fh == 0 || x+fw > w || y+fh > h {
				return "", errAnimationFormat
			}
			total += int64(fw) * int64(fh)
			frames++
			if frames > 300 || total > 32<<20 {
				return "", errAnimationFormat
			}
			flags := data[pos+8]
			pos += 9
			if flags&128 != 0 {
				pos += 3 * (1 << ((flags & 7) + 1))
			}
			if pos >= len(data) {
				return "", errAnimationFormat
			}
			pos++ // LZW code size
			if !blocks() {
				return "", errAnimationFormat
			}
		case 0x3b:
			if frames > 1 {
				return "gif", nil
			}
			return "", errors.New("这张图片只有静态帧。")
		default:
			return "", errAnimationFormat
		}
	}
	return "", errAnimationFormat
}

func pngAnimationFormat(data []byte) (string, error) {
	rest := data[8:]
	frames := 0
	header, animated := false, false
	extra := 0
	for len(rest) >= 12 {
		n := uint64(binary.BigEndian.Uint32(rest))
		if n+12 > uint64(len(rest)) {
			return "", errAnimationFormat
		}
		kind, payload := string(rest[4:8]), rest[8:8+n]
		if crc32.ChecksumIEEE(rest[4:8+n]) != binary.BigEndian.Uint32(rest[8+n:]) {
			return "", errAnimationFormat
		}
		if !header && kind != "IHDR" {
			return "", errAnimationFormat
		}
		switch kind {
		case "IHDR":
			if header || n != 13 {
				return "", errAnimationFormat
			}
			w, h := uint64(binary.BigEndian.Uint32(payload)), uint64(binary.BigEndian.Uint32(payload[4:]))
			if w == 0 || h == 0 || w*h > animationPixels {
				return "", errAnimationFormat
			}
			header = true
		case "PLTE", "tRNS":
			extra++
			if extra > 2 || n > 1024 {
				return "", errAnimationFormat
			}
		case "acTL":
			if animated || n != 8 || binary.BigEndian.Uint32(payload) > 300 {
				return "", errAnimationFormat
			}
			animated = true
		case "fcTL":
			frames++
			if frames > 300 || n != 26 {
				return "", errAnimationFormat
			}
		case "IEND":
			if animated && frames > 1 {
				return "apng", nil
			}
			return "", errors.New("这张图片只有静态帧。")
		}
		rest = rest[n+12:]
	}
	return "", errAnimationFormat
}
