package formatters

import (
	"testing"

	"github.com/mhpenta/yttext"
)

func TestNewFormatterMatchesTranscriptFormat(t *testing.T) {
	transcript := yttext.Transcript{{Text: "hello", Duration: 2}}
	for _, name := range []string{"TeXt", "JSON", "SrT", "READABLE", "unsupported"} {
		want, wantErr := transcript.Format(yttext.Format(name))
		formatter, err := NewFormatter(name)
		if wantErr != nil {
			if err == nil || err.Error() != wantErr.Error() {
				t.Errorf("%q: got %v, want %v", name, err, wantErr)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if got, err := formatter.Format(transcript); err != nil || got != want {
			t.Errorf("%q: got %q, %v, want %q", name, got, err, want)
		}
	}
}

func TestReadableFormatterParagraphOption(t *testing.T) {
	transcript := yttext.Transcript{{Text: "Hello"}, {Text: "world."}}
	for _, tc := range []struct {
		group bool
		want  string
	}{
		{group: true, want: "Hello world."},
		{group: false, want: "Hello\nworld."},
	} {
		formatter := &ReadableFormatter{GroupByParagraph: tc.group}
		got, err := formatter.Format(transcript)
		if err != nil || got != tc.want {
			t.Errorf("group=%v: got %q, %v; want %q", tc.group, got, err, tc.want)
		}
	}
}
