package wav

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"testing"

	"github.com/go-audio/audio"
)

// rawWAV returns a 16-bit mono file with the chunks around its fmt chunk, and the
// samples 1 to 4.
func rawWAV(beforeFmt, afterFmt []RawChunk) []byte {
	var body bytes.Buffer

	add := func(id string, data []byte) {
		body.WriteString(id)
		_ = binary.Write(&body, binary.LittleEndian, uint32(len(data)))
		body.Write(data)

		if len(data)%2 != 0 {
			body.WriteByte(0)
		}
	}

	body.WriteString("WAVE")

	for _, c := range beforeFmt {
		add(string(c.ID[:]), c.Data)
	}

	add("fmt ", []byte{1, 0, 1, 0, 0x40, 0x1f, 0, 0, 0x80, 0x3e, 0, 0, 2, 0, 16, 0})

	for _, c := range afterFmt {
		add(string(c.ID[:]), c.Data)
	}

	add("data", []byte{1, 0, 2, 0, 3, 0, 4, 0})

	file := append([]byte("RIFF"), 0, 0, 0, 0)
	binary.LittleEndian.PutUint32(file[4:], uint32(body.Len()))

	return append(file, body.Bytes()...)
}

// bothPlaces returns files with the chunk before and after the fmt chunk.
func bothPlaces(chunk RawChunk) map[string][]byte {
	return map[string][]byte{
		"before fmt": rawWAV([]RawChunk{chunk}, nil),
		"after fmt":  rawWAV(nil, []RawChunk{chunk}),
	}
}

func checkFourSamples(t *testing.T, dec *Decoder) {
	t.Helper()

	buf, err := dec.FullPCMBuffer()
	if err != nil {
		t.Fatalf("audio: %v", err)
	}

	if len(buf.Data) != 4 {
		t.Fatalf("%d samples, want 4", len(buf.Data))
	}

	for i, x := range buf.Data {
		if x != float32(i+1)/32768 {
			t.Errorf("sample %d is %v", i, x)
		}
	}
}

// Metadata that cannot be decoded must not keep the audio from being read, and is still
// an error for ReadMetadata.
func TestAudioDespiteMalformedMetadata(t *testing.T) {
	t.Parallel()

	for name, chunk := range map[string]RawChunk{
		"cue count":        {ID: CIDCue, Data: make([]byte, 52)},
		"cue without rows": {ID: CIDCue, Data: []byte{1, 0, 0, 0}},
		"odd cue":          {ID: CIDCue, Data: []byte{1, 0, 0}},
		"LIST type":        {ID: CIDList, Data: []byte("IN")},
		"LIST entry":       {ID: CIDList, Data: []byte("INFOINAM\xff\xff\x00\x00ab")},
		"smpl":             {ID: CIDSmpl, Data: make([]byte, 7)},
		"too large":        {ID: CIDCue, Data: make([]byte, MaxMetadataChunkBytes+1)},
	} {
		for place, file := range bothPlaces(chunk) {
			t.Run(name+"/"+place, func(t *testing.T) {
				t.Parallel()

				dec := NewDecoder(bytes.NewReader(file))
				checkFourSamples(t, dec)

				if err := dec.Rewind(); err != nil {
					t.Fatal(err)
				}

				checkFourSamples(t, dec)

				strict := NewDecoder(bytes.NewReader(file))
				strict.ReadMetadata()

				if strict.Err() == nil {
					t.Error("ReadMetadata: no error")
				}
			})
		}
	}
}

// Good chunks next to a malformed one are decoded as before.
func TestMetadataNextToMalformed(t *testing.T) {
	t.Parallel()

	title := RawChunk{ID: CIDList, Data: []byte("INFOINAM\x04\x00\x00\x00song")}
	cue := RawChunk{ID: CIDCue, Data: make([]byte, 52)}

	for name, file := range map[string][]byte{
		"both after fmt":  rawWAV(nil, []RawChunk{cue, title}),
		"both before fmt": rawWAV([]RawChunk{title, cue}, nil),
	} {
		dec := NewDecoder(bytes.NewReader(file))
		checkFourSamples(t, dec)

		if dec.Metadata == nil || dec.Metadata.Title != "song" || dec.Metadata.CuePoints != nil {
			t.Errorf("%s: metadata %+v", name, dec.Metadata)
		}
	}
}

// Both files carry a cue chunk that counts no cues but holds two.
func TestAudioOfChannelIDFixtures(t *testing.T) {
	t.Parallel()

	for file, want := range map[string]int{
		"fixtures/6_Channel_ID.wav": 6 * 257411,
		"fixtures/8_Channel_ID.wav": 8 * 386383,
	} {
		wavFile, err := os.Open(file)
		if err != nil {
			t.Fatal(err)
		}
		defer wavFile.Close()

		buf := &audio.Float32Buffer{Data: make([]float32, want+1)}

		got, err := NewDecoder(wavFile).PCMBuffer(buf)
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}

		if got != want {
			t.Errorf("%s: %d samples, want %d", file, got, want)
		}
	}
}

// failingReader fails once at an offset and could go on after that.
type failingReader struct {
	*bytes.Reader

	at     int64
	failed bool
}

var errDisk = errors.New("disk error")

func (r *failingReader) Read(dst []byte) (int, error) {
	pos := r.Size() - int64(r.Len())
	if !r.failed && pos <= r.at && r.at < pos+int64(len(dst)) {
		if pos == r.at {
			r.failed = true

			return 0, errDisk
		}

		dst = dst[:r.at-pos]
	}

	return r.Reader.Read(dst) //nolint:wrapcheck // io.EOF must stay as it is
}

// Skipping malformed metadata must not hide that the file cannot be read or ends early.
func TestMetadataReadErrors(t *testing.T) {
	t.Parallel()

	for name, chunk := range map[string]RawChunk{
		"cue":       {ID: CIDCue, Data: make([]byte, 52)},
		"unknown":   {ID: [4]byte{'J', 'U', 'N', 'K'}, Data: make([]byte, 52)},
		"too large": {ID: CIDCue, Data: make([]byte, MaxMetadataChunkBytes+1)},
	} {
		for place, file := range bothPlaces(chunk) {
			inside := int64(bytes.Index(file, chunk.ID[:]) + 8 + 20)

			err := NewDecoder(&failingReader{Reader: bytes.NewReader(file), at: inside, failed: false}).FwdToPCM()
			if !errors.Is(err, errDisk) {
				t.Errorf("%s %s: %v, want the read error", name, place, err)
			}

			err = NewDecoder(bytes.NewReader(file[:inside])).FwdToPCM()
			if !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
				t.Errorf("%s %s, cut short: %v, want an end of file", name, place, err)
			}
		}
	}
}
