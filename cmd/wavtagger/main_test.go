package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/cwbudde/wav"
)

func TestTagFileWritesMetadata(t *testing.T) {
	tmpDir := t.TempDir()
	inPath := filepath.Join(tmpDir, "sample_title.wav")

	data, err := os.ReadFile(filepath.Join("..", "..", "fixtures", "kick.wav"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	err = os.WriteFile(inPath, data, 0o644)
	if err != nil {
		t.Fatalf("write temp input: %v", err)
	}

	*flagArtist = "Test Artist"
	*flagTitleRegexp = "^sample_(.*)$"
	*flagTitle = ""
	*flagComments = "Comment"
	*flagCopyright = "Copyright"
	*flagGenre = "Genre"

	defer func() {
		*flagArtist = ""
		*flagTitleRegexp = ""
		*flagTitle = ""
		*flagComments = ""
		*flagCopyright = ""
		*flagGenre = ""
	}()

	err = tagFile(inPath)
	if err != nil {
		t.Fatalf("tagFile returned error: %v", err)
	}

	outPath := filepath.Join(tmpDir, "wavtagger", "sample_title.wav")

	outFile, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open tagged file: %v", err)
	}
	defer outFile.Close()

	dec := wav.NewDecoder(outFile)
	dec.ReadMetadata()

	err = dec.Err()
	if err != nil {
		t.Fatalf("decoder error: %v", err)
	}

	if dec.Metadata == nil {
		t.Fatalf("expected metadata to be present")
	}

	for _, field := range []struct{ name, got, want string }{
		{"artist", dec.Metadata.Artist, "Test Artist"},
		{"title", dec.Metadata.Title, "title"},
		{"comments", dec.Metadata.Comments, "Comment"},
		{"copyright", dec.Metadata.Copyright, "Copyright"},
		{"genre", dec.Metadata.Genre, "Genre"},
	} {
		if field.got != field.want {
			t.Fatalf("%s=%q, want %q", field.name, field.got, field.want)
		}
	}
}

func TestTagFileMissingInput(t *testing.T) {
	err := tagFile(filepath.Join(t.TempDir(), "missing.wav"))
	if err == nil {
		t.Fatalf("expected an error for missing input file")
	}
}

func TestTagFileWithDirectTitle(t *testing.T) {
	tmpDir := t.TempDir()
	inPath := filepath.Join(tmpDir, "test.wav")

	data, err := os.ReadFile(filepath.Join("..", "..", "fixtures", "kick.wav"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	err = os.WriteFile(inPath, data, 0o644)
	if err != nil {
		t.Fatalf("write temp input: %v", err)
	}

	*flagArtist = ""
	*flagTitleRegexp = ""
	*flagTitle = "Direct Title"
	*flagComments = ""
	*flagCopyright = ""
	*flagGenre = ""

	defer func() {
		*flagTitle = ""
	}()

	err = tagFile(inPath)
	if err != nil {
		t.Fatalf("tagFile returned error: %v", err)
	}

	outPath := filepath.Join(tmpDir, "wavtagger", "test.wav")

	outFile, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open tagged file: %v", err)
	}
	defer outFile.Close()

	dec := wav.NewDecoder(outFile)
	dec.ReadMetadata()

	err = dec.Err()
	if err != nil {
		t.Fatalf("decoder error: %v", err)
	}

	if dec.Metadata == nil {
		t.Fatalf("expected metadata to be present")
	}

	if dec.Metadata.Title != "Direct Title" {
		t.Fatalf("title=%q, want %q", dec.Metadata.Title, "Direct Title")
	}
}

func TestTagFileRegexpNoMatch(t *testing.T) {
	tmpDir := t.TempDir()
	inPath := filepath.Join(tmpDir, "nomatch.wav")

	data, err := os.ReadFile(filepath.Join("..", "..", "fixtures", "kick.wav"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	err = os.WriteFile(inPath, data, 0o644)
	if err != nil {
		t.Fatalf("write temp input: %v", err)
	}

	*flagArtist = ""
	*flagTitleRegexp = "^ZZZZZ_(.*)$"
	*flagTitle = ""
	*flagComments = ""
	*flagCopyright = ""
	*flagGenre = ""

	defer func() {
		*flagTitleRegexp = ""
	}()

	err = tagFile(inPath)
	if err != nil {
		t.Fatalf("tagFile returned error: %v", err)
	}

	outPath := filepath.Join(tmpDir, "wavtagger", "nomatch.wav")

	outFile, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open tagged file: %v", err)
	}
	defer outFile.Close()

	dec := wav.NewDecoder(outFile)
	if !dec.IsValidFile() {
		t.Fatal("output should be a valid wav file")
	}
}
