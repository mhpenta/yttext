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

// ParseFormat validates a format name and returns its canonical lowercase form.
func ParseFormat(name string) (Format, error) {
	format := Format(strings.ToLower(name))
	switch format {
	case FormatText, FormatJSON, FormatSRT, FormatReadable:
		return format, nil
	default:
		return "", fmt.Errorf("unknown format type: %s", name)
	}
}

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

// SRTOptions controls SubRip subtitle formatting.
type SRTOptions struct {
	// TrimOverlaps caps cues at the next strictly later start time.
	// Cues starting in the same millisecond remain simultaneous.
	TrimOverlaps bool
}

// SRT formats the transcript as SubRip Text, preserving overlapping cues.
// A cue with zero duration ends at the following cue's start if later,
// or after two seconds otherwise.
func (t Transcript) SRT() string {
	return t.SRTWithOptions(SRTOptions{})
}

// SRTWithOptions formats subtitles without changing the source segments.
func (t Transcript) SRTWithOptions(options SRTOptions) string {
	var sb strings.Builder
	var later []int
	if options.TrimOverlaps {
		later = t.nextLaterCues()
	}
	for i, segment := range t {
		start := milliseconds(segment.StartTime)
		end := milliseconds(segment.StartTime + segment.Duration)
		if segment.Duration == 0 {
			end = start + 2000
			if i+1 < len(t) {
				if next := milliseconds(t[i+1].StartTime); next > start {
					end = next
				}
			}
		} else if end <= start {
			end = start + 1
		}
		if options.TrimOverlaps && later[i] < len(t) {
			end = min(end, milliseconds(t[later[i]].StartTime))
		}

		fmt.Fprintf(&sb, "%d\n%s --> %s\n", i+1, formatSRTTime(start), formatSRTTime(end))
		// Blank lines delimit SubRip cues, so skip them within the text.
		text := strings.ReplaceAll(segment.Text, "\r", "\n")
		for text != "" {
			var line string
			line, text, _ = strings.Cut(text, "\n")
			if strings.TrimSpace(line) != "" {
				sb.WriteString(line)
				sb.WriteByte('\n')
			}
		}
		sb.WriteByte('\n')
	}
	return sb.String()
}

// nextLaterCues finds the first later start after each cue, or len(t).
// Walking backwards lets us skip entire runs of tied or out-of-order cues.
func (t Transcript) nextLaterCues() []int {
	next := make([]int, len(t))
	for i := len(t) - 1; i >= 0; i-- {
		start := milliseconds(t[i].StartTime)
		j := i + 1
		for j < len(t) && milliseconds(t[j].StartTime) <= start {
			j = next[j]
		}
		next[i] = j
	}
	return next
}

// Format formats the transcript using one of the built-in formats.
func (t Transcript) Format(format Format) (string, error) {
	format, err := ParseFormat(string(format))
	if err != nil {
		return "", err
	}
	switch format {
	case FormatJSON:
		return t.JSON()
	case FormatSRT:
		return t.SRT(), nil
	case FormatReadable:
		return t.Readable(), nil
	default:
		return t.Text(), nil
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

func milliseconds(seconds float64) int64 {
	return int64(math.Round(seconds * 1000))
}

// formatSRTTime formats time in SRT format (HH:MM:SS,mmm).
func formatSRTTime(totalMs int64) string {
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
