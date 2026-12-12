package cli

import (
	"flag"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestDashPrefixedVideoID(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-abcdefghij"}, "-abcdefghij"},
		{[]string{"-lang", "es", "--abcdefghi"}, "--abcdefghi"},
		{[]string{"---readable"}, "---readable"},
		{[]string{"--", "-abcdefghij"}, "-abcdefghij"},
		{[]string{"-lang", "--", "-abcdefghij"}, "-abcdefghij"},
		{[]string{"-lang", "en", "dQw4w9WgXcQ"}, "dQw4w9WgXcQ"},
		{[]string{"-lang", "-abcdefghij"}, ""},
		{[]string{"-unknown", "-abcdefghij"}, ""},
		{[]string{"dQw4w9WgXcQ", "-abcdefghij"}, ""},
	} {
		flags := flag.NewFlagSet("yttext", flag.ContinueOnError)
		flags.SetOutput(io.Discard)
		flags.String("lang", "en", "")
		flags.Bool("readable", false, "")
		got, err := parseVideoArg(flags, tc.args)
		if got != tc.want || (err != nil) != (tc.want == "") {
			t.Errorf("args %q: got %q, %v", tc.args, got, err)
		}
	}
}

func TestNewCLIIsolatesFlags(t *testing.T) {
	original := os.Args
	t.Cleanup(func() { os.Args = original })
	os.Args = []string{"yttext", "-format", "SRT", "-trim-overlaps", "dQw4w9WgXcQ"}
	first := NewCLI()
	os.Args = []string{"yttext", "-abcdefghij"}
	second := NewCLI()
	if !first.TrimOverlaps || first.FormatType != "SRT" || second.TrimOverlaps || second.FormatType != "text" || second.VideoURL != "-abcdefghij" {
		t.Fatalf("first = %+v, second = %+v", first, second)
	}
}

type fixtureTransport struct {
	onRequest func()
}

func (f fixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if f.onRequest != nil {
		f.onRequest()
	}
	var body string
	switch r.URL.Path {
	case "/watch":
		body = `{"INNERTUBE_API_KEY":"test"}`
	case "/youtubei/v1/player":
		body = `{"captions":{"playerCaptionsTracklistRenderer":{"captionTracks":[{"languageCode":"en","baseUrl":"https://www.youtube.com/api/timedtext"}]}}}`
	case "/api/timedtext":
		body = `<transcript><text start="0" dur="4">hello</text><text start="1">world</text></transcript>`
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestRunResolvesFormatBeforeFetching(t *testing.T) {
	for _, tc := range []struct {
		name       string
		app        CLI
		wantOutput string
	}{
		{"unknown", CLI{FormatType: "unsupported"}, ""},
		{"trim requires SRT", CLI{FormatType: "json", TrimOverlaps: true}, ""},
		{"readable override", CLI{FormatType: "unsupported", Readable: true}, "hello world"},
		{"trim SRT", CLI{FormatType: "SRT", TrimOverlaps: true}, "1\n00:00:00,000 --> 00:00:01,000\nhello\n\n2\n00:00:01,000 --> 00:00:03,000\nworld\n\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			output, err := os.CreateTemp(t.TempDir(), "stdout")
			if err != nil {
				t.Fatal(err)
			}
			defer output.Close()
			transport, stdout := http.DefaultTransport, os.Stdout
			t.Cleanup(func() { http.DefaultTransport, os.Stdout = transport, stdout })
			requests := 0
			http.DefaultTransport = fixtureTransport{onRequest: func() { requests++ }}
			os.Stdout = output
			tc.app.VideoURL = "dQw4w9WgXcQ"
			code := tc.app.Run()
			if tc.wantOutput == "" {
				if code == 0 || requests != 0 {
					t.Fatalf("invalid options returned %d and made %d requests", code, requests)
				}
				return
			}
			if got, err := os.ReadFile(output.Name()); err != nil || code != 0 || string(got) != tc.wantOutput {
				t.Fatalf("exit %d, stdout = %q, read error = %v", code, got, err)
			}
		})
	}
}

func TestRunReportsOutputFailure(t *testing.T) {
	readOnly, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer readOnly.Close()
	diagnostics, err := os.CreateTemp(t.TempDir(), "stderr")
	if err != nil {
		t.Fatal(err)
	}
	defer diagnostics.Close()
	transport, stdout, stderr := http.DefaultTransport, os.Stdout, os.Stderr
	t.Cleanup(func() { http.DefaultTransport, os.Stdout, os.Stderr = transport, stdout, stderr })
	http.DefaultTransport, os.Stdout, os.Stderr = fixtureTransport{}, readOnly, diagnostics

	app := CLI{VideoURL: "-abcdefghij", FormatType: "text"}
	if code := app.Run(); code == 0 {
		t.Fatal("Run returned success after a failed stdout write")
	}
	message, err := os.ReadFile(diagnostics.Name())
	if err != nil || !strings.Contains(string(message), "writing transcript to stdout") {
		t.Fatalf("stdout failure diagnostic = %q, read error = %v", message, err)
	}
}
