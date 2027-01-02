# Changelog

## [v0.1.6] - 2027-01-02

- `Encoder.WriteFrame` returns an error when writing the header fails. It used to
  discard that error and keep writing, which left a corrupt file.
- `Decoder.PCMBuffer` returns read errors of GSM 6.10 streams. It used to treat
  them as the end of the stream.
- `wavtoaiff` fails when the WAV data cannot be decoded. It used to write a
  truncated or empty AIFF file and report success.
- `Decoder.FwdToPCM`, and with it `PCMBuffer`, `FullPCMBuffer` and `Rewind`, skip
  metadata chunks that are malformed or over 16 MiB. Since v0.1.2 they refused such
  files although the audio was fine, for example `fixtures/6_Channel_ID.wav`.
  `ReadMetadata` still returns an error, as do read errors and files that end early.

## v0.1.5

- Add `EncodeSamples`, which writes a slice of `float32` or `float64` samples as
  one complete PCM or IEEE float WAV file. It replaces creating an encoder,
  filling an `audio.Float32Buffer`, writing and closing. Invalid formats, partial
  frames, non-finite PCM samples and signals too long for RIFF's 32-bit sizes are
  rejected before anything is written.

## [v0.1.4] - 2026-10-04

- Correct unsigned 8-bit PCM float conversion to `(byte - 128) / 128` and
  matching centered quantization. Byte 128 is exact silence; positive full scale
  is 127/128, matching signed PCM conventions. Previously the 127.5 center
  introduced DC offset. Exhaustive tests cover all 256 byte round trips.

## v0.1.3

- Add `Encoder.WriteInt(*audio.IntBuffer)` for direct interleaved signed PCM
  8/16/24/32 codes without floating-point conversion. PCM32 low bits and signed
  endpoints remain exact; PCM8 writes the WAV unsigned bias of 128.
- Validate format, whole frames, source depth, signed code ranges and RIFF/header
  bounds before mutating encoder state or writing bytes. Streaming calls reuse
  byte scratch and preserve padding, successive writes and annotation chunks.
- Native and WASM byte goldens cover exact PCM codes, chunk partition parity,
  stereo/empty/mixed writes, odd data/chunk padding, metadata and atomic invalid
  input rejection.

## v0.1.2

- Add bounded cue encoding and atomic count-validated decoding. Cue positions
  in ordinary PCM/IEEE WAV are documented as sample-frame offsets.
- Add `Metadata.AssociatedData`, `AssociatedData`, `CueLabel`, and `CueRegion`
  for LIST/adtl `labl`, `note`, and `ltxt` metadata. Decode labels independently
  of cue order; multiple associated-data lists append valid records without
  publishing partially parsed lists. Preserve unknown adtl subchunk payloads.
- Export `DecodeAssociatedDataChunk`, `EncodeCueChunk`, and
  `EncodeAssociatedDataChunk` for selective bounded decoding and exact chunk
  sizing. `Encoder.Metadata` writes cue and associated-data chunks directly.
- Bound metadata chunk allocations to 16 MiB and whole-file metadata scans to
  64 MiB. Reject malformed cue counts, nested LIST lengths, truncated records,
  missing alignment bytes, nil cue rows, and embedded NUL encoding text.
- Parse and emit word alignment per INFO/adtl subchunk. Preserve unknown LIST
  types and odd raw payloads without including RIFF padding in payload sizes.
- Scan all metadata even when earlier header metadata was already decoded;
  propagate malformed metadata errors rather than overwriting them at EOF.
- Regression coverage includes non-ASCII/odd labels, zero/large cue IDs,
  region locale fields, pre-cue/multiple adtl lists, malformed/oversized data,
  encoder integration, raw-chunk exact round-trip, and FL Studio fixture data.

## v0.1.1

- Preserve IEEE float32 and float64 sample bits when encoding, including values
  outside [-1, 1], infinities, NaN payloads, and signed zero. Decode IEEE floats
  without clipping; float32 samples retain their bits. Conversion between
  float widths follows Go's numeric conversion; integer PCM still clips.
- Add RIFF alignment padding after odd-length audio payloads, before post-data
  chunks and metadata. Data chunk sizes count only serialized sample bytes;
  RIFF sizes include alignment padding. Odd-length LIST metadata also receives
  its required alignment byte.
- Keep data-chunk padding out of decoded PCM8 and G.711 audio samples while
  advancing over it before subsequent chunks.
- Allocate the encoder's temporary buffer lazily instead of reserving one minute
  of audio at construction. Each `Write` continues to flush its samples.
- Decode streaming PCM, IEEE float, and G.711 samples directly from reusable
  byte blocks. Eliminate per-sample readers and repeated byte-buffer allocations;
  short reads are assembled into complete samples before conversion.
- Validate raw float payload bits, PCM8 clipping and odd-chunk boundaries,
  post-data metadata, and lazy streaming buffer retention in regression tests.
