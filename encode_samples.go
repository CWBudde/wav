package wav

import (
	"errors"
	"fmt"
	"io"
	"math"

	"github.com/go-audio/audio"
)

var errNonFiniteSample = errors.New("PCM cannot represent a non-finite sample")

// EncodeSamples writes samples as one complete WAV file: it is NewEncoder,
// Write and Close for callers that hold the whole signal and need no metadata.
// Samples of several channels are interleaved and must form whole frames. The
// arguments after samples are those of NewEncoder; audioFormat is 1 for PCM at
// 8, 16, 24 or 32 bits, or 3 for IEEE float at 32 or 64.
//
// PCM clips samples outside [-1, 1] and rejects NaN and infinities, which IEEE
// float keeps. Samples pass through float32, so float64 input is rounded to it
// at every bit depth.
//
// Invalid input is rejected before anything is written. The writer is not closed.
func EncodeSamples[T ~float32 | ~float64](
	w io.WriteSeeker, samples []T, sampleRate, bitDepth, numChans, audioFormat int,
) error {
	encoder := NewEncoder(w, sampleRate, bitDepth, numChans, audioFormat)
	if err := encoder.validateSamplesFormat(len(samples)); err != nil {
		return fmt.Errorf("wav.EncodeSamples: %w", err)
	}

	data := make([]float32, len(samples))

	for i, sample := range samples {
		value := float64(sample)
		if audioFormat == wavFormatPCM && (math.IsNaN(value) || math.IsInf(value, 0)) {
			return fmt.Errorf("wav.EncodeSamples: %w: sample %d", errNonFiniteSample, i)
		}

		data[i] = float32(sample)
	}

	err := encoder.Write(&audio.Float32Buffer{
		Format:         &audio.Format{SampleRate: sampleRate, NumChannels: numChans},
		Data:           data,
		SourceBitDepth: bitDepth,
	})
	if err != nil {
		return fmt.Errorf("wav.EncodeSamples: %w", err)
	}

	if err := encoder.Close(); err != nil {
		return fmt.Errorf("wav.EncodeSamples: %w", err)
	}

	return nil
}

func (e *Encoder) validateSamplesFormat(count int) error {
	if e.w == nil {
		return errNilWriter
	}

	if err := validateSampleEncoding(e.WavAudioFormat, e.BitDepth); err != nil {
		return err
	}

	if err := e.validateIntGeometry(); err != nil {
		return err
	}

	if count%e.NumChans != 0 {
		return errIntBufferFormat
	}

	return e.validateDataSize(count)
}

func validateSampleEncoding(audioFormat, bitDepth int) error {
	switch audioFormat {
	case wavFormatPCM:
		switch bitDepth {
		case 8, 16, 24, 32:
			return nil
		}

		return fmt.Errorf("%w: %d", errUnsupportedFrameBitSize, bitDepth)
	case wavFormatIEEEFloat:
		switch bitDepth {
		case 32, 64:
			return nil
		}

		return fmt.Errorf("%w: %d", errEncUnsupportedFloatBitDepth, bitDepth)
	default:
		return fmt.Errorf("%w: %d", errUnsupportedWavFormat, audioFormat)
	}
}
