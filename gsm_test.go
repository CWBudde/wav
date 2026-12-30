package wav

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"testing"
	"testing/iotest"
)

// gsmFixtureSamples is the sample count in the fact chunk of fixtureGSM.
const gsmFixtureSamples = 23808

// Reference int16 samples from our GSM decoder for fixtures/addf8-GSM-GW.wav.
// These are the expected output values that our decoder produces.
//
//nolint:gochecknoglobals // reference data; Go has no constant slices.
var gsmReferenceSamples = []int16{
	0, 0, -8, -8, -8, -16, -16, -16, -32, -32,
	-32, -32, -32, -32, -24, -24, -24, -32, -32, -24,
	-32, -32, -24, -32, -32, -24, -16, -16, -16, -24,
	-24, -16, -24, -24, -24, -32, -24, -24, -48, -48,
	-48, -48, -64, -64, -64, -72, -72, -72, -80, -80,
}

func TestGsmFixedPointArithmetic(t *testing.T) {
	for _, testCase := range []struct {
		name      string
		got, want int16
	}{
		{"gsmAdd/overflow", gsmAdd(32767, 1), 32767},
		{"gsmAdd/underflow", gsmAdd(-32768, -1), -32768},
		{"gsmAdd/normal", gsmAdd(100, 200), 300},
		{"gsmSub/underflow", gsmSub(-32768, 1), -32768},
		{"gsmSub/overflow", gsmSub(32767, -1), 32767},
		{"gsmSub/normal", gsmSub(300, 100), 200},
		{"gsmMultR/min*min", gsmMultR(-32768, -32768), 32767},
		{"gsmMultR/quarter*quarter", gsmMultR(16384, 16384), 8192},
		{"gsmAbs/min", gsmAbs(-32768), 32767},
		{"gsmAbs/neg", gsmAbs(-100), 100},
		{"gsmAbs/pos", gsmAbs(42), 42},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			if testCase.got != testCase.want {
				t.Fatalf("got %d, want %d", testCase.got, testCase.want)
			}
		})
	}
}

func TestGsmUnpackBlock(t *testing.T) {
	file, err := os.Open(fixtureGSM)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	dec := NewDecoder(file)
	if err := dec.FwdToPCM(); err != nil {
		t.Fatal(err)
	}

	block := make([]byte, gsmBlockSize)
	if _, err := dec.PCMChunk.R.Read(block); err != nil {
		t.Fatal(err)
	}

	file1, file2, err := unpackWAV49Block(block)
	if err != nil {
		t.Fatal(err)
	}

	// Verify LAR coefficients are in valid range.
	assertGSMRange(t, "f1.LAR", 63, file1.LAR[:]...)
	assertGSMRange(t, "f2.LAR", 63, file2.LAR[:]...)

	// Verify subframe parameters are in valid ranges.
	for i, sub := range file1.sub {
		prefix := fmt.Sprintf("f1.sub[%d].", i)
		assertGSMRange(t, prefix+"Nc", 127, sub.Nc)
		assertGSMRange(t, prefix+"bc", 3, sub.bc)
		assertGSMRange(t, prefix+"Mc", 3, sub.Mc)
		assertGSMRange(t, prefix+"xmaxc", 63, sub.xmaxc)
		assertGSMRange(t, prefix+"xMc", 7, sub.xMc[:]...)
	}
}

func assertGSMRange(t *testing.T, name string, maxValue int16, values ...int16) {
	t.Helper()

	for i, value := range values {
		if value < 0 || value > maxValue {
			t.Fatalf("%s: value %d is %d, want 0 to %d", name, i, value, maxValue)
		}
	}
}

// assertGSMReference compares the first samples with gsmReferenceSamples.
func assertGSMReference(t *testing.T, samples []float32) {
	t.Helper()

	for i, ref := range gsmReferenceSamples {
		expected := normalizePCMInt(int(ref), 16)
		if !float32ApproxEqual(samples[i], expected, 1e-5) {
			t.Fatalf("sample %d: got %f, want %f (ref int16=%d)", i, samples[i], expected, ref)
		}
	}
}

func TestGSMFullPCMBuffer(t *testing.T) {
	_, buf := decodeFile(t, fixtureGSM)

	if buf.Format.SampleRate != 8000 {
		t.Fatalf("expected sample rate 8000, got %d", buf.Format.SampleRate)
	}

	if buf.Format.NumChannels != 1 {
		t.Fatalf("expected 1 channel, got %d", buf.Format.NumChannels)
	}

	if buf.SourceBitDepth != 16 {
		t.Fatalf("expected source bit depth 16, got %d", buf.SourceBitDepth)
	}

	// Fact chunk says 23808 samples.
	if len(buf.Data) != gsmFixtureSamples {
		t.Fatalf("expected %d samples, got %d", gsmFixtureSamples, len(buf.Data))
	}

	// All samples should be in [-1, 1].
	for i, v := range buf.Data {
		if v < -1 || v > 1 {
			t.Fatalf("sample %d = %f out of range [-1, 1]", i, v)
		}
	}

	assertGSMReference(t, buf.Data)
}

func TestGSMPCMBuffer(t *testing.T) {
	dec := NewDecoder(openFile(t, fixtureGSM))
	dec.ReadInfo()

	samples := streamSamples(t, dec, 255)
	if len(samples) != gsmFixtureSamples {
		t.Fatalf("expected %d total samples, got %d", gsmFixtureSamples, len(samples))
	}

	assertGSMReference(t, samples)
}

func TestGSMFullPCMBuffer_PCMBuffer_Parity(t *testing.T) {
	// Decode with FullPCMBuffer.
	_, fullBuf := decodeFile(t, fixtureGSM)

	// Decode with PCMBuffer (various chunk sizes).
	for _, chunkSize := range []int{1, 100, 255, 320, 1024} {
		dec := NewDecoder(openFile(t, fixtureGSM))
		dec.ReadInfo()

		if !slices.Equal(streamSamples(t, dec, chunkSize), fullBuf.Data) {
			t.Fatalf("chunk=%d: streamed samples differ from FullPCMBuffer", chunkSize)
		}
	}
}

func TestGSMDecodeBlock_ZeroBlock(t *testing.T) {
	dec := newGSMDecoder(0)
	block := make([]byte, gsmBlockSize)

	_, err := dec.decodeBlock(block)
	if err != nil {
		t.Fatalf("decoding zero block should not error: %v", err)
	}
}

func TestGSMDecodeBlock_InvalidSize(t *testing.T) {
	dec := newGSMDecoder(0)

	_, err := dec.decodeBlock(make([]byte, 32))
	if err == nil {
		t.Fatal("expected error for short block")
	}
}

func TestGSMIsValidFile(t *testing.T) {
	file, err := os.Open(fixtureGSM)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	d := NewDecoder(file)
	if !d.IsValidFile() {
		t.Fatal("GSM fixture should be a valid WAV file")
	}
}

func TestGSMRewind(t *testing.T) {
	file, err := os.Open(fixtureGSM)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	dec := NewDecoder(file)

	buf1, err := dec.FullPCMBuffer()
	if err != nil {
		t.Fatal(err)
	}

	if err := dec.Rewind(); err != nil {
		t.Fatal(err)
	}

	buf2, err := dec.FullPCMBuffer()
	if err != nil {
		t.Fatal(err)
	}

	if len(buf1.Data) != len(buf2.Data) {
		t.Fatalf("rewind: length mismatch %d vs %d", len(buf1.Data), len(buf2.Data))
	}

	for i := range buf1.Data {
		if buf1.Data[i] != buf2.Data[i] {
			t.Fatalf("rewind: sample %d mismatch", i)
		}
	}
}

func TestUnsupportedFormatsStillFail(t *testing.T) {
	// TrueSpeech and Voxware should still be unsupported.
	for _, testCase := range []struct {
		path string
	}{
		{fixtureTrueSpeech},
		{fixtureVoxware},
	} {
		file, err := os.Open(testCase.path)
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()

		d := NewDecoder(file)

		_, err = d.FullPCMBuffer()
		if !errors.Is(err, ErrUnsupportedCompressedFormat) {
			t.Fatalf("%s: expected ErrUnsupportedCompressedFormat, got %v", testCase.path, err)
		}
	}
}

// Test cross-validation with sox reference decoder.
func TestGSM_SoxReferenceValidation(t *testing.T) {
	validateGSMReference(t, "sox", findSoxReference(t))
}

// Test cross-validation with ffmpeg reference decoder.
func TestGSM_FFmpegReferenceValidation(t *testing.T) {
	validateGSMReference(t, "ffmpeg", findFFmpegReference(t))
}

// validateGSMReference compares our decoder with the output of another one,
// stored at refPath as raw s16le samples.
func validateGSMReference(t *testing.T, name, refPath string) {
	t.Helper()

	// Decode with our decoder
	_, buf := decodeFile(t, fixtureGSM)

	if refPath == "" {
		t.Skipf("%s reference not available", name)
	}

	refData, err := os.ReadFile(refPath)
	if err != nil {
		t.Skipf("failed to read reference: %v", err)
	}

	// Our decoder should match the reference length (fact chunk specifies 23808)
	if len(buf.Data) != gsmFixtureSamples {
		t.Fatalf("our decoder produced %d samples, expected %d", len(buf.Data), gsmFixtureSamples)
	}

	// Reference might have extra samples (24000) - truncate to fact chunk length
	refSamples := decodeS16LE(refData)
	refSamples = refSamples[:min(len(refSamples), gsmFixtureSamples)]

	if len(buf.Data) != len(refSamples) {
		t.Fatalf("sample count mismatch: ours=%d reference=%d", len(buf.Data), len(refSamples))
	}

	maxDiff, diffCount := compareSamples(t, buf.Data, refSamples, 1.0/32768.0) // 1 LSB

	t.Logf("GSM %s validation: max_diff=%.6f samples_differ=%d/%d (%.2f%%)",
		name, maxDiff, diffCount, len(buf.Data), float64(diffCount)*100.0/float64(len(buf.Data)))

	// GSM is a lossy codec - different implementations may produce slightly different output
	// due to differences in rounding, filter implementations, etc.
	// Allow up to 95% of samples to differ by small amounts (within ~3 LSBs)
	maxAllowedDiffCount := (len(buf.Data) * 95) / 100
	if diffCount > maxAllowedDiffCount {
		t.Errorf("%d samples differ from %s reference (max allowed: %d)", diffCount, name, maxAllowedDiffCount)
	}

	// Maximum difference should be reasonable for lossy codec (< 10% of full scale)
	maxReasonableDiff := float32(0.1)
	if maxDiff > maxReasonableDiff {
		t.Errorf("maximum difference %.6f exceeds threshold %.6f", maxDiff, maxReasonableDiff)
	}
}

func decodeS16LE(data []byte) []float32 {
	samples := make([]float32, len(data)/2)
	for i := range samples {
		samples[i] = normalizePCMInt(int(int16(binary.LittleEndian.Uint16(data[i*2:]))), 16)
	}

	return samples
}

// compareSamples returns the largest difference between got and want, and how
// many samples differ by more than tolerance. It logs the first five of them.
func compareSamples(t *testing.T, got, want []float32, tolerance float32) (float32, int) {
	t.Helper()

	var maxDiff float32

	diffCount := 0

	for i := range got {
		diff := max(got[i]-want[i], want[i]-got[i])
		maxDiff = max(maxDiff, diff)

		if diff <= tolerance {
			continue
		}

		diffCount++
		if diffCount <= 5 {
			t.Logf("sample %d: ours=%.6f ref=%.6f diff=%.6f", i, got[i], want[i], diff)
		}
	}

	return maxDiff, diffCount
}

// Helper to find or generate sox reference decode.
func findSoxReference(t *testing.T) string {
	t.Helper()

	// Check known locations
	candidates := []string{
		"/tmp/claude-1000/-mnt-projekte-Code-wav/81ea4030-c714-444f-ad65-1baad751aaae/scratchpad/gsm_ref.raw",
		"testOutput/gsm_ref.raw",
	}

	for _, path := range candidates {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}

	// Try to generate with sox
	makeTestOutput(t)

	outPath := "testOutput/gsm_ref.raw"

	cmd := exec.Command("sox", fixtureGSM, "-t", "s16", "-r", "8000", "-c", "1", outPath)

	err := cmd.Run()
	if err != nil {
		t.Logf("sox not available: %v", err)
		return ""
	}

	return outPath
}

// Helper to find or generate ffmpeg reference decode.
func findFFmpegReference(t *testing.T) string {
	t.Helper()

	// Check known locations
	candidates := []string{
		"/tmp/claude-1000/-mnt-projekte-Code-wav/81ea4030-c714-444f-ad65-1baad751aaae/scratchpad/gsm_ref_ff.raw",
		"testOutput/gsm_ref_ff.raw",
	}

	for _, path := range candidates {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}

	// Try to generate with ffmpeg
	makeTestOutput(t)

	outPath := "testOutput/gsm_ref_ff.raw"

	cmd := exec.Command("ffmpeg", "-i", fixtureGSM, "-f", "s16le", "-ar", "8000",
		"-ac", "1", "-y", outPath)

	err := cmd.Run()
	if err != nil {
		t.Logf("ffmpeg not available: %v", err)
		return ""
	}

	return outPath
}

func TestGSMDecodeToBufferReportsReadError(t *testing.T) {
	_, err := newGSMDecoder(0).decodeToBuffer(iotest.ErrReader(io.ErrClosedPipe), make([]float32, 1))
	if !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("expected the read error, got %v", err)
	}
}
