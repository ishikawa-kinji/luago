package audio

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
)

var (
	errSeekUnsupported = errors.New("seeking is not supported for this audio stream")
	errVoiceClosed     = errors.New("audio voice is closed")
)

// Sound holds decoded stereo 44100 Hz 16-bit PCM samples in memory.
type Sound struct {
	samples []int16 // interleaved L/R
	format  string
}

// FrameCount returns the number of stereo frames in the sound.
func (s *Sound) FrameCount() int64 {
	return int64(len(s.samples) / Channels)
}

// Duration returns the sound duration in seconds.
func (s *Sound) Duration() float64 {
	return float64(s.FrameCount()) / float64(SampleRate)
}

// Format returns the source format name (e.g. "wav", "mp3", "ogg", "flac", "pcm", "tone").
func (s *Sound) Format() string {
	return s.format
}

// PCMBytes returns the canonical s16le stereo 44100 Hz byte representation.
func (s *Sound) PCMBytes() []byte {
	out := make([]byte, len(s.samples)*2)
	for i, sample := range s.samples {
		binary.LittleEndian.PutUint16(out[i*2:i*2+2], uint16(sample))
	}
	return out
}

// Voice represents a single playable audio instance (either a RAM Sound or a stream).
type Voice struct {
	engine *Engine
	sound  *Sound // non-nil for RAM-backed playback
	format string

	mu        sync.Mutex
	stream    PCMStream // non-nil for streaming playback
	reopen    func(startSec float64) (PCMStream, error)
	scratch   []int16
	framePos  int64
	playing   bool
	paused    bool
	closed    bool
	volume    float64
	pan       float64
	loop      bool
	attached  bool
	closeOnce sync.Once
}

func (v *Voice) Status() string {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.closed {
		return "closed"
	}
	if v.paused {
		return "paused"
	}
	if v.playing {
		return "playing"
	}
	return "stopped"
}

func (v *Voice) Play() error {
	v.mu.Lock()
	if v.closed {
		v.mu.Unlock()
		return errVoiceClosed
	}
	if v.sound == nil && v.stream == nil && v.reopen != nil {
		st, err := v.reopen(0)
		if err != nil {
			v.mu.Unlock()
			return err
		}
		v.stream = st
		v.framePos = 0
	}
	v.playing = true
	v.paused = false
	v.mu.Unlock()

	if err := globalDevice.ensureStarted(); err != nil {
		v.mu.Lock()
		v.playing = false
		v.mu.Unlock()
		return err
	}
	v.engine.attachVoice(v)
	return nil
}

// StartHeadless marks the voice as playing and attaches it to its Engine
// without opening the OS audio device (used by deterministic mixer tests).
func (v *Voice) startHeadless() {
	v.mu.Lock()
	v.playing = true
	v.paused = false
	v.mu.Unlock()
	v.engine.attachVoice(v)
}

func (v *Voice) Pause() {
	v.mu.Lock()
	if v.playing {
		v.paused = true
	}
	v.mu.Unlock()
}

func (v *Voice) Resume() error {
	v.mu.Lock()
	if v.closed {
		v.mu.Unlock()
		return errVoiceClosed
	}
	if v.playing {
		v.paused = false
	}
	v.mu.Unlock()
	return nil
}

func (v *Voice) Stop() {
	v.mu.Lock()
	v.playing = false
	v.paused = false
	v.framePos = 0
	if v.stream != nil {
		if err := v.stream.SeekFrame(0); err != nil && v.reopen != nil {
			_ = v.stream.Close()
			v.stream = nil
		}
	}
	v.mu.Unlock()
	v.engine.detachVoice(v)
}

func (v *Voice) Close() {
	v.closeOnce.Do(func() {
		v.mu.Lock()
		v.closed = true
		v.playing = false
		v.paused = false
		st := v.stream
		v.stream = nil
		v.mu.Unlock()
		if st != nil {
			_ = st.Close()
		}
		v.engine.detachVoice(v)
	})
}

func (v *Voice) IsPlaying() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.playing && !v.paused && !v.closed
}

func (v *Voice) IsPaused() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.paused && !v.closed
}

func (v *Voice) Volume() float64 {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.volume
}

func (v *Voice) SetVolume(vol float64) {
	if vol < 0 {
		vol = 0
	}
	v.mu.Lock()
	v.volume = vol
	v.mu.Unlock()
}

func (v *Voice) Pan() float64 {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.pan
}

func (v *Voice) SetPan(pan float64) {
	if pan < -1 {
		pan = -1
	} else if pan > 1 {
		pan = 1
	}
	v.mu.Lock()
	v.pan = pan
	v.mu.Unlock()
}

func (v *Voice) Loop() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.loop
}

func (v *Voice) SetLoop(loop bool) {
	v.mu.Lock()
	v.loop = loop
	v.mu.Unlock()
}

func (v *Voice) Position() float64 {
	v.mu.Lock()
	defer v.mu.Unlock()
	return float64(v.framePos) / float64(SampleRate)
}

func (v *Voice) Duration() (float64, bool) {
	if v.sound != nil {
		return v.sound.Duration(), true
	}
	return 0, false
}

func (v *Voice) Seek(seconds float64) error {
	if seconds < 0 {
		seconds = 0
	}
	target := int64(seconds * float64(SampleRate))

	v.mu.Lock()
	defer v.mu.Unlock()
	if v.closed {
		return errVoiceClosed
	}

	if v.sound != nil {
		maxFrames := v.sound.FrameCount()
		if target > maxFrames {
			target = maxFrames
		}
		v.framePos = target
		return nil
	}

	if v.stream != nil {
		if err := v.stream.SeekFrame(target); err == nil {
			v.framePos = target
			return nil
		}
	}
	if v.reopen != nil {
		if v.stream != nil {
			_ = v.stream.Close()
		}
		st, err := v.reopen(seconds)
		if err != nil {
			v.stream = nil
			return err
		}
		v.stream = st
		v.framePos = target
		return nil
	}
	return errSeekUnsupported
}

func panGains(volume, pan float64) (left, right float64) {
	left = volume
	right = volume
	if pan > 0 {
		left *= 1.0 - pan
	} else if pan < 0 {
		right *= 1.0 + pan
	}
	return left, right
}

// mixInto adds this voice's contribution into accum (interleaved stereo float64).
// Returns false if the voice has finished and should be detached.
func (v *Voice) mixInto(accum []float64, masterVol float64) bool {
	v.mu.Lock()
	defer v.mu.Unlock()

	if v.closed || !v.playing {
		return false
	}
	if v.paused {
		return true
	}

	wantFrames := len(accum) / Channels
	if wantFrames <= 0 {
		return true
	}
	leftGain, rightGain := panGains(v.volume*masterVol, v.pan)

	if v.sound != nil {
		totalFrames := v.sound.FrameCount()
		if totalFrames == 0 {
			v.playing = false
			return false
		}
		outIdx := 0
		for outIdx < wantFrames {
			if v.framePos >= totalFrames {
				if v.loop {
					v.framePos = 0
				} else {
					v.playing = false
					v.framePos = 0
					return false
				}
			}
			avail := totalFrames - v.framePos
			take := int64(wantFrames - outIdx)
			if take > avail {
				take = avail
			}
			srcBase := int(v.framePos) * Channels
			for i := 0; i < int(take); i++ {
				l := float64(v.sound.samples[srcBase+i*2])
				r := float64(v.sound.samples[srcBase+i*2+1])
				accum[(outIdx+i)*2] += l * leftGain
				accum[(outIdx+i)*2+1] += r * rightGain
			}
			v.framePos += take
			outIdx += int(take)
		}
		return true
	}

	// Streaming voice
	if cap(v.scratch) < len(accum) {
		v.scratch = make([]int16, len(accum))
	}
	outIdx := 0
	for outIdx < wantFrames {
		if v.stream == nil {
			if !v.loop || v.reopen == nil {
				v.playing = false
				return false
			}
			st, err := v.reopen(0)
			if err != nil {
				v.playing = false
				return false
			}
			v.stream = st
			v.framePos = 0
		}
		need := (wantFrames - outIdx) * Channels
		n, err := v.stream.ReadFrames(v.scratch[:need])
		for i := 0; i < n; i++ {
			l := float64(v.scratch[i*2])
			r := float64(v.scratch[i*2+1])
			accum[(outIdx+i)*2] += l * leftGain
			accum[(outIdx+i)*2+1] += r * rightGain
		}
		v.framePos += int64(n)
		outIdx += n

		if err == io.EOF || (err == nil && n == 0) {
			if v.loop {
				if seekErr := v.stream.SeekFrame(0); seekErr != nil {
					if v.reopen != nil {
						_ = v.stream.Close()
						st, openErr := v.reopen(0)
						if openErr != nil {
							v.stream = nil
							v.playing = false
							return false
						}
						v.stream = st
					} else {
						v.playing = false
						return false
					}
				}
				v.framePos = 0
				continue
			}
			v.playing = false
			return false
		}
		if err != nil {
			v.playing = false
			return false
		}
	}
	return true
}

// Engine manages audio playback, master volume, and optional ffmpeg configuration
// for a single LuaGo Runtime instance.
type Engine struct {
	mu             sync.Mutex
	masterVolume   float64
	voices         []*Voice
	ffmpegMode     ffmpegMode
	ffmpegExplicit string
	closed         bool
}

// NewEngine creates a new audio engine and registers it with the lazy global device.
func NewEngine() *Engine {
	e := &Engine{
		masterVolume: 1.0,
		ffmpegMode:   ffmpegAuto,
	}
	globalDevice.registerEngine(e)
	return e
}

// Close stops and closes all active voices and unregisters the engine.
func (e *Engine) Close() {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return
	}
	e.closed = true
	voices := e.voices
	e.voices = nil
	e.mu.Unlock()

	for _, v := range voices {
		v.Close()
	}
	globalDevice.unregisterEngine(e)
}

func (e *Engine) attachVoice(v *Voice) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return
	}
	v.mu.Lock()
	already := v.attached
	v.attached = true
	v.mu.Unlock()
	if !already {
		e.voices = append(e.voices, v)
	}
}

func (e *Engine) detachVoice(v *Voice) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for i, cur := range e.voices {
		if cur == v {
			e.voices = append(e.voices[:i], e.voices[i+1:]...)
			break
		}
	}
	v.mu.Lock()
	v.attached = false
	v.mu.Unlock()
}

func (e *Engine) mixInto(accum []float64) {
	e.mu.Lock()
	if e.closed || len(e.voices) == 0 {
		e.mu.Unlock()
		return
	}
	masterVol := e.masterVolume
	voices := make([]*Voice, len(e.voices))
	copy(voices, e.voices)
	e.mu.Unlock()

	var finished []*Voice
	for _, v := range voices {
		if !v.mixInto(accum, masterVol) {
			finished = append(finished, v)
		}
	}
	for _, v := range finished {
		e.detachVoice(v)
	}
}

// MixToInt16 renders frames of mixed audio from this engine deterministically
// without touching the OS audio hardware.
func (e *Engine) MixToInt16(frames int) []int16 {
	if frames <= 0 {
		return nil
	}
	accum := make([]float64, frames*Channels)
	e.mixInto(accum)
	out := make([]int16, frames*Channels)
	for i := range accum {
		out[i] = clampInt16(accum[i])
	}
	return out
}

func (e *Engine) MasterVolume() float64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.masterVolume
}

func (e *Engine) SetMasterVolume(vol float64) {
	if vol < 0 {
		vol = 0
	}
	e.mu.Lock()
	e.masterVolume = vol
	e.mu.Unlock()
}

func (e *Engine) ActiveVoices() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.voices)
}

func (e *Engine) StopAll() {
	e.mu.Lock()
	voices := make([]*Voice, len(e.voices))
	copy(voices, e.voices)
	e.mu.Unlock()
	for _, v := range voices {
		v.Stop()
	}
}

func (e *Engine) PauseAll() {
	e.mu.Lock()
	voices := make([]*Voice, len(e.voices))
	copy(voices, e.voices)
	e.mu.Unlock()
	for _, v := range voices {
		v.Pause()
	}
}

func (e *Engine) ResumeAll() {
	e.mu.Lock()
	voices := make([]*Voice, len(e.voices))
	copy(voices, e.voices)
	e.mu.Unlock()
	for _, v := range voices {
		_ = v.Resume()
	}
}

func (e *Engine) SetFFmpegAuto() {
	e.mu.Lock()
	e.ffmpegMode = ffmpegAuto
	e.ffmpegExplicit = ""
	e.mu.Unlock()
}

func (e *Engine) SetFFmpegDisabled() {
	e.mu.Lock()
	e.ffmpegMode = ffmpegDisabled
	e.ffmpegExplicit = ""
	e.mu.Unlock()
}

func (e *Engine) SetFFmpegPath(path string) {
	e.mu.Lock()
	e.ffmpegMode = ffmpegExplicit
	e.ffmpegExplicit = path
	e.mu.Unlock()
}

func (e *Engine) ResolveFFmpeg() string {
	e.mu.Lock()
	mode := e.ffmpegMode
	explicit := e.ffmpegExplicit
	e.mu.Unlock()
	return resolveFFmpegPath(mode, explicit)
}

func (e *Engine) NewSoundVoice(s *Sound) *Voice {
	return &Voice{
		engine: e,
		sound:  s,
		format: s.format,
		volume: 1.0,
	}
}

func openBuiltinStream(format string, rc io.ReadCloser) (PCMStream, error) {
	switch format {
	case "wav":
		return openWAVStream(rc)
	case "mp3":
		return openMP3Stream(rc)
	case "ogg":
		return openOGGStream(rc)
	case "flac":
		return openFLACStream(rc)
	default:
		rc.Close()
		return nil, fmt.Errorf("unsupported built-in audio format %q", format)
	}
}

func isBuiltinFormat(format string) bool {
	return format == "wav" || format == "mp3" || format == "ogg" || format == "flac"
}

func unsupportedFormatError(format string) error {
	label := format
	if label == "" {
		label = "unknown"
	} else if !strings.HasPrefix(label, ".") {
		label = "." + label
	}
	return fmt.Errorf("unsupported audio format '%s' (provide ffmpeg via PATH, LUAGO_FFMPEG, or audio.set_ffmpeg)", label)
}

func peekFileHeader(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	buf := make([]byte, 16)
	n, err := f.Read(buf)
	if err != nil && err != io.EOF {
		return nil, err
	}
	return buf[:n], nil
}

// LoadFile decodes an entire audio file into memory as a Sound.
func (e *Engine) LoadFile(path, formatOpt string, forceFFmpeg bool) (*Sound, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	format := strings.ToLower(strings.TrimPrefix(formatOpt, "."))
	if format == "" {
		hdr, err := peekFileHeader(path)
		if err != nil {
			return nil, err
		}
		format = detectFormat(path, hdr)
	}

	if !forceFFmpeg && isBuiltinFormat(format) {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		stream, err := openBuiltinStream(format, f)
		if err != nil {
			return nil, err
		}
		samples, err := readAllFrames(stream)
		if err != nil {
			return nil, err
		}
		return &Sound{samples: samples, format: format}, nil
	}

	ffmpeg := e.ResolveFFmpeg()
	if ffmpeg == "" {
		if forceFFmpeg {
			return nil, errors.New("ffmpeg requested but not found (provide ffmpeg via PATH, LUAGO_FFMPEG, or audio.set_ffmpeg)")
		}
		return nil, unsupportedFormatError(format)
	}
	samples, err := decodeFFmpegFile(ffmpeg, path)
	if err != nil {
		return nil, err
	}
	if format == "" {
		format = "ffmpeg"
	}
	return &Sound{samples: samples, format: format}, nil
}

type nopCloserReadSeeker struct {
	*bytes.Reader
}

func (n nopCloserReadSeeker) Close() error { return nil }

// LoadBytes decodes audio bytes from memory into a Sound.
func (e *Engine) LoadBytes(data []byte, formatOpt string, forceFFmpeg bool) (*Sound, error) {
	format := strings.ToLower(strings.TrimPrefix(formatOpt, "."))
	if format == "" {
		hdr := data
		if len(hdr) > 16 {
			hdr = hdr[:16]
		}
		format = detectFormat("", hdr)
	}

	if !forceFFmpeg && isBuiltinFormat(format) {
		rc := nopCloserReadSeeker{Reader: bytes.NewReader(data)}
		stream, err := openBuiltinStream(format, rc)
		if err != nil {
			return nil, err
		}
		samples, err := readAllFrames(stream)
		if err != nil {
			return nil, err
		}
		return &Sound{samples: samples, format: format}, nil
	}

	ffmpeg := e.ResolveFFmpeg()
	if ffmpeg == "" {
		if forceFFmpeg {
			return nil, errors.New("ffmpeg requested but not found (provide ffmpeg via PATH, LUAGO_FFMPEG, or audio.set_ffmpeg)")
		}
		return nil, unsupportedFormatError(format)
	}
	samples, err := decodeFFmpegBytes(ffmpeg, data, format)
	if err != nil {
		return nil, err
	}
	if format == "" {
		format = "ffmpeg"
	}
	return &Sound{samples: samples, format: format}, nil
}

// OpenStream opens an audio file for streaming playback without loading the whole file into RAM.
func (e *Engine) OpenStream(path, formatOpt string, forceFFmpeg bool) (*Voice, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	format := strings.ToLower(strings.TrimPrefix(formatOpt, "."))
	if format == "" {
		hdr, err := peekFileHeader(path)
		if err != nil {
			return nil, err
		}
		format = detectFormat(path, hdr)
	}

	if !forceFFmpeg && isBuiltinFormat(format) {
		reopen := func(startSec float64) (PCMStream, error) {
			f, err := os.Open(path)
			if err != nil {
				return nil, err
			}
			st, err := openBuiltinStream(format, f)
			if err != nil {
				return nil, err
			}
			if startSec > 0 {
				_ = st.SeekFrame(int64(startSec * float64(SampleRate)))
			}
			return st, nil
		}
		initial, err := reopen(0)
		if err != nil {
			return nil, err
		}
		return &Voice{
			engine: e,
			format: format,
			stream: initial,
			reopen: reopen,
			volume: 1.0,
		}, nil
	}

	ffmpeg := e.ResolveFFmpeg()
	if ffmpeg == "" {
		if forceFFmpeg {
			return nil, errors.New("ffmpeg requested but not found (provide ffmpeg via PATH, LUAGO_FFMPEG, or audio.set_ffmpeg)")
		}
		return nil, unsupportedFormatError(format)
	}
	reopen := func(startSec float64) (PCMStream, error) {
		return openFFmpegStream(ffmpeg, path, startSec)
	}
	initial, err := reopen(0)
	if err != nil {
		return nil, err
	}
	if format == "" {
		format = "ffmpeg"
	}
	return &Voice{
		engine: e,
		format: format,
		stream: initial,
		reopen: reopen,
		volume: 1.0,
	}, nil
}
