package audio

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
)

var execCommand = exec.Command

type ffmpegMode int

const (
	ffmpegAuto ffmpegMode = iota
	ffmpegExplicit
	ffmpegDisabled
)

func resolveFFmpegPath(mode ffmpegMode, explicitPath string) string {
	switch mode {
	case ffmpegDisabled:
		return ""
	case ffmpegExplicit:
		return explicitPath
	default:
		if env := strings.TrimSpace(os.Getenv("LUAGO_FFMPEG")); env != "" {
			return env
		}
		if p, err := exec.LookPath("ffmpeg"); err == nil {
			return p
		}
		return ""
	}
}

func pcmBytesToInt16(raw []byte) []int16 {
	samples := len(raw) / 2
	out := make([]int16, samples)
	for i := 0; i < samples; i++ {
		out[i] = int16(binary.LittleEndian.Uint16(raw[i*2 : i*2+2]))
	}
	return out
}

func buildFFmpegFileArgs(filePath string, startSec float64) []string {
	args := []string{"-hide_banner", "-loglevel", "error", "-nostdin"}
	if startSec > 0 {
		args = append(args, "-ss", strconv.FormatFloat(startSec, 'f', 6, 64))
	}
	args = append(args,
		"-i", filePath,
		"-vn",
		"-f", "s16le",
		"-acodec", "pcm_s16le",
		"-ac", strconv.Itoa(Channels),
		"-ar", strconv.Itoa(SampleRate),
		"pipe:1",
	)
	return args
}

func buildFFmpegBytesArgs(formatHint string) []string {
	args := []string{"-hide_banner", "-loglevel", "error", "-nostdin"}
	if formatHint != "" {
		args = append(args, "-f", formatHint)
	}
	args = append(args,
		"-i", "pipe:0",
		"-vn",
		"-f", "s16le",
		"-acodec", "pcm_s16le",
		"-ac", strconv.Itoa(Channels),
		"-ar", strconv.Itoa(SampleRate),
		"pipe:1",
	)
	return args
}

func decodeFFmpegFile(ffmpegPath, filePath string) ([]int16, error) {
	if _, err := os.Stat(filePath); err != nil {
		return nil, err
	}
	cmd := execCommand(ffmpegPath, buildFFmpegFileArgs(filePath, 0)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return nil, fmt.Errorf("ffmpeg decode failed: %s", msg)
		}
		return nil, fmt.Errorf("ffmpeg decode failed: %w", err)
	}
	raw := stdout.Bytes()
	aligned := (len(raw) / BytesPerFrame) * BytesPerFrame
	return pcmBytesToInt16(raw[:aligned]), nil
}

func decodeFFmpegBytes(ffmpegPath string, data []byte, formatHint string) ([]int16, error) {
	cmd := execCommand(ffmpegPath, buildFFmpegBytesArgs(formatHint)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdin = bytes.NewReader(data)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return nil, fmt.Errorf("ffmpeg decode failed: %s", msg)
		}
		return nil, fmt.Errorf("ffmpeg decode failed: %w", err)
	}
	raw := stdout.Bytes()
	aligned := (len(raw) / BytesPerFrame) * BytesPerFrame
	return pcmBytesToInt16(raw[:aligned]), nil
}

type ffmpegStream struct {
	ffmpegPath string
	filePath   string

	mu        sync.Mutex
	cmd       *exec.Cmd
	stdout    io.ReadCloser
	stderr    *bytes.Buffer
	carry     []byte
	closed    bool
	closeOnce sync.Once
}

func openFFmpegStream(ffmpegPath, filePath string, startSec float64) (PCMStream, error) {
	if _, err := os.Stat(filePath); err != nil {
		return nil, err
	}
	fs := &ffmpegStream{
		ffmpegPath: ffmpegPath,
		filePath:   filePath,
	}
	if err := fs.startProcess(startSec); err != nil {
		return nil, err
	}
	return fs, nil
}

func (fs *ffmpegStream) startProcess(startSec float64) error {
	cmd := execCommand(fs.ffmpegPath, buildFFmpegFileArgs(fs.filePath, startSec)...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("ffmpeg stdout pipe: %w", err)
	}
	stderr := &bytes.Buffer{}
	cmd.Stderr = stderr

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start ffmpeg: %w", err)
	}

	fs.cmd = cmd
	fs.stdout = stdout
	fs.stderr = stderr
	fs.carry = fs.carry[:0]
	return nil
}

func (fs *ffmpegStream) stopProcessLocked() {
	if fs.stdout != nil {
		_ = fs.stdout.Close()
		fs.stdout = nil
	}
	if fs.cmd != nil {
		if fs.cmd.Process != nil {
			_ = fs.cmd.Process.Kill()
		}
		_ = fs.cmd.Wait()
		fs.cmd = nil
	}
}

func (fs *ffmpegStream) ReadFrames(dst []int16) (int, error) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	if fs.closed || fs.stdout == nil {
		return 0, io.EOF
	}

	wantFrames := len(dst) / Channels
	if wantFrames <= 0 {
		return 0, nil
	}
	raw := make([]byte, wantFrames*BytesPerFrame)
	offset := 0
	if len(fs.carry) > 0 {
		copied := copy(raw, fs.carry)
		fs.carry = fs.carry[copied:]
		offset += copied
	}

	n, err := io.ReadFull(fs.stdout, raw[offset:])
	totalBytes := offset + n
	aligned := (totalBytes / BytesPerFrame) * BytesPerFrame
	rem := totalBytes - aligned
	if rem > 0 {
		fs.carry = append(fs.carry[:0], raw[aligned:totalBytes]...)
	}

	frames := aligned / BytesPerFrame
	for i := 0; i < frames*Channels; i++ {
		dst[i] = int16(binary.LittleEndian.Uint16(raw[i*2 : i*2+2]))
	}

	if err == io.EOF || err == io.ErrUnexpectedEOF {
		if waitErr := fs.waitCleanLocked(); waitErr != nil && frames == 0 {
			return 0, waitErr
		}
		if frames > 0 {
			return frames, nil
		}
		return 0, io.EOF
	}
	if err != nil {
		if frames > 0 {
			return frames, nil
		}
		return 0, err
	}
	return frames, nil
}

func (fs *ffmpegStream) waitCleanLocked() error {
	if fs.stdout != nil {
		_ = fs.stdout.Close()
		fs.stdout = nil
	}
	if fs.cmd == nil {
		return nil
	}
	err := fs.cmd.Wait()
	msg := ""
	if fs.stderr != nil {
		msg = strings.TrimSpace(fs.stderr.String())
	}
	fs.cmd = nil
	if err != nil {
		if msg != "" {
			return errors.New("ffmpeg decode failed: " + msg)
		}
		return fmt.Errorf("ffmpeg decode failed: %w", err)
	}
	return nil
}

func (fs *ffmpegStream) SeekFrame(frame int64) error {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	if fs.closed {
		return errors.New("ffmpeg stream is closed")
	}
	if frame < 0 {
		frame = 0
	}
	fs.stopProcessLocked()
	startSec := float64(frame) / float64(SampleRate)
	return fs.startProcess(startSec)
}

func (fs *ffmpegStream) Close() error {
	fs.closeOnce.Do(func() {
		fs.mu.Lock()
		defer fs.mu.Unlock()
		fs.closed = true
		fs.stopProcessLocked()
	})
	return nil
}
