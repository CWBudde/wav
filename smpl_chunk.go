package wav

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/go-audio/riff"
)

// smpl chunk is documented here:
// https://sites.google.com/site/musicgapi/technical-documents/wav-file-format#smpl

var (
	errSmplNilChunk             = errors.New("can't decode a nil chunk")
	errSmplNilDecoder           = errors.New("nil decoder")
	errSmplManufacturerReadFail = errors.New("failed to read the smpl Manufacturer")
	errSmplProductReadFail      = errors.New("failed to read the smpl Product")
	errSmplCuePointIDReadFail   = errors.New("failed to read the sample loop cue point id")
)

// DecodeSamplerChunk decodes a smpl chunk and put the data in Decoder.Metadata.SamplerInfo.
func DecodeSamplerChunk(dec *Decoder, chunk *riff.Chunk) error {
	if chunk == nil {
		return errSmplNilChunk
	}

	if dec == nil {
		return errSmplNilDecoder
	}

	if chunk.ID != CIDSmpl {
		chunk.Drain()

		return nil
	}

	// read the entire chunk in memory
	buf := make([]byte, chunk.Size)

	size, err := io.ReadFull(chunk, buf)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return fmt.Errorf("failed to read the smpl chunk - %w", err)
	}

	if dec.Metadata == nil {
		dec.Metadata = &Metadata{}
	}

	dec.Metadata.SamplerInfo = &SamplerInfo{}

	err = decodeSamplerInfo(bytes.NewReader(buf[:size]), dec.Metadata.SamplerInfo)
	if err != nil {
		return err
	}

	chunk.Drain()

	return nil
}

func decodeSamplerInfo(reader *bytes.Reader, info *SamplerInfo) error {
	scratch := make([]byte, 4)

	_, err := reader.Read(scratch)
	if err != nil {
		return errSmplManufacturerReadFail
	}

	copy(info.Manufacturer[:], scratch)

	_, err = reader.Read(scratch)
	if err != nil {
		return errSmplProductReadFail
	}

	copy(info.Product[:], scratch)

	var samplerDataSize uint32

	err = readSmplFields(reader, []smplField{
		{"sample period", &info.SamplePeriod},
		{"MIDI unity note", &info.MIDIUnityNote},
		{"MIDI pitch fraction", &info.MIDIPitchFraction},
		{"SMPTE format", &info.SMPTEFormat},
		{"SMPTE offset", &info.SMPTEOffset},
		{"number of sample loops", &info.NumSampleLoops},
		{"remaining sampler data", &samplerDataSize},
	})
	if err != nil {
		return err
	}

	if info.NumSampleLoops == 0 {
		return nil
	}

	info.Loops = []*SampleLoop{}

	for range info.NumSampleLoops {
		loop, err := decodeSampleLoop(reader)
		if err != nil {
			return err
		}

		info.Loops = append(info.Loops, loop)
	}

	return nil
}

func decodeSampleLoop(reader *bytes.Reader) (*SampleLoop, error) {
	loop := &SampleLoop{}

	_, err := reader.Read(loop.CuePointID[:])
	if err != nil {
		return nil, errSmplCuePointIDReadFail
	}

	err = readSmplFields(reader, []smplField{
		{"sample loop type", &loop.Type},
		{"sample loop start", &loop.Start},
		{"sample loop end", &loop.End},
		{"sample loop fraction", &loop.Fraction},
		{"sample loop play count", &loop.PlayCount},
	})
	if err != nil {
		return nil, err
	}

	return loop, nil
}

type smplField struct {
	name string
	dst  any
}

func readSmplFields(reader io.Reader, fields []smplField) error {
	for _, field := range fields {
		err := binary.Read(reader, binary.LittleEndian, field.dst)
		if err != nil {
			return fmt.Errorf("failed to read %s: %w", field.name, err)
		}
	}

	return nil
}
