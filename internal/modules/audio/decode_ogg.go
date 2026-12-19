package audio

import (
	"fmt"
	"io"

	"github.com/jfreymuth/oggvorbis"
)

func openOGGStream(rc io.ReadCloser) (PCMStream, error) {
	dec, err := oggvorbis.NewReader(rc)
	if err != nil {
		rc.Close()
		return nil, fmt.Errorf("decode OGG/Vorbis: %w", err)
	}

	channels := dec.Channels()
	if channels <= 0 {
		rc.Close()
		return nil, fmt.Errorf("invalid OGG/Vorbis channel count: %d", channels)
	}
	fbuf := make([]float32, 2048*channels)

	readChunk := func() ([]int16, error) {
		n, err := dec.Read(fbuf)
		if n > 0 {
			samples := make([]int16, n)
			for i := 0; i < n; i++ {
				samples[i] = floatToInt16(fbuf[i])
			}
			return samples, err
		}
		return nil, err
	}

	var seekFn func(srcFrame int64) error
	if _, ok := rc.(io.ReadSeeker); ok {
		seekFn = func(srcFrame int64) error {
			if srcFrame < 0 {
				srcFrame = 0
			}
			return dec.SetPosition(srcFrame)
		}
	}

	return newResamplingStream(dec.SampleRate(), channels, readChunk, rc.Close, seekFn), nil
}
