// Package probe inspects local media files for container, codecs, resolution,
// duration, size, mtime, and SHA-256 content hash. It parses ISO BMFF (MP4/MOV)
// and Matroska/WebM headers in pure Go (CGO_ENABLED=0) and optionally enriches
// results via ffprobe when available on PATH.
package probe

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Info holds technical media properties extracted from a file.
type Info struct {
	Container   string
	VideoCodec  string
	AudioCodec  string
	Width       int
	Height      int
	DurationMs  int64
	SizeBytes   int64
	MtimeNs     int64
	ContentHash string
}

// Analyze inspects path in pure Go and optionally enriches results via ffprobe.
// Inputs: ctx, file path, and computeHash (computes streaming SHA-256 when true).
// Returns: Info or an error if the file cannot be read or ctx is cancelled.
func Analyze(ctx context.Context, path string, computeHash bool) (Info, error) {
	if err := ctx.Err(); err != nil {
		return Info{}, err
	}
	f, err := os.Open(path)
	if err != nil {
		return Info{}, err
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		return Info{}, err
	}
	info := Info{
		Container: strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), "."),
		SizeBytes: st.Size(),
		MtimeNs:   st.ModTime().UnixNano(),
	}

	// Detect container & parse headers in pure Go.
	var head [12]byte
	if n, _ := f.ReadAt(head[:], 0); n >= 8 {
		switch {
		case n >= 8 && string(head[4:8]) == "ftyp":
			if info.Container == "" {
				info.Container = "mp4"
			}
			parseISOBMFF(f, st.Size(), &info)
		case head[0] == 0x1A && head[1] == 0x45 && head[2] == 0xDF && head[3] == 0xA3:
			if info.Container != "webm" {
				info.Container = "mkv"
			}
		}
	}

	if computeHash {
		hash, err := hashFile(ctx, f)
		if err != nil {
			return Info{}, err
		}
		info.ContentHash = hash
	}

	// Optional ffprobe enrichment when installed and fields are still missing.
	if info.VideoCodec == "" || info.DurationMs == 0 || info.Width == 0 {
		if ffprobePath, err := exec.LookPath("ffprobe"); err == nil {
			enrichWithFFprobe(ctx, ffprobePath, path, &info)
		}
	}
	return info, nil
}

// HashFile computes the streaming lowercase hex SHA-256 digest of the file at path.
func HashFile(ctx context.Context, path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	return hashFile(ctx, f)
}

func hashFile(ctx context.Context, f *os.File) (string, error) {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	h := sha256.New()
	buf := make([]byte, 1<<20)
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n, err := f.Read(buf)
		if n > 0 {
			_, _ = h.Write(buf[:n])
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// parseISOBMFF walks ISO BMFF boxes safely with bounded reads to extract
// movie duration, track dimensions, and video/audio codec fourccs.
func parseISOBMFF(r io.ReaderAt, size int64, info *Info) {
	walkBoxes(r, 0, size, 0, info)
}

func walkBoxes(r io.ReaderAt, start, end int64, depth int, info *Info) {
	if depth > 8 {
		return
	}
	pos := start
	var hdr [16]byte
	for pos+8 <= end {
		if _, err := r.ReadAt(hdr[:8], pos); err != nil {
			return
		}
		boxSize := int64(binary.BigEndian.Uint32(hdr[0:4]))
		boxType := string(hdr[4:8])
		hdrLen := int64(8)
		if boxSize == 1 {
			if pos+16 > end {
				return
			}
			if _, err := r.ReadAt(hdr[8:16], pos+8); err != nil {
				return
			}
			u := binary.BigEndian.Uint64(hdr[8:16])
			if u < 16 || u > uint64(end-pos) {
				return
			}
			boxSize = int64(u)
			hdrLen = 16
		} else if boxSize == 0 {
			boxSize = end - pos
		}
		if boxSize < hdrLen || pos+boxSize > end {
			return
		}
		payloadStart := pos + hdrLen
		payloadEnd := pos + boxSize

		switch boxType {
		case "moov", "trak", "mdia", "minf", "stbl":
			walkBoxes(r, payloadStart, payloadEnd, depth+1, info)
		case "mvhd":
			parseMVHD(r, payloadStart, payloadEnd, info)
		case "tkhd":
			parseTKHD(r, payloadStart, payloadEnd, info)
		case "stsd":
			parseSTSD(r, payloadStart, payloadEnd, info)
		}
		pos += boxSize
	}
}

func parseMVHD(r io.ReaderAt, start, end int64, info *Info) {
	n := end - start
	if n < 20 {
		return
	}
	if n > 64 {
		n = 64
	}
	buf := make([]byte, n)
	if _, err := r.ReadAt(buf, start); err != nil {
		return
	}
	ver := buf[0]
	var timescale uint32
	var dur uint64
	if ver == 1 && len(buf) >= 32 {
		timescale = binary.BigEndian.Uint32(buf[20:24])
		dur = binary.BigEndian.Uint64(buf[24:32])
	} else if ver == 0 && len(buf) >= 20 {
		timescale = binary.BigEndian.Uint32(buf[12:16])
		dur = uint64(binary.BigEndian.Uint32(buf[16:20]))
	}
	if timescale > 0 && dur > 0 {
		info.DurationMs = int64((dur * 1000) / uint64(timescale))
	}
}

func parseTKHD(r io.ReaderAt, start, end int64, info *Info) {
	n := end - start
	if n < 84 {
		return
	}
	if n > 128 {
		n = 128
	}
	buf := make([]byte, n)
	if _, err := r.ReadAt(buf, start); err != nil {
		return
	}
	ver := buf[0]
	off := 76
	if ver == 1 {
		off = 88
	}
	if len(buf) < off+8 {
		return
	}
	w := int(binary.BigEndian.Uint32(buf[off:off+4]) >> 16)
	h := int(binary.BigEndian.Uint32(buf[off+4:off+8]) >> 16)
	if w > 0 && h > 0 && w*h > info.Width*info.Height {
		info.Width = w
		info.Height = h
	}
}

func parseSTSD(r io.ReaderAt, start, end int64, info *Info) {
	if end-start < 16 {
		return
	}
	var hdr [8]byte
	if _, err := r.ReadAt(hdr[:], start); err != nil {
		return
	}
	count := binary.BigEndian.Uint32(hdr[4:8])
	pos := start + 8
	for i := uint32(0); i < count && i < 16 && pos+8 <= end; i++ {
		var ehdr [8]byte
		if _, err := r.ReadAt(ehdr[:], pos); err != nil {
			return
		}
		sz := int64(binary.BigEndian.Uint32(ehdr[0:4]))
		fourcc := string(ehdr[4:8])
		switch fourcc {
		case "avc1", "avc3":
			info.VideoCodec = "h264"
		case "hvc1", "hev1":
			info.VideoCodec = "hevc"
		case "av01":
			info.VideoCodec = "av1"
		case "vp09":
			info.VideoCodec = "vp9"
		case "mp4a":
			info.AudioCodec = "aac"
		case "ac-3", "ec-3":
			info.AudioCodec = "eac3"
		case "Opus":
			info.AudioCodec = "opus"
		}
		if sz < 8 {
			return
		}
		pos += sz
	}
}

func enrichWithFFprobe(ctx context.Context, ffprobePath, path string, info *Info) {
	pctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(pctx, ffprobePath, "-v", "quiet", "-print_format", "json", "-show_format", "-show_streams", path).Output()
	if err != nil {
		return
	}
	var res struct {
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
		Streams []struct {
			CodecType string `json:"codec_type"`
			CodecName string `json:"codec_name"`
			Width     int    `json:"width"`
			Height    int    `json:"height"`
		} `json:"streams"`
	}
	if json.Unmarshal(out, &res) != nil {
		return
	}
	if res.Format.Duration != "" {
		if sec, err := strconv.ParseFloat(res.Format.Duration, 64); err == nil && sec > 0 {
			info.DurationMs = int64(sec * 1000)
		}
	}
	for _, st := range res.Streams {
		switch st.CodecType {
		case "video":
			if info.VideoCodec == "" && st.CodecName != "" {
				info.VideoCodec = st.CodecName
			}
			if st.Width > info.Width {
				info.Width = st.Width
				info.Height = st.Height
			}
		case "audio":
			if info.AudioCodec == "" && st.CodecName != "" {
				info.AudioCodec = st.CodecName
			}
		}
	}
}
