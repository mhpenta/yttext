package cli

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/mhpenta/yttext"
	"github.com/mhpenta/yttext/formatters"
	"github.com/mhpenta/yttext/internal/videoid"

	"github.com/atotto/clipboard"
)

// CLI represents the command-line interface
type CLI struct {
	// Deprecated: Debug is retained for compatibility and has no effect.
	Debug bool
	// Deprecated: LogRequest is retained for compatibility and has no effect.
	LogRequest   bool
	LanguageCode string
	FormatType   string
	Readable     bool
	TrimOverlaps bool
	Copy         bool
	VideoURL     string
}

// NewCLI creates a new CLI instance with parsed command-line arguments
func NewCLI() *CLI {
	cli := &CLI{}
	flags := flag.NewFlagSet(os.Args[0], flag.ExitOnError)
	flags.BoolVar(&cli.Debug, "debug", false, "[Deprecated] No longer has any effect")
	flags.BoolVar(&cli.LogRequest, "log-request", false, "[Deprecated] No longer has any effect")
	flags.StringVar(&cli.LanguageCode, "lang", "en", "Language code for transcript (e.g., 'en', 'es', 'fr')")
	flags.StringVar(&cli.FormatType, "format", "text", "Output format (text, json, srt, readable)")
	flags.BoolVar(&cli.Readable, "readable", false, "Use readable format (same as --format=readable)")
	flags.BoolVar(&cli.TrimOverlaps, "trim-overlaps", false, "End overlapping SRT cues at the next later start time")
	flags.BoolVar(&cli.Copy, "copy", false, "Copy output to clipboard in addition to stdout")

	flags.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s [options] \"youtube_url_or_video_id\"\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "Get transcript from YouTube video and print it to stdout\n\n")
		fmt.Fprintf(os.Stderr, "Options:\n")
		flags.PrintDefaults()
		fmt.Fprintf(os.Stderr, "\nNote: Remember to put quotes around YouTube URLs to avoid shell interpretation issues\n")
	}

	video, err := parseVideoArg(flags, os.Args[1:])
	if err != nil {
		flags.Usage()
		os.Exit(1)
	}
	cli.VideoURL = video
	return cli
}

func parseVideoArg(flags *flag.FlagSet, args []string) (string, error) {
	// A bare ID can start with hyphens. Parse the preceding
	// options normally, including options with values and an explicit "--".
	var dashID string
	if n := len(args); n > 0 {
		last := args[n-1]
		name, hasDash := strings.CutPrefix(last, "-")
		if hasDash && videoid.Valid(last) && flags.Lookup(strings.TrimPrefix(name, "-")) == nil {
			dashID, args = last, args[:n-1]
		}
	}
	if err := flags.Parse(args); err != nil {
		return "", err
	}
	if dashID != "" && flags.NArg() == 0 {
		return dashID, nil
	}
	if dashID == "" && flags.NArg() == 1 {
		return flags.Arg(0), nil
	}
	return "", fmt.Errorf("expected one video URL or ID")
}

// Run executes the CLI application
func (c *CLI) Run() int {
	name := c.FormatType
	if c.Readable {
		name = "readable"
	}
	formatter, err := formatters.NewFormatter(name)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}
	if c.TrimOverlaps {
		srt, ok := formatter.(*formatters.SRTFormatter)
		if !ok {
			fmt.Fprintln(os.Stderr, "Error: -trim-overlaps requires -format srt")
			return 1
		}
		srt.TrimOverlaps = true
	}

	ytAPI := yttext.New()

	transcript, err := ytAPI.GetTranscriptByURL(c.VideoURL, c.LanguageCode)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)

		fmt.Fprintf(os.Stderr, "\nPossible solutions:\n")
		fmt.Fprintf(os.Stderr, "1. Make sure the video exists and is publicly accessible\n")
		fmt.Fprintf(os.Stderr, "2. Verify that the video has captions/transcripts available\n")
		fmt.Fprintf(os.Stderr, "3. Try a different video to confirm the tool is working\n")

		return 1
	}

	if len(transcript) == 0 {
		fmt.Fprintf(os.Stderr, "Error: No transcript content found\n")
		return 1
	}

	output, err := formatter.Format(transcript)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}

	if c.Copy {
		if err := clipboard.WriteAll(output); err != nil {
			fmt.Fprintf(os.Stderr, "Warning: Failed to copy to clipboard: %v\n", err)
		} else {
			fmt.Fprintf(os.Stderr, "Copied to clipboard!\n")
		}
	}

	if _, err := os.Stdout.WriteString(output); err != nil {
		fmt.Fprintf(os.Stderr, "Error writing transcript to stdout: %v\n", err)
		return 1
	}
	return 0
}
