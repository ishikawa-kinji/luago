package audio

import (
	"fmt"
	"io"

	"github.com/mewkiz/flac"
)

func scaleFLACSample(sample int32, bitsPerSample uint8) int16 {
	switch {
	case bitsPerSample == 16:
		return int16(sample)
	case bitsPerSample < 16:
		return int16(sample << (16 - bitsPerSample))
	default:
		return int16(sample >> (bitsPerSample - 16))
	}
}

func openFLACStream(rc io.ReadCloser) (PCMStream, error) {
	stream, err := flac.New(rc)
	if err != nil {
		rc.Close()
		return nil, fmt.Errorf("decode FLAC: %w", err)
	}

	channels := int(stream.Info.NChannels)
	sampleRate := int(stream.Info.SampleRate)
	bps := stream.Info.BitsPerSample
	if channels <= 0 || sampleRate <= 0 {
		stream.Close()
		rc.Close()
		return nil, fmt.Errorf("invalid FLAC stream info (channels=%d, rate=%d)", channels, sampleRate)
	}

	readChunk := func() ([]int16, error) {
		frame, err := stream.ParseNext()
		if err != nil {
			return nil, err
		}
		if len(frame.Subframes) == 0 {
			return nil, nil
		}
		nFrames := len(frame.Subframes[0].Samples)
		out := make([]int16, nFrames*channels)
		for i := 0; i < nFrames; i++ {
			for ch := 0; ch < channels; ch++ {
				if ch < len(frame.Subframes) && i < len(frame.Subframes[ch].Samples) {
					out[i*channels+ch] = scaleFLACSample(frame.Subframes[ch].Samples[i], bps)
				}
			}
		}
		return out, nil
	}

	closeFn := func() error {
		_ = stream.Close()
		return rc.Close()
	}

	return newResamplingStream(sampleRate, channels, readChunk, closeFn, nil), nil
}
