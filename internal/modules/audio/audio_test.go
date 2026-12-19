package audio

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func encodeWAV(sampleRate uint32, channels, bitsPerSample uint16, audioFormat uint16, data []byte) []byte {
	var buf bytes.Buffer
	byteRate := sampleRate * uint32(channels) * uint32(bitsPerSample/8)
	blockAlign := channels * (bitsPerSample / 8)
	dataSize := uint32(len(data))

	buf.WriteString("RIFF")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(36+dataSize))
	buf.WriteString("WAVE")

	buf.WriteString("fmt ")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(16))
	_ = binary.Write(&buf, binary.LittleEndian, audioFormat)
	_ = binary.Write(&buf, binary.LittleEndian, channels)
	_ = binary.Write(&buf, binary.LittleEndian, sampleRate)
	_ = binary.Write(&buf, binary.LittleEndian, byteRate)
	_ = binary.Write(&buf, binary.LittleEndian, blockAlign)
	_ = binary.Write(&buf, binary.LittleEndian, bitsPerSample)

	buf.WriteString("data")
	_ = binary.Write(&buf, binary.LittleEndian, dataSize)
	buf.Write(data)
	return buf.Bytes()
}

func TestMixerMath(t *testing.T) {
	eng := NewEngine()
	defer eng.Close()

	// Constant amplitude sounds (4 frames each)
	s1 := &Sound{samples: []int16{10000, 10000, 10000, 10000, 10000, 10000, 10000, 10000}, format: "pcm"}
	s2 := &Sound{samples: []int16{20000, 20000, 20000, 20000, 20000, 20000, 20000, 20000}, format: "pcm"}

	v1 := eng.NewSoundVoice(s1)
	v1.SetVolume(0.5)
	v1.SetPan(-1.0) // hard left
	v1.startHeadless()

	v2 := eng.NewSoundVoice(s2)
	v2.SetVolume(1.0)
	v2.SetPan(1.0) // hard right
	v2.startHeadless()

	mixed := eng.MixToInt16(2)
	// Expected: L=5000, R=20000
	for f := 0; f < 2; f++ {
		if mixed[f*2] != 5000 || mixed[f*2+1] != 20000 {
			t.Fatalf("frame %d: got (%d,%d), want (5000,20000)", f, mixed[f*2], mixed[f*2+1])
		}
	}

	// Pause v1; v2 finishes after 2 more frames (and detaches)
	v1.Pause()
	mixed2 := eng.MixToInt16(2)
	for f := 0; f < 2; f++ {
		if mixed2[f*2] != 0 || mixed2[f*2+1] != 20000 {
			t.Fatalf("paused frame %d: got (%d,%d), want (0,20000)", f, mixed2[f*2], mixed2[f*2+1])
		}
	}

	// Resume v1 with clipping test + master volume
	_ = v1.Resume()
	v1.SetPan(0)
	v1.SetVolume(5.0)
	eng.SetMasterVolume(1.0)
	clipped := eng.MixToInt16(1)
	if clipped[0] != 32767 || clipped[1] != 32767 {
		t.Fatalf("expected clipping to (32767,32767), got (%d,%d)", clipped[0], clipped[1])
	}

	// Test loop wraparound
	sLoop := &Sound{samples: []int16{111, 222, 333, 444}, format: "pcm"}
	vl := eng.NewSoundVoice(sLoop)
	vl.SetLoop(true)
	vl.startHeadless()
	eng.StopAll() // resets & detaches all voices
	vl.startHeadless()
	loopOut := eng.MixToInt16(4)
	want := []int16{111, 222, 333, 444, 111, 222, 333, 444}
	for i := range want {
		if loopOut[i] != want[i] {
			t.Fatalf("loop sample %d: got %d, want %d", i, loopOut[i], want[i])
		}
	}
}

func TestWAVDecodeAndResample(t *testing.T) {
	eng := NewEngine()
	defer eng.Close()

	// 1. 16-bit stereo 44100 Hz
	var d16 bytes.Buffer
	for i := 0; i < 4; i++ {
		_ = binary.Write(&d16, binary.LittleEndian, int16(1000*(i+1)))
		_ = binary.Write(&d16, binary.LittleEndian, int16(-1000*(i+1)))
	}
	wav16 := encodeWAV(44100, 2, 16, 1, d16.Bytes())
	s16, err := eng.LoadBytes(wav16, "", false)
	if err != nil {
		t.Fatalf("LoadBytes 16-bit failed: %v", err)
	}
	if s16.Format() != "wav" || s16.FrameCount() != 4 {
		t.Fatalf("16-bit: format=%s frames=%d", s16.Format(), s16.FrameCount())
	}
	if s16.samples[0] != 1000 || s16.samples[1] != -1000 {
		t.Fatalf("16-bit first frame = (%d,%d)", s16.samples[0], s16.samples[1])
	}

	// 2. 8-bit mono 22050 Hz (resampled ~2x to 44100 Hz stereo)
	wav8 := encodeWAV(22050, 1, 8, 1, []byte{128, 255, 0, 128})
	s8, err := eng.LoadBytes(wav8, "", false)
	if err != nil {
		t.Fatalf("LoadBytes 8-bit mono failed: %v", err)
	}
	if s8.FrameCount() < 6 || s8.FrameCount() > 10 {
		t.Fatalf("unexpected resampled frame count: %d", s8.FrameCount())
	}

	// 3. 24-bit stereo 44100 Hz
	d24 := []byte{0x00, 0x00, 0x40, 0x00, 0x00, 0xC0} // +0.5, -0.5
	wav24 := encodeWAV(44100, 2, 24, 1, d24)
	s24, err := eng.LoadBytes(wav24, "", false)
	if err != nil {
		t.Fatalf("LoadBytes 24-bit failed: %v", err)
	}
	if s24.samples[0] != 16384 || s24.samples[1] != -16384 {
		t.Fatalf("24-bit sample = (%d,%d), want (16384,-16384)", s24.samples[0], s24.samples[1])
	}

	// 4. 32-bit IEEE float mono 44100 Hz
	var df bytes.Buffer
	_ = binary.Write(&df, binary.LittleEndian, float32(0.5))
	_ = binary.Write(&df, binary.LittleEndian, float32(-0.5))
	wavF := encodeWAV(44100, 1, 32, 3, df.Bytes())
	sF, err := eng.LoadBytes(wavF, "", false)
	if err != nil {
		t.Fatalf("LoadBytes float32 failed: %v", err)
	}
	if math.Abs(float64(sF.samples[0])-16383.5) > 2 || math.Abs(float64(sF.samples[1])-16383.5) > 2 {
		t.Fatalf("float32 sample 0 = (%d,%d)", sF.samples[0], sF.samples[1])
	}
}

func TestFormatDetection(t *testing.T) {
	cases := []struct {
		name   string
		path   string
		header []byte
		want   string
	}{
		{"wav magic", "foo.bin", []byte("RIFF1234WAVEfmt "), "wav"},
		{"flac magic", "foo.bin", []byte("fLaC\x00\x00\x00\x22"), "flac"},
		{"ogg magic", "foo.bin", []byte("OggS\x00\x02"), "ogg"},
		{"mp3 id3 magic", "foo.bin", []byte("ID3\x03\x00"), "mp3"},
		{"ext opus", "song.opus", []byte{0, 1, 2, 3}, "opus"},
		{"ext m4a", "song.M4A", []byte{0, 1, 2, 3}, "m4a"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := detectFormat(tc.path, tc.header); got != tc.want {
				t.Fatalf("detectFormat(%q) = %q, want %q", tc.path, got, tc.want)
			}
		})
	}
}

func TestUnsupportedFormatWithoutFFmpeg(t *testing.T) {
	eng := NewEngine()
	defer eng.Close()
	eng.SetFFmpegDisabled()

	tmp := filepath.Join(t.TempDir(), "clip.opus")
	if err := os.WriteFile(tmp, []byte("not-a-real-opus"), 0644); err != nil {
		t.Fatal(err)
	}
	_, err := eng.LoadFile(tmp, "", false)
	if err == nil || !strings.Contains(err.Error(), "ffmpeg") {
		t.Fatalf("expected error mentioning ffmpeg, got: %v", err)
	}
}

func TestBuiltinDecodersRejectGarbageCleanly(t *testing.T) {
	eng := NewEngine()
	defer eng.Close()
	eng.SetFFmpegDisabled()

	for _, fmtName := range []string{"wav", "mp3", "ogg", "flac"} {
		_, err := eng.LoadBytes([]byte("not valid audio data at all"), fmtName, false)
		if err == nil {
			t.Fatalf("expected error decoding invalid %s", fmtName)
		}
	}
}

// TestHelperMockFFmpeg acts as a stand-in ffmpeg binary emitting deterministic s16le stereo PCM.
func TestHelperMockFFmpeg(t *testing.T) {
	if os.Getenv("LUAGO_TEST_MOCK_FFMPEG") != "1" {
		return
	}
	// If input path contains "fail_me", emit error to stderr and exit non-zero.
	for _, a := range os.Args {
		if strings.Contains(a, "fail_me") {
			fmt.Fprintln(os.Stderr, "mock ffmpeg error: bad input")
			os.Exit(1)
		}
	}
	// Emit 16 stereo frames of (1234, -5678).
	var out bytes.Buffer
	for i := 0; i < 16; i++ {
		_ = binary.Write(&out, binary.LittleEndian, int16(1234))
		_ = binary.Write(&out, binary.LittleEndian, int16(-5678))
	}
	_, _ = os.Stdout.Write(out.Bytes())
	os.Exit(0)
}

func TestFFmpegMockPipeline(t *testing.T) {
	origExec := execCommand
	defer func() { execCommand = origExec }()
	execCommand = func(name string, args ...string) *exec.Cmd {
		cs := append([]string{"-test.run=TestHelperMockFFmpeg", "--"}, args...)
		cmd := exec.Command(os.Args[0], cs...)
		cmd.Env = append(os.Environ(), "LUAGO_TEST_MOCK_FFMPEG=1")
		return cmd
	}

	eng := NewEngine()
	defer eng.Close()
	eng.SetFFmpegPath("mock-ffmpeg")

	dir := t.TempDir()
	fakeOpus := filepath.Join(dir, "sample.opus")
	if err := os.WriteFile(fakeOpus, []byte("fake"), 0644); err != nil {
		t.Fatal(err)
	}

	// LoadFile via ffmpeg fallback
	s, err := eng.LoadFile(fakeOpus, "", false)
	if err != nil {
		t.Fatalf("LoadFile via mock ffmpeg failed: %v", err)
	}
	if s.FrameCount() != 16 || s.samples[0] != 1234 || s.samples[1] != -5678 {
		t.Fatalf("unexpected decoded PCM: frames=%d s0=(%d,%d)", s.FrameCount(), s.samples[0], s.samples[1])
	}

	// LoadBytes via ffmpeg fallback
	sb, err := eng.LoadBytes([]byte("fake"), "opus", false)
	if err != nil {
		t.Fatalf("LoadBytes via mock ffmpeg failed: %v", err)
	}
	if sb.FrameCount() != 16 {
		t.Fatalf("expected 16 frames from LoadBytes, got %d", sb.FrameCount())
	}

	// OpenStream + headless mix + seek + close
	v, err := eng.OpenStream(fakeOpus, "", false)
	if err != nil {
		t.Fatalf("OpenStream via mock ffmpeg failed: %v", err)
	}
	v.startHeadless()
	out := eng.MixToInt16(4)
	if out[0] != 1234 || out[1] != -5678 {
		t.Fatalf("unexpected stream mix sample: (%d,%d)", out[0], out[1])
	}
	if err := v.Seek(0.1); err != nil {
		t.Fatalf("stream seek failed: %v", err)
	}
	v.Close()

	// Error propagation with stderr
	badFile := filepath.Join(dir, "fail_me.opus")
	if err := os.WriteFile(badFile, []byte("bad"), 0644); err != nil {
		t.Fatal(err)
	}
	_, err = eng.LoadFile(badFile, "", false)
	if err == nil || !strings.Contains(err.Error(), "mock ffmpeg error") {
		t.Fatalf("expected mock stderr in error, got: %v", err)
	}
}
