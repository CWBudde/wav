// This command line tool helps the user tag wav files by injecting metadata in
// the file in a safe way.
// All files are copied and stored in the wavtagger folder by the original files.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/cwbudde/wav"
	"github.com/go-audio/audio"
)

//nolint:gochecknoglobals // command-line flags.
var (
	flagFileToTag   = flag.String("file", "", "Path to the wave file to tag")
	flagDirToTag    = flag.String("dir", "", "Directory containing all the wav files to tag")
	flagTitleRegexp = flag.String(
		"regexp",
		"",
		"submatch regexp to use to set the title dynamically by extracting it from the "+
			"filename (ignoring the extension), example: 'my_files_\\d\\d_(.*)'",
	)
	//
	flagTitle     = flag.String("title", "", "File's title")
	flagArtist    = flag.String("artist", "", "File's artist")
	flagComments  = flag.String("comments", "", "File's comments")
	flagCopyright = flag.String("copyright", "", "File's copyright")
	flagGenre     = flag.String("genre", "", "File's genre")
	// The other supported metadata types have no flag yet.
)

func main() {
	flag.Parse()

	if *flagFileToTag == "" && *flagDirToTag == "" {
		fmt.Fprintln(os.Stdout, "You need to pass -file or -dir to indicate what file or folder content to tag.")
		os.Exit(1)
	}

	if *flagFileToTag != "" {
		err := tagFile(*flagFileToTag)
		if err != nil {
			fmt.Fprintf(os.Stdout, "Something went wrong when tagging %s - error: %v\n", *flagFileToTag, err)
			os.Exit(1)
		}
	}

	if *flagDirToTag != "" {
		var filePath string

		fileInfos, _ := os.ReadDir(*flagDirToTag)
		for _, fi := range fileInfos {
			if strings.HasPrefix(
				strings.ToLower(filepath.Ext(fi.Name())),
				".wav") {
				filePath = filepath.Join(*flagDirToTag, fi.Name())

				err := tagFile(filePath)
				if err != nil {
					fmt.Fprintf(os.Stdout, "Something went wrong tagging %s - %v\n", filePath, err)
				}
			}
		}
	}
}

func tagFile(path string) error {
	decoder, buf, err := readFile(path)
	if err != nil {
		return err
	}

	outputDir := filepath.Join(filepath.Dir(path), "wavtagger")

	outPath := filepath.Join(outputDir, filepath.Base(path))

	err = os.MkdirAll(outputDir, os.ModePerm)
	if err != nil {
		return fmt.Errorf("failed to create output directory %s: %w", outputDir, err)
	}

	out, err := os.Create(outPath)
	if err != nil {
		return fmt.Errorf("couldn't create %s %w", outPath, err)
	}

	defer func() {
		cerr := out.Close()
		if cerr != nil && err == nil {
			err = fmt.Errorf("failed to close output file: %w", cerr)
		}
	}()

	encoder := wav.NewEncoder(out,
		buf.Format.SampleRate,
		int(decoder.BitDepth),
		buf.Format.NumChannels,
		int(decoder.WavAudioFormat))

	err = encoder.Write(buf)
	if err != nil {
		return fmt.Errorf("failed to write audio buffer - %w", err)
	}

	encoder.Metadata = metadataFromFlags(path)

	err = encoder.Close()
	if err != nil {
		return fmt.Errorf("failed to close %s - %w", outPath, err)
	}

	fmt.Fprintln(os.Stdout, "Tagged file available at", outPath)

	return nil
}

func readFile(path string) (*wav.Decoder, *audio.Float32Buffer, error) {
	in, err := os.Open(path)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to open %s - %w", path, err)
	}

	decoder := wav.NewDecoder(in)

	buf, err := decoder.FullPCMBuffer()
	if err != nil {
		return nil, nil, fmt.Errorf("couldn't read buffer %s %w", path, err)
	}

	err = in.Close()
	if err != nil {
		return nil, nil, fmt.Errorf("failed to close input file %s: %w", path, err)
	}

	return decoder, buf, nil
}

func metadataFromFlags(path string) *wav.Metadata {
	metadata := &wav.Metadata{
		Artist:    *flagArtist,
		Comments:  *flagComments,
		Copyright: *flagCopyright,
		Genre:     *flagGenre,
	}

	if *flagTitleRegexp != "" {
		filename := filepath.Base(path)
		filename = filename[:len(filename)-len(filepath.Ext(path))]
		re := regexp.MustCompile(*flagTitleRegexp)

		matches := re.FindStringSubmatch(filename)
		if len(matches) > 0 {
			metadata.Title = matches[1]
		} else {
			fmt.Fprintf(os.Stdout, "No matches for title regexp %s in %s\n", *flagTitleRegexp, filename)
		}
	}

	if *flagTitle != "" {
		metadata.Title = *flagTitle
	}

	return metadata
}
