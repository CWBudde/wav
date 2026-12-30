package wav

import (
	"bytes"
	"errors"
	"math"
	"testing"

	"github.com/go-audio/audio"
)

// encodeWithEncoder is what EncodeSamples replaces at its call sites.
func encodeWithEncoder(t *testing.T, samples []float32, bitDepth, numChans, audioFormat int) []byte {
	t.Helper()

	writer := new(intMemoryWriter)
	encoder := NewEncoder(writer, 48000, bitDepth, numChans, audioFormat)

	err := encoder.Write(&audio.Float32Buffer{
		Format:         &audio.Format{SampleRate: 48000, NumChannels: numChans},
		Data:           samples,
		SourceBitDepth: bitDepth,
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := encoder.Close(); err != nil {
		t.Fatal(err)
	}

	return writer.data
}

func TestEncodeSamplesMatchesTheEncoder(t *testing.T) {
	samples := []float32{0, 0.25, -0.5, 1, -1, 1.5}

	for _, testCase := range []struct {
		name                            string
		bitDepth, numChans, audioFormat int
		count                           int
	}{
		{"mono 8-bit, odd data size", 8, 1, wavFormatPCM, 5},
		{"mono 16-bit", 16, 1, wavFormatPCM, 6},
		{"mono 24-bit, odd data size", 24, 1, wavFormatPCM, 5},
		{"stereo 16-bit", 16, 2, wavFormatPCM, 6},
		{"stereo 32-bit", 32, 2, wavFormatPCM, 6},
		{"stereo float", 32, 2, wavFormatIEEEFloat, 6},
		{"mono 64-bit float", 64, 1, wavFormatIEEEFloat, 6},
		{"no samples", 16, 1, wavFormatPCM, 0},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			input := samples[:testCase.count]
			want := encodeWithEncoder(t, input, testCase.bitDepth, testCase.numChans, testCase.audioFormat)

			single := new(intMemoryWriter)
			if err := EncodeSamples(single, input, 48000,
				testCase.bitDepth, testCase.numChans, testCase.audioFormat); err != nil {
				t.Fatal(err)
			}

			if !bytes.Equal(single.data, want) {
				t.Errorf("float32 samples: got % x\nwant % x", single.data, want)
			}

			wide := make([]float64, len(input))
			for i, sample := range input {
				wide[i] = float64(sample)
			}

			double := new(intMemoryWriter)
			if err := EncodeSamples(double, wide, 48000,
				testCase.bitDepth, testCase.numChans, testCase.audioFormat); err != nil {
				t.Fatal(err)
			}

			if !bytes.Equal(double.data, want) {
				t.Errorf("float64 samples: got % x\nwant % x", double.data, want)
			}
		})
	}
}

func TestEncodeSamplesKeepsNonFiniteFloatSamples(t *testing.T) {
	samples := []float32{float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1))}

	writer := new(intMemoryWriter)
	if err := EncodeSamples(writer, samples, 48000, 32, 1, wavFormatIEEEFloat); err != nil {
		t.Fatal(err)
	}

	if want := encodeWithEncoder(t, samples, 32, 1, wavFormatIEEEFloat); !bytes.Equal(writer.data, want) {
		t.Fatalf("got % x\nwant % x", writer.data, want)
	}
}

func TestEncodeSamplesRejectsBeforeWriting(t *testing.T) {
	valid := []float64{0, 0.5}

	for _, testCase := range []struct {
		name                                        string
		samples                                     []float64
		sampleRate, bitDepth, numChans, audioFormat int
	}{
		{"NaN in PCM", []float64{0, math.NaN()}, 48000, 16, 1, wavFormatPCM},
		{"infinity in PCM", []float64{0, math.Inf(-1)}, 48000, 24, 1, wavFormatPCM},
		{"no sample rate", valid, 0, 16, 1, wavFormatPCM},
		{"no channels", valid, 48000, 16, 0, wavFormatPCM},
		{"partial frame", []float64{0, 0.5, 1}, 48000, 16, 2, wavFormatPCM},
		{"PCM bit depth", valid, 48000, 12, 1, wavFormatPCM},
		{"float bit depth", valid, 48000, 16, 1, wavFormatIEEEFloat},
		{"companded format", valid, 48000, 8, 1, wavFormatALaw},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			writer := new(intMemoryWriter)

			err := EncodeSamples(writer, testCase.samples, testCase.sampleRate,
				testCase.bitDepth, testCase.numChans, testCase.audioFormat)
			if err == nil {
				t.Error("accepted")
			}

			if len(writer.data) != 0 {
				t.Errorf("wrote %d bytes", len(writer.data))
			}
		})
	}

	if err := EncodeSamples(nil, valid, 48000, 16, 1, wavFormatPCM); err == nil {
		t.Error("accepted a nil writer")
	}
}

func TestEncodeSamplesReportsWriteFailure(t *testing.T) {
	writer := new(intMemoryWriter)
	writer.fail = true

	if err := EncodeSamples(writer, []float32{0}, 48000, 16, 1, wavFormatPCM); err == nil {
		t.Fatal("a failed write was not reported")
	}
}

// Checked on the count alone, since the smallest rejected signal takes gigabytes.
func TestEncodeSamplesRejectsSizesBeyondRIFF(t *testing.T) {
	const largest = (math.MaxUint32 - 44) / 8

	for _, testCase := range []struct {
		name  string
		count int
		want  error
	}{
		{"largest that fits", largest, nil},
		{"one more sample", largest + 1, errIntSize},
		{"data size wrapping to zero", 1 << 29, errIntSize},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			encoder := NewEncoder(new(intMemoryWriter), 48000, 64, 1, wavFormatIEEEFloat)
			if err := encoder.validateSamplesFormat(testCase.count); !errors.Is(err, testCase.want) {
				t.Fatalf("%d samples: error = %v, want %v", testCase.count, err, testCase.want)
			}
		})
	}
}
