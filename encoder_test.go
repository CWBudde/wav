package wav

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path"
	"testing"

	"github.com/go-audio/audio"
)

func TestEncoderRoundTrip(t *testing.T) {
	makeTestOutput(t)

	testCases := []struct {
		in       string
		out      string
		metadata *Metadata
		desc     string
	}{
		{
			fixtureKick, "testOutput/kick.wav", nil,
			"22050 Hz @ 16 bits, 1 channel(s), 44100 avg bytes/sec, duration: 204.172335ms",
		},
		{
			fixtureKick16, "testOutput/kick-16b441k.wav", nil,
			"2 ch,  44100 Hz, 'lpcm' 16-bit little-endian signed integer",
		},
		{
			fixtureBass, "testOutput/bass.wav", nil,
			"44100 Hz @ 24 bits, 2 channel(s), 264600 avg bytes/sec, duration: 543.378684ms",
		},
		{
			"fixtures/8bit.wav", "testOutput/8bit.wav", &Metadata{
				Artist: "Matt", Copyright: "copyleft", Comments: "A comment", CreationDate: "2017-12-12",
				Engineer: "Matt A", Technician: "Matt Aimonetti",
				Genre: "test", Keywords: "go code", Medium: "Virtual", Title: "Titre",
				Product: "go-audio", Subject: "wav codec",
				Software: "go-audio codec", Source: "Audacity generator",
				Location: "Los Angeles", TrackNbr: "42",
			}, "1 ch,  44100 Hz, 8-bit unsigned integer",
		},
		{"fixtures/32bit.wav", "testOutput/32bit.wav", nil, "1 ch, 44100 Hz, 32-bit little-endian signed integer"},
		// IEEE Float formats
		{fixtureFloat32, "testOutput/M1F1-float32-AFsp.wav", nil, "2 ch, 8000 Hz, 32-bit IEEE float"},
		{fixtureFloat64, "testOutput/M1F1-float64-AFsp.wav", nil, "2 ch, 8000 Hz, 64-bit IEEE float"},
		{fixtureStereoF32, "testOutput/stereofl.wav", nil, "2 ch, 22050 Hz, 32-bit IEEE float"},
	}

	for _, testCase := range testCases {
		t.Run(path.Base(testCase.in), func(t *testing.T) {
			dec, buf := decodeFile(t, testCase.in)

			t.Cleanup(func() { os.Remove(testCase.out) })
			encodeFile(t, testCase.out, buf, func(out io.WriteSeeker) *Encoder {
				enc := NewEncoder(out,
					buf.Format.SampleRate,
					int(dec.BitDepth),
					buf.Format.NumChannels,
					int(dec.WavAudioFormat))
				enc.Metadata = testCase.metadata

				return enc
			})

			newDec, newBuf := decodeFile(t, testCase.out)

			if testCase.metadata != nil {
				newDec.ReadMetadata()
				assertInfoMetadata(t, newDec.Metadata, testCase.metadata)
			}

			if *newBuf.Format != *buf.Format {
				t.Fatalf("format didn't survive the round trip, exp: %+v, got: %+v", *buf.Format, *newBuf.Format)
			}

			assertFloat32SlicesClose(t, newBuf.Data, buf.Data, 1e-5)
		})
	}
}

// assertInfoMetadata compares the LIST/INFO text fields.
func assertInfoMetadata(t *testing.T, got, want *Metadata) {
	t.Helper()

	if got == nil {
		t.Fatal("expected some metadata, got a nil value")
	}

	for _, field := range []struct{ name, got, want string }{
		{"Artist", got.Artist, want.Artist},
		{"Comments", got.Comments, want.Comments},
		{"Copyright", got.Copyright, want.Copyright},
		{"CreationDate", got.CreationDate, want.CreationDate},
		{"Engineer", got.Engineer, want.Engineer},
		{"Technician", got.Technician, want.Technician},
		{"Genre", got.Genre, want.Genre},
		{"Keywords", got.Keywords, want.Keywords},
		{"Medium", got.Medium, want.Medium},
		{"Title", got.Title, want.Title},
		{"Product", got.Product, want.Product},
		{"Subject", got.Subject, want.Subject},
		{"Software", got.Software, want.Software},
		{"Source", got.Source, want.Source},
		{"Location", got.Location, want.Location},
		{"TrackNbr", got.TrackNbr, want.TrackNbr},
	} {
		if field.got != field.want {
			t.Errorf("expected %s to be %s, but was %s", field.name, field.want, field.got)
		}
	}
}

func TestEncoder_WriteFrame_PCM(t *testing.T) {
	makeTestOutput(t)

	tests := []struct {
		name     string
		bitDepth int
		format   int
		value    float32
	}{
		{"8bit PCM", 8, wavFormatPCM, 0.5},
		{"16bit PCM", 16, wavFormatPCM, 0.5},
		{"24bit PCM", 24, wavFormatPCM, -0.25},
		{"32bit PCM", 32, wavFormatPCM, 0.75},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			outPath := path.Join("testOutput", "writeframe_"+testCase.name+".wav")

			file, err := os.Create(outPath)
			if err != nil {
				t.Fatal(err)
			}
			defer os.Remove(outPath)

			enc := NewEncoder(file, 44100, testCase.bitDepth, 1, testCase.format)
			for range 100 {
				err := enc.WriteFrame(testCase.value)
				if err != nil {
					t.Fatalf("WriteFrame failed: %v", err)
				}
			}

			if err := enc.Close(); err != nil {
				t.Fatal(err)
			}

			file.Close()

			verify, err := os.Open(outPath)
			if err != nil {
				t.Fatal(err)
			}
			defer verify.Close()

			dec := NewDecoder(verify)
			if !dec.IsValidFile() {
				t.Fatal("output should be a valid wav file")
			}
		})
	}
}

func TestEncoder_WriteFrame_Float(t *testing.T) {
	makeTestOutput(t)

	tests := []struct {
		name     string
		bitDepth int
		value    any
	}{
		{"float32 32bit", 32, float32(0.5)},
		{"float32 64bit", 64, float32(-0.25)},
		{"float64 32bit", 32, float64(0.75)},
		{"float64 64bit", 64, float64(-0.5)},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			outPath := path.Join("testOutput", "writeframe_float_"+testCase.name+".wav")

			file, err := os.Create(outPath)
			if err != nil {
				t.Fatal(err)
			}
			defer os.Remove(outPath)

			enc := NewEncoder(file, 44100, testCase.bitDepth, 1, wavFormatIEEEFloat)
			for range 100 {
				err := enc.WriteFrame(testCase.value)
				if err != nil {
					t.Fatalf("WriteFrame failed: %v", err)
				}
			}

			if err := enc.Close(); err != nil {
				t.Fatal(err)
			}

			file.Close()

			verify, err := os.Open(outPath)
			if err != nil {
				t.Fatal(err)
			}
			defer verify.Close()

			dec := NewDecoder(verify)
			if !dec.IsValidFile() {
				t.Fatal("output should be a valid wav file")
			}
		})
	}
}

func TestEncoder_WriteFrame_G711(t *testing.T) {
	makeTestOutput(t)

	tests := []struct {
		name   string
		format int
	}{
		{"alaw", wavFormatALaw},
		{"mulaw", wavFormatMuLaw},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			outPath := path.Join("testOutput", "writeframe_"+testCase.name+".wav")

			file, err := os.Create(outPath)
			if err != nil {
				t.Fatal(err)
			}
			defer os.Remove(outPath)

			enc := NewEncoder(file, 8000, 8, 1, testCase.format)
			for range 100 {
				err := enc.WriteFrame(float32(0.3))
				if err != nil {
					t.Fatalf("WriteFrame failed: %v", err)
				}
			}

			if err := enc.Close(); err != nil {
				t.Fatal(err)
			}

			file.Close()

			verify, err := os.Open(outPath)
			if err != nil {
				t.Fatal(err)
			}
			defer verify.Close()

			dec := NewDecoder(verify)
			if !dec.IsValidFile() {
				t.Fatal("output should be a valid wav file")
			}
		})
	}
}

func TestEncoder_WriteFrame_DefaultType(t *testing.T) {
	makeTestOutput(t)

	outPath := path.Join("testOutput", "writeframe_int16.wav")

	file, err := os.Create(outPath)
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(outPath)

	enc := NewEncoder(file, 44100, 16, 1, wavFormatPCM)
	// WriteFrame with int16 goes through the default case
	if err := enc.WriteFrame(int16(1000)); err != nil {
		t.Fatalf("WriteFrame with int16 failed: %v", err)
	}

	if err := enc.Close(); err != nil {
		t.Fatal(err)
	}

	file.Close()
}

func TestEncoder_Close_NilEncoder(t *testing.T) {
	var e *Encoder

	err := e.Close()
	if err != nil {
		t.Fatalf("Close on nil encoder should return nil, got %v", err)
	}
}

func TestEncoder_Close_NilWriter(t *testing.T) {
	e := &Encoder{}

	err := e.Close()
	if err != nil {
		t.Fatalf("Close with nil writer should return nil, got %v", err)
	}
}

func TestEncoder_AddBuffer_Nil(t *testing.T) {
	var buf bytes.Buffer

	e := NewEncoder(nopWriteSeeker{&buf}, 44100, 16, 1, wavFormatPCM)

	err := e.addBuffer(nil)
	if err == nil {
		t.Fatal("addBuffer(nil) should return error")
	}
}

func TestEncoder_Write_MultipleBuffers(t *testing.T) {
	makeTestOutput(t)

	outPath := path.Join("testOutput", "multi_write.wav")

	file, err := os.Create(outPath)
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(outPath)

	enc := NewEncoder(file, 44100, 16, 1, wavFormatPCM)
	format := &audio.Format{NumChannels: 1, SampleRate: 44100}

	// Write two separate buffers
	for range 2 {
		buf := &audio.Float32Buffer{
			Data:           []float32{0.1, 0.2, 0.3, -0.1, -0.2, -0.3},
			Format:         format,
			SourceBitDepth: 16,
		}

		err := enc.Write(buf)
		if err != nil {
			t.Fatal(err)
		}
	}

	if err := enc.Close(); err != nil {
		t.Fatal(err)
	}

	file.Close()

	verify, err := os.Open(outPath)
	if err != nil {
		t.Fatal(err)
	}
	defer verify.Close()

	dec := NewDecoder(verify)

	pcm, err := dec.FullPCMBuffer()
	if err != nil {
		t.Fatal(err)
	}

	if len(pcm.Data) != 12 {
		t.Fatalf("expected 12 samples, got %d", len(pcm.Data))
	}
}

// nopWriteSeeker wraps a bytes.Buffer to satisfy io.WriteSeeker.
type nopWriteSeeker struct {
	buf *bytes.Buffer
}

func (n nopWriteSeeker) Write(p []byte) (int, error) {
	written, err := n.buf.Write(p)
	if err != nil {
		return written, fmt.Errorf("buffer write failed: %w", err)
	}

	return written, nil
}

func (n nopWriteSeeker) Seek(offset int64, whence int) (int64, error) {
	return 0, nil
}
