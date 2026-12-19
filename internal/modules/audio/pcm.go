package audio

import (
	"bytes"
	"io"
	"math"
	"path/filepath"
	"strings"
)

const (
	// SampleRate is the canonical internal sample rate (Hz).
	SampleRate = 44100
	// Channels is the canonical internal channel count (stereo).
	Channels = 2
	// BytesPerFrame is the byte size of one stereo 16-bit PCM frame.
	BytesPerFrame = Channels * 2
)

// PCMStream produces interleaved stereo 16-bit signed PCM frames at 44100 Hz.
type PCMStream interface {
	ReadFrames(dst []int16) (framesRead int, err error)
	SeekFrame(frame int64) error
	Close() error
}

func clampInt16(v float64) int16 {
	if v > 32767 {
		return 32767
	}
	if v < -32768 {
		return -32768
	}
	return int16(v)
}

func floatToInt16(v float32) int16 {
	if v >= 1.0 {
		return 32767
	}
	if v <= -1.0 {
		return -32768
	}
	return int16(v * 32767.0)
}

func convertChannelsToStereo(src []int16, srcChannels int) []int16 {
	if srcChannels <= 0 || len(src) == 0 {
		return nil
	}
	frames := len(src) / srcChannels
	if frames == 0 {
		return nil
	}
	if srcChannels == 2 {
		out := make([]int16, frames*2)
		copy(out, src[:frames*2])
		return out
	}
	out := make([]int16, frames*2)
	if srcChannels == 1 {
		for i := 0; i < frames; i++ {
			s := src[i]
			out[i*2] = s
			out[i*2+1] = s
		}
		return out
	}
	for i := 0; i < frames; i++ {
		base := i * srcChannels
		out[i*2] = src[base]
		out[i*2+1] = src[base+1]
	}
	return out
}

func resampleInterleavedToStereo44100(src []int16, srcRate, srcChannels int) []int16 {
	stereo := convertChannelsToStereo(src, srcChannels)
	if len(stereo) == 0 || srcRate <= 0 {
		return nil
	}
	if srcRate == SampleRate {
		return stereo
	}

	inFrames := len(stereo) / 2
	if inFrames == 0 {
		return nil
	}
	ratio := float64(srcRate) / float64(SampleRate)
	outFrames := int(math.Round(float64(inFrames) / ratio))
	if outFrames <= 0 {
		return nil
	}

	out := make([]int16, outFrames*2)
	last := inFrames - 1
	for i := 0; i < outFrames; i++ {
		pos := float64(i) * ratio
		idx := int(pos)
		if idx >= last {
			out[i*2] = stereo[last*2]
			out[i*2+1] = stereo[last*2+1]
			continue
		}
		frac := pos - float64(idx)
		l0 := float64(stereo[idx*2])
		r0 := float64(stereo[idx*2+1])
		l1 := float64(stereo[(idx+1)*2])
		r1 := float64(stereo[(idx+1)*2+1])
		out[i*2] = clampInt16(l0 + (l1-l0)*frac)
		out[i*2+1] = clampInt16(r0 + (r1-r0)*frac)
	}
	return out
}

// resamplingStream incrementally converts arbitrary sample-rate / channel-count
// PCM chunks into stereo 44100 Hz int16 frames using linear interpolation.
type resamplingStream struct {
	srcRate     int
	srcChannels int
	readChunk   func() ([]int16, error)
	closeFn     func() error
	seekFn      func(frame int64) error

	buf   []int16 // stereo frames at srcRate
	pos   float64 // current frame position inside buf
	eof   bool
	ratio float64
}

func newResamplingStream(
	srcRate, srcChannels int,
	readChunk func() ([]int16, error),
	closeFn func() error,
	seekFn func(frame int64) error,
) *resamplingStream {
	if srcRate <= 0 {
		srcRate = SampleRate
	}
	if srcChannels <= 0 {
		srcChannels = Channels
	}
	return &resamplingStream{
		srcRate:     srcRate,
		srcChannels: srcChannels,
		readChunk:   readChunk,
		closeFn:     closeFn,
		seekFn:      seekFn,
		ratio:       float64(srcRate) / float64(SampleRate),
	}
}

func (rs *resamplingStream) fillBuffer(minFrames int) error {
	for len(rs.buf)/2 < minFrames && !rs.eof {
		chunk, err := rs.readChunk()
		if len(chunk) > 0 {
			stereo := convertChannelsToStereo(chunk, rs.srcChannels)
			rs.buf = append(rs.buf, stereo...)
		}
		if err != nil {
			if err == io.EOF {
				rs.eof = true
				break
			}
			return err
		}
	}
	return nil
}

func (rs *resamplingStream) compactBuffer() {
	drop := int(rs.pos)
	if drop <= 0 {
		return
	}
	inFrames := len(rs.buf) / 2
	if drop >= inFrames {
		rs.buf = rs.buf[:0]
		rs.pos -= float64(inFrames)
		if rs.pos < 0 {
			rs.pos = 0
		}
		return
	}
	remaining := copy(rs.buf, rs.buf[drop*2:])
	rs.buf = rs.buf[:remaining]
	rs.pos -= float64(drop)
}

func (rs *resamplingStream) ReadFrames(dst []int16) (int, error) {
	wantFrames := len(dst) / 2
	if wantFrames <= 0 {
		return 0, nil
	}

	written := 0
	for written < wantFrames {
		if rs.srcRate == SampleRate {
			inFrames := len(rs.buf) / 2
			if inFrames == 0 {
				if rs.eof {
					break
				}
				if err := rs.fillBuffer(wantFrames - written); err != nil {
					if written > 0 {
						return written, nil
					}
					return 0, err
				}
				inFrames = len(rs.buf) / 2
				if inFrames == 0 {
					break
				}
			}
			take := inFrames
			if take > wantFrames-written {
				take = wantFrames - written
			}
			copy(dst[written*2:(written+take)*2], rs.buf[:take*2])
			rem := copy(rs.buf, rs.buf[take*2:])
			rs.buf = rs.buf[:rem]
			written += take
			continue
		}

		// Need idx and idx+1 for linear interpolation.
		idx := int(rs.pos)
		if idx+1 >= len(rs.buf)/2 {
			rs.compactBuffer()
			idx = int(rs.pos)
			if err := rs.fillBuffer(idx + 256); err != nil {
				if written > 0 {
					return written, nil
				}
				return 0, err
			}
		}

		inFrames := len(rs.buf) / 2
		idx = int(rs.pos)
		if idx >= inFrames {
			if rs.eof {
				break
			}
			continue
		}
		if idx+1 >= inFrames {
			// End of stream: emit last frame.
			if rs.eof {
				dst[written*2] = rs.buf[idx*2]
				dst[written*2+1] = rs.buf[idx*2+1]
				written++
				rs.pos += rs.ratio
				if int(rs.pos) >= inFrames {
					rs.buf = rs.buf[:0]
					rs.pos = 0
				}
				break
			}
			continue
		}

		frac := rs.pos - float64(idx)
		l0 := float64(rs.buf[idx*2])
		r0 := float64(rs.buf[idx*2+1])
		l1 := float64(rs.buf[(idx+1)*2])
		r1 := float64(rs.buf[(idx+1)*2+1])
		dst[written*2] = clampInt16(l0 + (l1-l0)*frac)
		dst[written*2+1] = clampInt16(r0 + (r1-r0)*frac)
		written++
		rs.pos += rs.ratio

		if int(rs.pos) >= 1024 {
			rs.compactBuffer()
		}
	}

	if written == 0 {
		return 0, io.EOF
	}
	return written, nil
}

func (rs *resamplingStream) SeekFrame(frame int64) error {
	if rs.seekFn == nil {
		return errSeekUnsupported
	}
	srcFrame := int64(math.Round(float64(frame) * rs.ratio))
	if err := rs.seekFn(srcFrame); err != nil {
		return err
	}
	rs.buf = rs.buf[:0]
	rs.pos = 0
	rs.eof = false
	return nil
}

func (rs *resamplingStream) Close() error {
	if rs.closeFn != nil {
		return rs.closeFn()
	}
	return nil
}

func readAllFrames(s PCMStream) ([]int16, error) {
	defer s.Close()
	chunk := make([]int16, 4096*Channels)
	var out []int16
	for {
		n, err := s.ReadFrames(chunk)
		if n > 0 {
			out = append(out, chunk[:n*Channels]...)
		}
		if err != nil {
			if err == io.EOF {
				break
			}
			return nil, err
		}
		if n == 0 {
			break
		}
	}
	return out, nil
}

func detectFormat(path string, header []byte) string {
	if len(header) >= 12 && bytes.Equal(header[0:4], []byte("RIFF")) && bytes.Equal(header[8:12], []byte("WAVE")) {
		return "wav"
	}
	if len(header) >= 4 && bytes.Equal(header[0:4], []byte("fLaC")) {
		return "flac"
	}
	if len(header) >= 4 && bytes.Equal(header[0:4], []byte("OggS")) {
		return "ogg"
	}
	if len(header) >= 3 && bytes.Equal(header[0:3], []byte("ID3")) {
		return "mp3"
	}
	if len(header) >= 2 && header[0] == 0xFF && (header[1]&0xE0) == 0xE0 {
		return "mp3"
	}

	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
	switch ext {
	case "wav", "wave":
		return "wav"
	case "mp3":
		return "mp3"
	case "ogg", "oga":
		return "ogg"
	case "flac":
		return "flac"
	default:
		return ext
	}
}

func generateTone(freqHz, durationMs float64, wave string, volume float64) []int16 {
	if durationMs <= 0 {
		return nil
	}
	if volume < 0 {
		volume = 0
	} else if volume > 1 {
		volume = 1
	}

	frames := int(math.Round(durationMs * float64(SampleRate) / 1000.0))
	if frames <= 0 {
		return nil
	}

	fadeFrames := SampleRate * 2 / 1000 // 2 ms fade-in/out to avoid clicks
	if fadeFrames > frames/2 {
		fadeFrames = frames / 2
	}

	out := make([]int16, frames*2)
	waveLower := strings.ToLower(wave)
	for i := 0; i < frames; i++ {
		t := float64(i) / float64(SampleRate)
		phase := t * freqHz
		frac := phase - math.Floor(phase)

		var sample float64
		switch waveLower {
		case "square":
			if frac < 0.5 {
				sample = 1.0
			} else {
				sample = -1.0
			}
		case "triangle":
			if frac < 0.5 {
				sample = -1.0 + 4.0*frac
			} else {
				sample = 3.0 - 4.0*frac
			}
		case "sawtooth", "saw":
			sample = 2.0*frac - 1.0
		default: // sine
			sample = math.Sin(2.0 * math.Pi * phase)
		}

		env := 1.0
		if fadeFrames > 0 {
			if i < fadeFrames {
				env = float64(i) / float64(fadeFrames)
			} else if i >= frames-fadeFrames {
				env = float64(frames-1-i) / float64(fadeFrames)
			}
		}

		v := clampInt16(sample * volume * env * 32767.0)
		out[i*2] = v
		out[i*2+1] = v
	}
	return out
}
