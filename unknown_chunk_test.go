package wav

import (
	"bytes"
	"encoding/binary"
	"io"
	"path/filepath"
	"testing"
)

func TestUnknownChunkRoundTripPreservesPayloadAndOrder(t *testing.T) {
	dec, buf := decodeWithUnknownChunks(t, makeWavWithUnknownChunks(t))

	if len(dec.UnknownChunks) != 2 {
		t.Fatalf("expected 2 unknown chunks, got %d", len(dec.UnknownChunks))
	}

	for i, want := range []struct {
		id         [4]byte
		beforeData bool
	}{
		{id: [4]byte{'J', 'U', 'N', 'K'}, beforeData: true},
		{id: [4]byte{'x', 't', 'r', 'a'}, beforeData: false},
	} {
		got := dec.UnknownChunks[i]
		if got.ID != want.id {
			t.Fatalf("unknown chunk %d id mismatch: %q", i, got.ID)
		}

		if got.BeforeData != want.beforeData {
			t.Fatalf("unknown chunk %d before data: got %t, want %t", i, got.BeforeData, want.beforeData)
		}
	}

	outPath := filepath.Join(t.TempDir(), "unknown_roundtrip.wav")

	encodeFile(t, outPath, buf, func(out io.WriteSeeker) *Encoder {
		return NewEncoderFromDecoder(out, dec)
	})

	chunks, err := parseWavChunksFromFile(outPath)
	if err != nil {
		t.Fatalf("parse output wav chunks: %v", err)
	}

	prePos := requireChunk(t, chunks, "JUNK", []byte{0x01, 0x02, 0x03, 0x04})
	dataPos := requireChunk(t, chunks, "data", []byte{0x01, 0x00, 0x02, 0x00})
	postPos := requireChunk(t, chunks, "xtra", []byte{0x09, 0x08, 0x07, 0x06})

	if prePos >= dataPos || dataPos >= postPos {
		t.Fatalf("chunk order mismatch: JUNK=%d data=%d xtra=%d", prePos, dataPos, postPos)
	}
}

// requireChunk checks the payload of the chunk id and returns its position.
func requireChunk(t *testing.T, chunks []testChunk, id string, payload []byte) int {
	t.Helper()

	chunk, pos := findChunk(chunks, id)
	if chunk == nil {
		t.Fatalf("missing %s chunk", id)
	}

	if !bytes.Equal(chunk.data, payload) {
		t.Fatalf("%s payload mismatch: got %v", id, chunk.data)
	}

	return pos
}

func makeWavWithUnknownChunks(t *testing.T) []byte {
	t.Helper()

	var b bytes.Buffer
	b.WriteString("RIFF")

	err := binary.Write(&b, binary.LittleEndian, uint32(0))
	if err != nil {
		t.Fatalf("write riff size placeholder: %v", err)
	}

	b.WriteString("WAVE")

	fmtPayload := make([]byte, 16)
	binary.LittleEndian.PutUint16(fmtPayload[0:2], wavFormatPCM)
	binary.LittleEndian.PutUint16(fmtPayload[2:4], 1)
	binary.LittleEndian.PutUint32(fmtPayload[4:8], 8000)
	binary.LittleEndian.PutUint32(fmtPayload[8:12], 16000)
	binary.LittleEndian.PutUint16(fmtPayload[12:14], 2)
	binary.LittleEndian.PutUint16(fmtPayload[14:16], 16)
	writeTestChunk(t, &b, "fmt ", fmtPayload)
	writeTestChunk(t, &b, "JUNK", []byte{0x01, 0x02, 0x03, 0x04})
	writeTestChunk(t, &b, "data", []byte{0x01, 0x00, 0x02, 0x00})
	writeTestChunk(t, &b, "xtra", []byte{0x09, 0x08, 0x07, 0x06})

	out := b.Bytes()
	binary.LittleEndian.PutUint32(out[4:8], uint32(len(out)-8))

	return out
}

func writeTestChunk(t *testing.T, b *bytes.Buffer, id string, payload []byte) {
	t.Helper()

	if len(id) != 4 {
		t.Fatalf("chunk id must be 4 bytes, got %q", id)
	}

	b.WriteString(id)

	err := binary.Write(b, binary.LittleEndian, uint32(len(payload)))
	if err != nil {
		t.Fatalf("write chunk size for %q: %v", id, err)
	}

	if _, err := b.Write(payload); err != nil {
		t.Fatalf("write chunk payload for %q: %v", id, err)
	}

	if len(payload)%2 == 1 {
		err := b.WriteByte(0)
		if err != nil {
			t.Fatalf("write chunk pad for %q: %v", id, err)
		}
	}
}
