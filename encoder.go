package wav

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"

	"github.com/go-audio/audio"
	"github.com/go-audio/riff"
)

// Encoder encodes LPCM data into a wav containter.
type Encoder struct {
	w   io.WriteSeeker
	buf *bytes.Buffer

	SampleRate int
	BitDepth   int
	NumChans   int

	// A number indicating the WAVE format category of the file. The content of
	// the <format-specific-fields> portion of the ‘fmt’ chunk, and the
	// interpretation of the waveform data, depend on this value. PCM = 1 (i.e.
	// Linear quantization) Values other than 1 indicate some form of
	// compression.
	WavAudioFormat int
	// FmtChunk optionally controls fmt chunk serialization, including
	// WAVE_FORMAT_EXTENSIBLE fields.
	FmtChunk *FmtChunk

	// Metadata contains metadata to inject in the file.
	Metadata *Metadata
	// UnknownChunks contains non-core chunks to preserve on write.
	UnknownChunks []RawChunk

	WrittenBytes     int
	frames           int
	pcmChunkStarted  bool
	pcmChunkSizePos  int
	pcmChunkSize     uint32
	wroteHeader      bool // true if we've written the header out
	wroteUnknownPre  bool
	wroteUnknownPost bool
}

// NewEncoder creates a new encoder to create a new wav file.
// Don't forget to add Frames to the encoder before writing.
// Its temporary sample buffer is allocated lazily on the first Write.
func NewEncoder(w io.WriteSeeker, sampleRate, bitDepth, numChans, audioFormat int) *Encoder {
	return &Encoder{
		w:              w,
		buf:            new(bytes.Buffer),
		SampleRate:     sampleRate,
		BitDepth:       bitDepth,
		NumChans:       numChans,
		WavAudioFormat: audioFormat,
	}
}

// NewEncoderFromDecoder creates an encoder initialized from decoder settings.
// It carries format details and preserved unknown chunks for round-trip flows.
func NewEncoderFromDecoder(w io.WriteSeeker, dec *Decoder) *Encoder {
	if dec == nil {
		return NewEncoder(w, 0, 0, 0, 0)
	}

	enc := NewEncoder(w, int(dec.SampleRate), int(dec.BitDepth), int(dec.NumChans), int(dec.WavAudioFormat))
	if dec.FmtChunk != nil {
		enc.FmtChunk = dec.FmtChunk.Clone()
	}

	if len(dec.UnknownChunks) > 0 {
		enc.UnknownChunks = make([]RawChunk, len(dec.UnknownChunks))
		for i := range dec.UnknownChunks {
			enc.UnknownChunks[i] = dec.UnknownChunks[i].Clone()
		}
	}

	return enc
}

// AddLE serializes and adds the passed value using little endian.
func (e *Encoder) AddLE(src any) error {
	e.WrittenBytes += binary.Size(src)

	err := binary.Write(e.w, binary.LittleEndian, src)
	if err != nil {
		return fmt.Errorf("failed to write little endian: %w", err)
	}

	return nil
}

// AddBE serializes and adds the passed value using big endian.
func (e *Encoder) AddBE(src any) error {
	e.WrittenBytes += binary.Size(src)

	err := binary.Write(e.w, binary.BigEndian, src)
	if err != nil {
		return fmt.Errorf("failed to write big endian: %w", err)
	}

	return nil
}

var (
	errNilBuffer                   = errors.New("can't add a nil buffer")
	errAlreadyWroteHdr             = errors.New("already wrote header")
	errNilEncoder                  = errors.New("can't write a nil encoder")
	errNilWriter                   = errors.New("can't write to a nil writer")
	errEncUnsupportedFloatBitDepth = errors.New("unsupported float bit depth")
	errUnsupportedFrameBitSize     = errors.New("can't add frames of bit size")
)

func (e *Encoder) addBuffer(buf *audio.Float32Buffer) error {
	if buf == nil {
		return errNilBuffer
	}

	frameCount := buf.NumFrames()
	audioFormat := e.effectiveAudioFormat()
	// Samples are staged in e.buf to avoid one small write per sample.
	scratch := make([]byte, 0, 8)

	for i := range frameCount {
		for j := range buf.Format.NumChannels {
			sample, err := appendSample(scratch, buf.Data[i*buf.Format.NumChannels+j], audioFormat, e.BitDepth)
			if err != nil {
				return err
			}

			e.buf.Write(sample)
		}

		e.frames++
	}

	n, err := e.w.Write(e.buf.Bytes())
	if err != nil {
		e.WrittenBytes += n
		return fmt.Errorf("failed to write buffer: %w", err)
	}

	e.WrittenBytes += e.buf.Len()
	e.buf.Reset()

	return nil
}

// appendSample appends value to dst, serialized in the given sample format.
func appendSample(dst []byte, value float32, audioFormat, bitDepth int) ([]byte, error) {
	switch audioFormat {
	case wavFormatPCM:
		return appendPCMSample(dst, value, bitDepth)
	case wavFormatIEEEFloat:
		return appendFloatSample(dst, value, bitDepth)
	case wavFormatALaw:
		if bitDepth != 8 {
			return nil, fmt.Errorf("%w: %d", errUnsupportedALawBitDepth, bitDepth)
		}

		return append(dst, encodeALawSample(int16(float32ToPCMInt32(value, 16)))), nil
	case wavFormatMuLaw:
		if bitDepth != 8 {
			return nil, fmt.Errorf("%w: %d", errUnsupportedMuLawBitDepth, bitDepth)
		}

		return append(dst, encodeMuLawSample(int16(float32ToPCMInt32(value, 16)))), nil
	default:
		return nil, fmt.Errorf("%w: %d", errUnsupportedWavFormat, audioFormat)
	}
}

func appendPCMSample(dst []byte, value float32, bitDepth int) ([]byte, error) {
	switch bitDepth {
	case 8:
		return append(dst, float32ToPCMUint8(value)), nil
	case 16:
		return binary.LittleEndian.AppendUint16(dst, uint16(float32ToPCMInt32(value, 16))), nil
	case 24:
		sample := uint32(float32ToPCMInt32(value, 24))

		return append(dst, byte(sample), byte(sample>>8), byte(sample>>16)), nil
	case 32:
		return binary.LittleEndian.AppendUint32(dst, uint32(float32ToPCMInt32(value, 32))), nil
	default:
		return nil, fmt.Errorf("%w: %d", errUnsupportedFrameBitSize, bitDepth)
	}
}

func appendFloatSample(dst []byte, value float32, bitDepth int) ([]byte, error) {
	switch bitDepth {
	case 32:
		return binary.LittleEndian.AppendUint32(dst, math.Float32bits(value)), nil
	case 64:
		return binary.LittleEndian.AppendUint64(dst, math.Float64bits(float64(value))), nil
	default:
		return nil, fmt.Errorf("%w: %d", errEncUnsupportedFloatBitDepth, bitDepth)
	}
}

func (e *Encoder) writeHeader() error {
	if e == nil {
		return errNilEncoder
	}

	if e.wroteHeader {
		return errAlreadyWroteHdr
	}

	e.wroteHeader = true

	if e.w == nil {
		return errNilWriter
	}

	if e.WrittenBytes > 0 {
		return nil
	}

	// riff ID
	err := e.AddLE(riff.RiffID)
	if err != nil {
		return err
	}
	// file size uint32, to update later on.
	err = e.AddLE(uint32(4294967295))
	if err != nil {
		return err
	}
	// wave headers
	err = e.AddLE(riff.WavFormatID)
	if err != nil {
		return err
	}
	// form
	err = e.AddLE(riff.FmtID)
	if err != nil {
		return err
	}

	return e.writeFmtChunk()
}

// Write encodes and writes the passed buffer to the underlying writer.
// Don't forget to Close() the encoder or the file won't be valid.
func (e *Encoder) Write(buf *audio.Float32Buffer) error {
	if err := e.startDataChunk(); err != nil {
		return err
	}

	return e.addBuffer(buf)
}

func (e *Encoder) startDataChunk() error {
	if !e.wroteHeader {
		err := e.writeHeader()
		if err != nil {
			return err
		}
	}

	if e.pcmChunkStarted {
		return nil
	}

	err := e.writePreDataChunks()
	if err != nil {
		return err
	}

	// sound header
	err = e.AddLE(riff.DataFormatID)
	if err != nil {
		return fmt.Errorf("error encoding sound header %w", err)
	}

	e.pcmChunkStarted = true

	// write a temporary chunksize
	e.pcmChunkSizePos = e.WrittenBytes

	err = e.AddLE(uint32(4294967295))
	if err != nil {
		return fmt.Errorf("%w when writing wav data chunk size header", err)
	}

	return nil
}

// WriteFrame writes a single frame of data to the underlying writer.
func (e *Encoder) WriteFrame(value any) error {
	err := e.startDataChunk()
	if err != nil {
		return err
	}

	e.frames++

	switch val := value.(type) {
	case float32:
		return e.writeSample(val)
	case float64:
		// Only 64-bit float files can hold the value without narrowing it.
		if e.effectiveAudioFormat() == wavFormatIEEEFloat && e.BitDepth == 64 {
			return e.AddLE(val)
		}

		return e.writeSample(float32(val))
	default:
		return e.AddLE(value)
	}
}

func (e *Encoder) writeSample(value float32) error {
	sample, err := appendSample(nil, value, e.effectiveAudioFormat(), e.BitDepth)
	if err != nil {
		return err
	}

	return e.AddLE(sample)
}

func (e *Encoder) effectiveAudioFormat() int {
	if e.FmtChunk != nil {
		return int(e.FmtChunk.EffectiveFormatTag())
	}

	return e.WavAudioFormat
}

func (e *Encoder) effectiveBlockAlign() int {
	return e.NumChans * bytesPerSample(e.BitDepth)
}

func (e *Encoder) buildFmtChunkForWrite() *FmtChunk {
	blockAlign := e.effectiveBlockAlign()

	chunk := &FmtChunk{
		FormatTag:      uint16(e.WavAudioFormat),
		NumChannels:    uint16(e.NumChans),
		SampleRate:     uint32(e.SampleRate),
		AvgBytesPerSec: uint32(e.SampleRate * blockAlign),
		BlockAlign:     uint16(blockAlign),
		BitsPerSample:  uint16(e.BitDepth),
	}
	if e.FmtChunk != nil {
		chunk = e.FmtChunk.Clone()
		chunk.NumChannels = uint16(e.NumChans)
		chunk.SampleRate = uint32(e.SampleRate)
		chunk.BlockAlign = uint16(blockAlign)
		chunk.BitsPerSample = uint16(e.BitDepth)
		chunk.AvgBytesPerSec = uint32(e.SampleRate * blockAlign)
	}

	if chunk.FormatTag == wavFormatExtensible && chunk.Extensible == nil {
		chunk.Extensible = &FmtExtensible{
			ValidBitsPerSample: uint16(e.BitDepth),
			SubFormat:          makeSubFormatGUID(uint16(e.effectiveAudioFormat())),
		}
	}

	return chunk
}

func (e *Encoder) writeFmtChunk() error {
	chunk := e.buildFmtChunkForWrite()
	needsExtensible := chunk.FormatTag == wavFormatExtensible && chunk.Extensible != nil

	chunkSize := uint32(16)
	if needsExtensible {
		chunkSize += 2 + 22 + uint32(len(chunk.Extensible.ExtraData))
	}

	err := e.writeFmtFields([]fmtField{
		{"fmt chunk size", chunkSize},
		{"format tag", chunk.FormatTag},
		{"number of channels", chunk.NumChannels},
		{"sample rate", chunk.SampleRate},
		{"avg bytes per sec", chunk.AvgBytesPerSec},
		{"block align", chunk.BlockAlign},
		{"bits per sample", chunk.BitsPerSample},
	})
	if err != nil || !needsExtensible {
		return err
	}

	return e.writeFmtExtension(chunk.Extensible)
}

func (e *Encoder) writeFmtExtension(ext *FmtExtensible) error {
	err := e.writeFmtFields([]fmtField{
		{"fmt extension length", uint16(22 + len(ext.ExtraData))},
		{"valid bits per sample", ext.ValidBitsPerSample},
		{"channel mask", ext.ChannelMask},
		{"sub format", ext.SubFormat},
	})
	if err != nil {
		return err
	}

	if len(ext.ExtraData) == 0 {
		return nil
	}

	n, err := e.w.Write(ext.ExtraData)
	e.WrittenBytes += n

	if err != nil {
		return fmt.Errorf("error encoding extensible extra data - %w", err)
	}

	return nil
}

type fmtField struct {
	name  string
	value any
}

func (e *Encoder) writeFmtFields(fields []fmtField) error {
	for _, field := range fields {
		err := e.AddLE(field.value)
		if err != nil {
			return fmt.Errorf("error encoding the %s - %w", field.name, err)
		}
	}

	return nil
}

func (e *Encoder) writeMetadata() error {
	if e == nil || e.Metadata == nil {
		return nil
	}

	err := e.encodeMetadataViaRegistry()
	if err != nil {
		return err
	}

	chunkData, err := encodeInfoChunk(e)
	if err != nil {
		return fmt.Errorf("encode INFO: %w", err)
	}

	if len(chunkData) == 0 {
		return nil
	}

	err = e.AddBE(CIDList)
	if err != nil {
		return fmt.Errorf("failed to write the LIST chunk ID: %w", err)
	}

	err = e.AddLE(uint32(len(chunkData)))
	if err != nil {
		return fmt.Errorf("failed to write the LIST chunk size: %w", err)
	}

	if err := e.AddBE(chunkData); err != nil {
		return err
	}

	if len(chunkData)%2 == 1 {
		return e.AddLE(uint8(0))
	}

	return nil
}

func (e *Encoder) encodeMetadataViaRegistry() error {
	registry := newDefaultChunkRegistry()

	for _, handler := range registry.handlers {
		err := handler.Encode(e)
		if err == nil || errors.Is(err, errChunkEncodeNotSupported) {
			continue
		}

		return fmt.Errorf("failed to encode metadata chunk with %T: %w", handler, err)
	}

	return nil
}

func (e *Encoder) writeRawChunk(chunk RawChunk) error {
	size := uint32(len(chunk.Data))

	err := e.AddBE(chunk.ID)
	if err != nil {
		return fmt.Errorf("failed to write raw chunk id %q: %w", chunk.ID, err)
	}

	err = e.AddLE(size)
	if err != nil {
		return fmt.Errorf("failed to write raw chunk size %q: %w", chunk.ID, err)
	}

	if len(chunk.Data) > 0 {
		n, err := e.w.Write(chunk.Data)
		e.WrittenBytes += n

		if err != nil {
			return fmt.Errorf("failed to write raw chunk payload %q: %w", chunk.ID, err)
		}
	}

	if size%2 == 1 {
		n, err := e.w.Write([]byte{0})
		e.WrittenBytes += n

		if err != nil {
			return fmt.Errorf("failed to write raw chunk padding %q: %w", chunk.ID, err)
		}
	}

	return nil
}

func (e *Encoder) writeUnknownChunks(beforeData bool) error {
	for _, chunk := range e.UnknownChunks {
		if chunk.BeforeData != beforeData {
			continue
		}

		err := e.writeRawChunk(chunk)
		if err != nil {
			return err
		}
	}

	return nil
}

// writePreDataChunks writes the unknown chunks that precede the data chunk, once.
func (e *Encoder) writePreDataChunks() error {
	if e.wroteUnknownPre {
		return nil
	}

	err := e.writeUnknownChunks(true)
	if err != nil {
		return fmt.Errorf("failed to write pre-data unknown chunks: %w", err)
	}

	e.wroteUnknownPre = true

	return nil
}

// writePostDataChunks ends the data chunk and writes the unknown chunks that
// follow it, once.
func (e *Encoder) writePostDataChunks() error {
	if e.wroteUnknownPost {
		return nil
	}

	err := e.finishDataChunk()
	if err != nil {
		return err
	}

	err = e.writeUnknownChunks(false)
	if err != nil {
		return fmt.Errorf("failed to write post-data unknown chunks: %w", err)
	}

	e.wroteUnknownPost = true

	return nil
}

// Close flushes the content to disk, make sure the headers are up to date
// Note that the underlying writer is NOT being closed.
func (e *Encoder) Close() error {
	if e == nil || e.w == nil {
		return nil
	}

	err := e.writePendingChunks()
	if err != nil {
		return err
	}

	err = e.patchSizes()
	if err != nil {
		return err
	}

	if f, ok := e.w.(*os.File); ok {
		err := f.Sync()
		if err != nil {
			return fmt.Errorf("failed to sync file: %w", err)
		}
	}

	return nil
}

// writePendingChunks writes everything that is still missing from the file.
func (e *Encoder) writePendingChunks() error {
	if !e.wroteHeader && (e.Metadata != nil || len(e.UnknownChunks) > 0) {
		err := e.writeHeader()
		if err != nil {
			return err
		}
	}

	err := e.writePreDataChunks()
	if err != nil {
		return err
	}

	err = e.writePostDataChunks()
	if err != nil {
		return err
	}

	// inject metadata at the end to not trip implementation not supporting
	// metadata chunks
	err = e.writeMetadata()
	if err != nil {
		return fmt.Errorf("failed to write metadata - %w", err)
	}

	return nil
}

// patchSizes fills in the RIFF and data chunk sizes that were unknown while
// streaming, then returns to the end of the file.
func (e *Encoder) patchSizes() error {
	// go back and write total size in header
	_, err := e.w.Seek(4, 0)
	if err != nil {
		return fmt.Errorf("failed to seek to file size position: %w", err)
	}

	err = e.AddLE(uint32(e.WrittenBytes) - 8)
	if err != nil {
		return fmt.Errorf("%w when writing the total written bytes", err)
	}

	// rewrite the audio chunk length header
	if e.pcmChunkSizePos > 0 {
		_, err = e.w.Seek(int64(e.pcmChunkSizePos), 0)
		if err != nil {
			return fmt.Errorf("failed to seek to PCM chunk size position: %w", err)
		}

		err = e.AddLE(e.pcmChunkSize)
		if err != nil {
			return fmt.Errorf("%w when writing wav data chunk size header", err)
		}
	}

	// jump back to the end of the file.
	_, err = e.w.Seek(0, 2)
	if err != nil {
		return fmt.Errorf("failed to seek to end of file: %w", err)
	}

	return nil
}

func (e *Encoder) finishDataChunk() error {
	if !e.pcmChunkStarted {
		return nil
	}

	// The data chunk size excludes its alignment byte and any chunks that
	// follow. Count serialized samples rather than frames: WriteFrame can
	// write a single sample of a multichannel stream.
	e.pcmChunkSize = uint32(e.WrittenBytes - e.pcmChunkSizePos - 4)
	if e.pcmChunkSize%2 == 1 {
		if err := e.AddLE(uint8(0)); err != nil {
			return fmt.Errorf("failed to write data chunk padding: %w", err)
		}
	}

	return nil
}
