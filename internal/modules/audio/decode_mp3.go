package audio

import (
	"encoding/binary"
	"fmt"
	"io"

	mp3 "github.com/hajimehoshi/go-mp3"
)

func openMP3Stream(rc io.ReadCloser) (PCMStream, error) {
	dec, err := mp3.NewDecoder(rc)
	if err != nil {
		rc.Close()
		return nil, fmt.Errorf("decode MP3: %w", err)
	}

	rawBuf := make([]byte, 4096)
	readChunk := func() ([]int16, error) {
		n, err := dec.Read(rawBuf)
		aligned := (n / 4) * 4
		if aligned > 0 {
			samples := make([]int16, aligned/2)
			for i := range samples {
				samples[i] = int16(binary.LittleEndian.Uint16(rawBuf[i*2 : i*2+2]))
			}
			return samples, err
		}
		return nil, err
	}

	seekFn := func(srcFrame int64) error {
		if srcFrame < 0 {
			srcFrame = 0
		}
		_, err := dec.Seek(srcFrame*4, io.SeekStart)
		return err
	}

	// go-mp3 always decodes to stereo 16-bit signed LE at dec.SampleRate().
	return newResamplingStream(dec.SampleRate(), 2, readChunk, rc.Close, seekFn), nil
}
