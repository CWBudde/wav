package wav

import "testing"

// chunkAPI is the chunk accessor set that Decoder and Encoder have in common.
type chunkAPI interface {
	FormatChunk() *FmtChunk
	RawChunks() []RawChunk
	SetRawChunks(chunks []RawChunk)
}

func TestDecoderChunkAPIs(t *testing.T) {
	dec := &Decoder{FmtChunk: newExtensibleFmtChunk(), UnknownChunks: newJunkChunks(true)}
	testChunkAPIs(t, dec, dec.FmtChunk, &dec.UnknownChunks)
}

func TestEncoderChunkAPIs(t *testing.T) {
	enc := &Encoder{FmtChunk: newExtensibleFmtChunk(), UnknownChunks: newJunkChunks(false)}
	testChunkAPIs(t, enc, enc.FmtChunk, &enc.UnknownChunks)
}

func newExtensibleFmtChunk() *FmtChunk {
	return &FmtChunk{
		FormatTag: wavFormatExtensible,
		Extensible: &FmtExtensible{
			ValidBitsPerSample: 16,
			ChannelMask:        0x3,
			SubFormat:          makeSubFormatGUID(wavFormatPCM),
		},
	}
}

func newJunkChunks(beforeData bool) []RawChunk {
	return []RawChunk{
		{ID: [4]byte{'J', 'U', 'N', 'K'}, Size: 3, Data: []byte{1, 2, 3}, BeforeData: beforeData},
	}
}

// testChunkAPIs checks that api copies on read and write. fmtChunk and unknown
// are the fields behind it.
func testChunkAPIs(t *testing.T, api chunkAPI, fmtChunk *FmtChunk, unknown *[]RawChunk) {
	t.Helper()

	gotFmt := api.FormatChunk()
	if gotFmt == nil || gotFmt.Extensible == nil {
		t.Fatal("expected fmt chunk copy")
	}

	if gotFmt == fmtChunk {
		t.Fatal("format chunk should be copied")
	}

	gotFmt.Extensible.ChannelMask = 0x4
	if fmtChunk.Extensible.ChannelMask != 0x3 {
		t.Fatal("changing the format chunk copy should not change the original")
	}

	raw := api.RawChunks()
	if len(raw) != 1 {
		t.Fatalf("expected 1 raw chunk, got %d", len(raw))
	}

	raw[0].Data[0] = 9
	if (*unknown)[0].Data[0] != 1 {
		t.Fatal("raw chunks should be copied")
	}

	api.SetRawChunks([]RawChunk{{ID: [4]byte{'x', 't', 'r', 'a'}, Data: []byte{7, 8}}})

	if len(*unknown) != 1 || (*unknown)[0].ID != [4]byte{'x', 't', 'r', 'a'} {
		t.Fatalf("set raw chunks failed: %+v", *unknown)
	}

	in := []RawChunk{{ID: [4]byte{'t', 'e', 's', 't'}, Data: []byte{4, 5, 6}}}
	api.SetRawChunks(in)

	in[0].Data[0] = 0
	if (*unknown)[0].Data[0] != 4 {
		t.Fatal("SetRawChunks should copy input")
	}
}

func TestChunkAPIs_NilReceivers(t *testing.T) {
	var dec *Decoder
	if dec.FormatChunk() != nil {
		t.Fatal("nil decoder FormatChunk should be nil")
	}

	if dec.RawChunks() != nil {
		t.Fatal("nil decoder RawChunks should be nil")
	}

	dec.SetRawChunks([]RawChunk{{ID: [4]byte{'a', 'b', 'c', 'd'}}})

	var enc *Encoder
	if enc.FormatChunk() != nil {
		t.Fatal("nil encoder FormatChunk should be nil")
	}

	if enc.RawChunks() != nil {
		t.Fatal("nil encoder RawChunks should be nil")
	}

	enc.SetRawChunks([]RawChunk{{ID: [4]byte{'a', 'b', 'c', 'd'}}})
}
