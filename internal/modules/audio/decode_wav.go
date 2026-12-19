package audio

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
)

type wavHeader struct {
	audioFormat   uint16
	numChannels   uint16
	sampleRate    uint32
	bitsPerSample uint16
	blockAlign    uint16
	dataSize      uint32
}

func parseWAVHeader(r io.Reader) (wavHeader, error) {
	var riff [12]byte
	if _, err := io.ReadFull(r, riff[:]); err != nil {
		return wavHeader{}, fmt.Errorf("invalid WAV header: %w", err)
	}
	if !bytes.Equal(riff[0:4], []byte("RIFF")) || !bytes.Equal(riff[8:12], []byte("WAVE")) {
		return wavHeader{}, errors.New("not a RIFF/WAVE file")
	}

	var hdr wavHeader
	hasFmt := false

	for {
		var chunkHdr [8]byte
		if _, err := io.ReadFull(r, chunkHdr[:]); err != nil {
			return wavHeader{}, fmt.Errorf("unexpected end of WAV before data chunk: %w", err)
		}
		chunkID := string(chunkHdr[0:4])
		chunkSize := binary.LittleEndian.Uint32(chunkHdr[4:8])

		switch chunkID {
		case "fmt ":
			if chunkSize < 16 {
				return wavHeader{}, errors.New("invalid WAV fmt chunk size")
			}
			fmtBuf := make([]byte, chunkSize)
			if _, err := io.ReadFull(r, fmtBuf); err != nil {
				return wavHeader{}, fmt.Errorf("read WAV fmt chunk: %w", err)
			}
			hdr.audioFormat = binary.LittleEndian.Uint16(fmtBuf[0:2])
			hdr.numChannels = binary.LittleEndian.Uint16(fmtBuf[2:4])
			hdr.sampleRate = binary.LittleEndian.Uint32(fmtBuf[4:8])
			hdr.blockAlign = binary.LittleEndian.Uint16(fmtBuf[12:14])
			hdr.bitsPerSample = binary.LittleEndian.Uint16(fmtBuf[14:16])

			// Handle WAVE_FORMAT_EXTENSIBLE (0xFFFE)
			if hdr.audioFormat == 0xFFFE && chunkSize >= 40 {
				subFmt := binary.LittleEndian.Uint16(fmtBuf[24:26])
				hdr.audioFormat = subFmt
			}
			if chunkSize%2 == 1 {
				_, _ = io.CopyN(io.Discard, r, 1)
			}
			hasFmt = true

		case "data":
			if !hasFmt {
				return wavHeader{}, errors.New("WAV data chunk before fmt chunk")
			}
			if hdr.numChannels == 0 || hdr.sampleRate == 0 || hdr.blockAlign == 0 {
				return wavHeader{}, errors.New("invalid WAV format parameters")
			}
			switch hdr.audioFormat {
			case 1: // PCM
				if hdr.bitsPerSample != 8 && hdr.bitsPerSample != 16 && hdr.bitsPerSample != 24 && hdr.bitsPerSample != 32 {
					return wavHeader{}, fmt.Errorf("unsupported WAV PCM bit depth: %d", hdr.bitsPerSample)
				}
			case 3: // IEEE float
				if hdr.bitsPerSample != 32 {
					return wavHeader{}, fmt.Errorf("unsupported WAV float bit depth: %d", hdr.bitsPerSample)
				}
			default:
				return wavHeader{}, fmt.Errorf("unsupported WAV audio format: %d", hdr.audioFormat)
			}
			hdr.dataSize = chunkSize
			return hdr, nil

		default:
			skip := int64(chunkSize)
			if chunkSize%2 == 1 {
				skip++
			}
			if _, err := io.CopyN(io.Discard, r, skip); err != nil {
				return wavHeader{}, fmt.Errorf("skip WAV chunk %q: %w", chunkID, err)
			}
		}
	}
}

func decodeWAVBytesToInt16(raw []byte, hdr wavHeader) []int16 {
	bytesPerSample := int(hdr.bitsPerSample / 8)
	totalSamples := len(raw) / bytesPerSample
	out := make([]int16, totalSamples)

	switch hdr.audioFormat {
	case 1: // PCM
		switch hdr.bitsPerSample {
		case 8:
			for i := 0; i < totalSamples; i++ {
				out[i] = (int16(raw[i]) - 128) << 8
			}
		case 16:
			for i := 0; i < totalSamples; i++ {
				out[i] = int16(binary.LittleEndian.Uint16(raw[i*2 : i*2+2]))
			}
		case 24:
			for i := 0; i < totalSamples; i++ {
				b := i * 3
				val := int32(raw[b]) | int32(raw[b+1])<<8 | int32(raw[b+2])<<16
				if val&0x800000 != 0 {
					val |= ^0xFFFFFF
				}
				out[i] = int16(val >> 8)
			}
		case 32:
			for i := 0; i < totalSamples; i++ {
				val := int32(binary.LittleEndian.Uint32(raw[i*4 : i*4+4]))
				out[i] = int16(val >> 16)
			}
		}
	case 3: // IEEE 32-bit float
		for i := 0; i < totalSamples; i++ {
			f := math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4 : i*4+4]))
			out[i] = floatToInt16(f)
		}
	}
	return out
}

func openWAVStream(rc io.ReadCloser) (PCMStream, error) {
	hdr, err := parseWAVHeader(rc)
	if err != nil {
		rc.Close()
		return nil, err
	}

	var dataReader io.Reader = rc
	if hdr.dataSize > 0 {
		dataReader = io.LimitReader(rc, int64(hdr.dataSize))
	}

	frameSize := int(hdr.blockAlign)
	const framesPerChunk = 1024
	rawBuf := make([]byte, frameSize*framesPerChunk)

	// Remember start offset if underlying reader supports seeking.
	var seekFn func(srcFrame int64) error
	if seeker, ok := rc.(io.Seeker); ok {
		if dataStart, err := seeker.Seek(0, io.SeekCurrent); err == nil {
			seekFn = func(srcFrame int64) error {
				if srcFrame < 0 {
					srcFrame = 0
				}
				target := dataStart + srcFrame*int64(frameSize)
				if _, err := seeker.Seek(target, io.SeekStart); err != nil {
					return err
				}
				if hdr.dataSize > 0 {
					rem := int64(hdr.dataSize) - srcFrame*int64(frameSize)
					if rem < 0 {
						rem = 0
					}
					dataReader = io.LimitReader(rc, rem)
				}
				return nil
			}
		}
	}

	readChunk := func() ([]int16, error) {
		n, err := io.ReadFull(dataReader, rawBuf)
		if n > 0 {
			aligned := (n / frameSize) * frameSize
			if aligned > 0 {
				samples := decodeWAVBytesToInt16(rawBuf[:aligned], hdr)
				if err == io.ErrUnexpectedEOF || err == io.EOF {
					return samples, io.EOF
				}
				return samples, err
			}
		}
		if err == io.ErrUnexpectedEOF {
			return nil, io.EOF
		}
		return nil, err
	}

	return newResamplingStream(int(hdr.sampleRate), int(hdr.numChannels), readChunk, rc.Close, seekFn), nil
}
