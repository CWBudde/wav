package wav

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/go-audio/audio"
)

func TestChunkInventory_RoundTripUnknownFixture(t *testing.T) {
	input := makeWavWithUnknownChunks(t)

	before, err := parseWavChunks(input)
	if err != nil {
		t.Fatalf("parse input chunks: %v", err)
	}

	dec, pcm := decodeWithUnknownChunks(t, input)
	outPath := filepath.Join(t.TempDir(), "inventory_roundtrip.wav")

	encodeFile(t, outPath, pcm, func(out io.WriteSeeker) *Encoder {
		return NewEncoderFromDecoder(out, dec)
	})

	after, err := parseWavChunksFromFile(outPath)
	if err != nil {
		t.Fatalf("parse output chunks: %v", err)
	}

	beforeInventory := buildChunkInventory(before)

	afterInventory := buildChunkInventory(after)
	if !reflect.DeepEqual(beforeInventory, afterInventory) {
		t.Fatalf("chunk inventory mismatch:\n before=%v\n after=%v", beforeInventory, afterInventory)
	}
}

// decodeWithUnknownChunks reads the chunks of data first, then its samples.
func decodeWithUnknownChunks(t *testing.T, data []byte) (*Decoder, *audio.Float32Buffer) {
	t.Helper()

	dec := NewDecoder(bytes.NewReader(data))
	dec.ReadMetadata()

	err := dec.Err()
	if err != nil {
		t.Fatalf("read metadata: %v", err)
	}

	err = dec.Rewind()
	if err != nil {
		t.Fatalf("rewind: %v", err)
	}

	pcm, err := dec.FullPCMBuffer()
	if err != nil {
		t.Fatalf("decode PCM: %v", err)
	}

	return dec, pcm
}

func TestUnsupportedCompressedFormats_ErrorMessageIncludesCodec(t *testing.T) {
	testCases := []struct {
		path string
		name string
		tag  uint16
	}{
		{path: fixtureTrueSpeech, name: "TrueSpeech", tag: 34},
		{path: fixtureVoxware, name: "Voxware", tag: 6172},
	}

	for _, testCase := range testCases {
		t.Run(filepath.Base(testCase.path), func(t *testing.T) {
			file, err := os.Open(testCase.path)
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()

			d := NewDecoder(file)

			_, err = d.FullPCMBuffer()
			if !errors.Is(err, ErrUnsupportedCompressedFormat) {
				t.Fatalf("expected ErrUnsupportedCompressedFormat, got %v", err)
			}

			msg := err.Error()
			if !strings.Contains(msg, testCase.name) {
				t.Fatalf("error %q should include codec name %q", msg, testCase.name)
			}

			if !strings.Contains(msg, strconv.Itoa(int(testCase.tag))) {
				t.Fatalf("error %q should include format tag %d", msg, testCase.tag)
			}
		})
	}
}

func TestDecoder_StreamingParityAcrossSupportedFormats(t *testing.T) {
	testCases := []string{
		fixtureKick,
		fixtureBass,
		fixtureFloat32,
		fixtureFloat64,
		fixtureALaw,
		fixtureMuLaw,
		fixtureGSM,
	}

	for _, fixture := range testCases {
		t.Run(filepath.Base(fixture), func(t *testing.T) {
			_, fullBuf := decodeFile(t, fixture)

			streamDec := NewDecoder(openFile(t, fixture))
			streamDec.ReadInfo()

			err := streamDec.Err()
			if err != nil {
				t.Fatalf("read info: %v", err)
			}

			assertFloat32SlicesClose(t, streamSamples(t, streamDec, 257), fullBuf.Data, 1e-6)
		})
	}
}
