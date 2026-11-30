package yttext

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const defaultLineLength = 80

// Format identifies an output format for a transcript.
type Format string

const (
	FormatText     Format = "text"
	FormatJSON     Format = "json"
	FormatSRT      Format = "srt"
	FormatReadable Format = "readable"
)

// ReadableOptions controls readable paragraph formatting.
type ReadableOptions struct {
	// MaxLineLength is the target width in Unicode code points. Words stay intact.
	MaxLineLength int
	// GroupByParagraph determines if text should be merged into paragraphs.
	// When false, each segment is wrapped separately and separated by a newline.
	GroupByParagraph bool
}

// Text formats the transcript as timestamped plain text.
func (t Transcript) Text() string {
	var sb strings.Builder
	for _, segment := range t {
		timestamp := formatTime(segment.StartTime)
		sb.WriteString(fmt.Sprintf("[%s] %s\n", timestamp, segment.Text))
	}
	return sb.String()
}

// Readable formats the transcript as reader-friendly paragraphs.
func (t Transcript) Readable() string {
	return t.ReadableWithOptions(ReadableOptions{
		MaxLineLength:    defaultLineLength,
		GroupByParagraph: true,
	})
}

// ReadableWithOptions formats the transcript as reader-friendly paragraphs.
func (t Transcript) ReadableWithOptions(options ReadableOptions) string {
	if options.MaxLineLength <= 0 {
		options.MaxLineLength = defaultLineLength
	}

	var sb strings.Builder
	var previous string
	width := 0
	for _, segment := range t {
		caption := strings.TrimSpace(segment.Text)
		if caption == "" {
			continue
		}
		if previous != "" && (!options.GroupByParagraph || shouldStartNewParagraph(previous, caption)) {
			sb.WriteByte('\n')
			if options.GroupByParagraph {
				sb.WriteByte('\n')
			}
			width = 0
		}
		for _, word := range strings.Fields(caption) {
			wordWidth := utf8.RuneCountInString(word)
			if width > 0 {
				if width+1+wordWidth > options.MaxLineLength {
					sb.WriteByte('\n')
					width = 0
				} else {
					sb.WriteByte(' ')
					width++
				}
			}
			sb.WriteString(word)
			width += wordWidth
		}
		previous = caption
	}

	return sb.String()
}

// JSON formats the transcript as pretty-printed JSON.
func (t Transcript) JSON() (string, error) {
	return t.JSONIndent("", "  ")
}

// CompactJSON formats the transcript as compact JSON.
func (t Transcript) CompactJSON() (string, error) {
	jsonData, err := json.Marshal(t)
	if err != nil {
		return "", fmt.Errorf("failed to format JSON: %w", err)
	}
	return string(jsonData), nil
}

// JSONIndent formats the transcript as indented JSON.
func (t Transcript) JSONIndent(prefix string, indent string) (string, error) {
	jsonData, err := json.MarshalIndent(t, prefix, indent)
	if err != nil {
		return "", fmt.Errorf("failed to format JSON: %w", err)
	}
	return string(jsonData), nil
}

// SRT formats the transcript as SubRip Text. A cue with zero duration ends at
// the next cue's start, or after two seconds if that boundary is unavailable.
func (t Transcript) SRT() string {
	var sb strings.Builder
	for i, segment := range t {
		startTime := segment.StartTime
		endTime := startTime + segment.Duration
		if segment.Duration == 0 {
			endTime = startTime + 2
			if i+1 < len(t) && math.Round(t[i+1].StartTime*1000) > math.Round(startTime*1000) {
				endTime = t[i+1].StartTime
			}
		}

		startFormatted := formatSRTTime(startTime)
		endFormatted := formatSRTTime(endTime)

		sb.WriteString(fmt.Sprintf("%d\n", i+1))
		sb.WriteString(fmt.Sprintf("%s --> %s\n", startFormatted, endFormatted))
		sb.WriteString(fmt.Sprintf("%s\n\n", segment.Text))
	}
	return sb.String()
}

// Format formats the transcript using one of the built-in formats.
func (t Transcript) Format(format Format) (string, error) {
	switch Format(strings.ToLower(string(format))) {
	case FormatText:
		return t.Text(), nil
	case FormatJSON:
		return t.JSON()
	case FormatSRT:
		return t.SRT(), nil
	case FormatReadable:
		return t.Readable(), nil
	default:
		return "", fmt.Errorf("unknown format type: %s", format)
	}
}

// formatTime formats time in MM:SS or HH:MM:SS format.
func formatTime(seconds float64) string {
	duration := time.Duration(seconds * float64(time.Second))
	h := int(duration.Hours())
	m := int(duration.Minutes()) % 60
	s := int(duration.Seconds()) % 60

	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

// formatSRTTime formats time in SRT format (HH:MM:SS,mmm).
func formatSRTTime(seconds float64) string {
	totalMs := int(math.Round(seconds * 1000))
	h := totalMs / (60 * 60 * 1000)
	m := (totalMs / (60 * 1000)) % 60
	s := (totalMs / 1000) % 60
	ms := totalMs % 1000

	return fmt.Sprintf("%02d:%02d:%02d,%03d", h, m, s, ms)
}

func shouldStartNewParagraph(prevText, currText string) bool {
	endsWithPunctuation := strings.HasSuffix(prevText, ".") ||
		strings.HasSuffix(prevText, "!") ||
		strings.HasSuffix(prevText, "?")

	first, _ := utf8.DecodeRuneInString(currText)
	startsWithCapital := unicode.IsUpper(first)
	containsNotation := strings.Contains(prevText, "[") || strings.Contains(currText, "[")

	return (endsWithPunctuation && startsWithCapital) || containsNotation
}
