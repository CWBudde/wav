package wav

import (
	"io"
	"os"
	"testing"

	"github.com/go-audio/audio"
)

const (
	fixtureKick       = "fixtures/kick.wav"
	fixtureKick16     = "fixtures/kick-16b441k.wav"
	fixtureBass       = "fixtures/bass.wav"
	fixtureUint8      = "fixtures/M1F1-uint8-AFsp.wav"
	fixtureInt16      = "fixtures/M1F1-int16-AFsp.wav"
	fixtureInt24      = "fixtures/M1F1-int24-AFsp.wav"
	fixtureInt32      = "fixtures/M1F1-int32-AFsp.wav"
	fixtureFloat32    = "fixtures/M1F1-float32-AFsp.wav"
	fixtureFloat64    = "fixtures/M1F1-float64-AFsp.wav"
	fixtureALaw       = "fixtures/M1F1-Alaw-AFsp.wav"
	fixtureMuLaw      = "fixtures/M1F1-mulaw-AFsp.wav"
	fixtureStereo     = "fixtures/stereol.wav"
	fixtureStereoF32  = "fixtures/stereofl.wav"
	fixtureGSM        = "fixtures/addf8-GSM-GW.wav"
	fixtureTrueSpeech = "fixtures/truspech.wav"
	fixtureVoxware    = "fixtures/voxware.wav"
)

// makeTestOutput creates the scratch directory that some tests write to.
func makeTestOutput(t *testing.T) {
	t.Helper()

	err := os.MkdirAll("testOutput", 0o755)
	if err != nil {
		t.Fatalf("create testOutput: %v", err)
	}
}

// openFile opens path and closes it when the test ends.
func openFile(t *testing.T, path string) *os.File {
	t.Helper()

	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}

	t.Cleanup(func() { file.Close() })

	return file
}

// decodeFile decodes all samples of the file at path.
func decodeFile(t *testing.T, path string) (*Decoder, *audio.Float32Buffer) {
	t.Helper()

	dec := NewDecoder(openFile(t, path))

	buf, err := dec.FullPCMBuffer()
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}

	return dec, buf
}

// readMetadataFile decodes the metadata of the file at path.
func readMetadataFile(t *testing.T, path string) *Decoder {
	t.Helper()

	dec := NewDecoder(openFile(t, path))
	dec.ReadMetadata()

	err := dec.Err()
	if err != nil {
		t.Fatalf("read metadata of %s: %v", path, err)
	}

	return dec
}

// encodeFile writes buf to path with the encoder that newEncoder returns.
func encodeFile(
	t *testing.T, path string, buf *audio.Float32Buffer, newEncoder func(io.WriteSeeker) *Encoder,
) {
	t.Helper()

	out, err := os.Create(path)
	if err != nil {
		t.Fatalf("create %s: %v", path, err)
	}

	enc := newEncoder(out)

	err = enc.Write(buf)
	if err != nil {
		t.Fatalf("encode %s: %v", path, err)
	}

	err = enc.Close()
	if err != nil {
		t.Fatalf("close encoder of %s: %v", path, err)
	}

	err = out.Close()
	if err != nil {
		t.Fatalf("close %s: %v", path, err)
	}
}

// streamSamples reads all samples of dec in blocks of blockSize.
func streamSamples(t *testing.T, dec *Decoder, blockSize int) []float32 {
	t.Helper()

	var samples []float32

	buf := &audio.Float32Buffer{
		Format: dec.Format(),
		Data:   make([]float32, blockSize),
	}

	for {
		size, err := dec.PCMBuffer(buf)
		if err != nil {
			t.Fatalf("block size %d: PCMBuffer failed: %v", blockSize, err)
		}

		if size == 0 {
			return samples
		}

		samples = append(samples, buf.Data[:size]...)
	}
}
