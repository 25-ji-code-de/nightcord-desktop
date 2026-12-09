package desktop

import (
	"context"
	"errors"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/audio"
)

type uploadResult struct {
	UUID string   `json:"uuid"`
	Name string   `json:"name"`
	Type string   `json:"type"`
	Size *float64 `json:"size"` // v2 reports KiB, not bytes
	W    int      `json:"w"`
	H    int      `json:"h"`
}

type uploadMessageField struct {
	key, value string
	fixed      bool
}

// main's attachment builder budgets the encoded wire representation. Keep
// whole Unicode characters and complete escapes; never truncate the UUID.
func boundedUploadMessage(kind, id string, fields []uploadMessageField) string {
	prefix, suffix := "<$SEKAI:"+kind+":", ":"+id+">"
	budget := 256 - len(prefix) - len(suffix)
	var included []string
	for _, f := range fields {
		if f.value == "" {
			continue
		}
		overhead := len(f.key) + 1
		if len(included) > 0 {
			overhead++
		}
		available := budget - overhead
		if available <= 0 {
			continue
		}
		value := f.value
		if f.fixed {
			if len(value) > available {
				continue
			}
		} else {
			var b strings.Builder
			for _, r := range value {
				encoded := encodeUploadCharacter(r)
				if b.Len()+len(encoded) > available {
					break
				}
				b.WriteString(encoded)
			}
			value = b.String()
			if value == "" {
				continue
			}
		}
		included = append(included, f.key+"="+value)
		budget -= overhead + len(value)
	}
	return prefix + strings.Join(included, ";") + suffix
}

func encodeUploadCharacter(r rune) string {
	if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-._~/@!$&'()*,", r) {
		return string(r)
	}
	// Encode '+' too: both renderers decode a literal plus as a space.
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for _, v := range []byte(string(r)) {
		b.WriteByte('%')
		b.WriteByte(hex[v>>4])
		b.WriteByte(hex[v&15])
	}
	return b.String()
}

func uploadMessage(kind, name, mime string, w, h int, duration float64, result uploadResult) string {
	localTitle := uploadMusicTitle(name)
	if result.Name != "" {
		name = result.Name
	}
	if result.Type != "" {
		mime = result.Type
	}
	if name == "" {
		name = "file"
	}
	if mime == "" {
		mime = "application/octet-stream"
	}
	if kind == "图片" {
		if result.W > 0 && result.H > 0 {
			w, h = result.W, result.H
		}
		var fields []uploadMessageField
		if w > 0 && h > 0 {
			fields = append(fields, uploadMessageField{"w", strconv.Itoa(w), true}, uploadMessageField{"h", strconv.Itoa(h), true})
		}
		fields = append(fields, uploadMessageField{"name", name, false})
		return boundedUploadMessage("Image", result.UUID, fields)
	}
	fields := []uploadMessageField{{"type", mime, false}}
	if kind == "音乐" {
		if duration > 0 && !math.IsNaN(duration) && !math.IsInf(duration, 0) {
			fields = append(fields, uploadMessageField{"duration", strconv.FormatFloat(duration, 'f', -1, 64), true})
		}
		// main extracts the title from the local filename, not ID3 tags or
		// result.name. Its placeholder artist is deliberately not transmitted.
		if localTitle == "" {
			localTitle = uploadMusicTitle(name)
		}
		if localTitle == "" {
			localTitle = "track"
		}
		fields = append(fields, uploadMessageField{"title", strings.TrimSpace(localTitle), false})
	} else {
		fields = append(fields, uploadMessageField{"name", name, false})
		if result.Size != nil && *result.Size >= 0 && !math.IsNaN(*result.Size) && !math.IsInf(*result.Size, 0) {
			size := *result.Size
			// JS toFixed(1) rounds the represented binary value, with exact
			// ties upward. Only x.25/x.75 are exact binary ties at one digit.
			if math.Mod(size, .5) == .25 {
				size = math.Nextafter(size, math.Inf(1))
			}
			size, _ = strconv.ParseFloat(strconv.FormatFloat(size, 'f', 1, 64), 64)
			fields = append(fields, uploadMessageField{"size", strconv.FormatFloat(size, 'f', -1, 64), true})
		}
	}
	return boundedUploadMessage("Files", result.UUID, fields)
}

func uploadMusicTitle(name string) string {
	if name == "" {
		name = "track"
	}
	if dot := strings.LastIndexByte(name, '.'); dot >= 0 && dot < len(name)-1 && !strings.Contains(name[dot+1:], "/") {
		name = name[:dot]
	}
	return name
}

// Metadata probing shares the existing WAV/MP3 decoder, without creating a
// player or opening an output device. Failure only omits optional duration.
func uploadAudioDuration(ctx context.Context, file io.ReaderAt, size int64) (seconds float64) {
	if size <= 0 || size > 64<<20 {
		return 0
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	defer func() {
		if recover() != nil {
			seconds = 0
		}
	}()
	if ctx.Err() != nil {
		return 0
	}
	// go-mp3 allocates the ID3 payload before reading it. Validate that
	// optional tag before calling the decoder, including malformed size bits.
	var header [10]byte
	if n, _ := file.ReadAt(header[:], 0); n == len(header) && string(header[:3]) == "ID3" {
		tagSize := int64(0)
		for _, v := range header[6:] {
			if v >= 128 {
				return 0
			}
			tagSize = tagSize<<7 | int64(v)
		}
		if tagSize > 1<<20 || tagSize+10 > size {
			return 0
		}
	}
	r := &uploadMetadataReader{ReadSeeker: io.NewSectionReader(file, 0, size), ctx: ctx, remaining: 128 << 20}
	d, _, err := audio.NewDecoder(r)
	if err != nil || ctx.Err() != nil || r.exhausted || d.SampleRate() <= 0 || d.Len() <= 0 {
		return 0
	}
	seconds = float64(d.Len()) / float64(d.SampleRate())
	if seconds > 24*3600 {
		return 0
	}
	return math.Round(seconds*10) / 10
}

type uploadMetadataReader struct {
	io.ReadSeeker
	ctx       context.Context
	remaining int
	exhausted bool
}

func (r *uploadMetadataReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	if r.remaining <= 0 {
		r.exhausted = true
		return 0, errors.New("audio metadata read limit")
	}
	n, err := r.ReadSeeker.Read(p[:min(len(p), r.remaining)])
	r.remaining -= n
	return n, err
}

func (r *uploadMetadataReader) Seek(offset int64, whence int) (int64, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.ReadSeeker.Seek(offset, whence)
}
