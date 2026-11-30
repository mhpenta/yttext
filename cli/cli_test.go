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

type fixtureTransport struct{}

func (fixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	var body string
	switch r.URL.Path {
	case "/watch":
		body = `{"INNERTUBE_API_KEY":"test"}`
	case "/youtubei/v1/player":
		body = `{"captions":{"playerCaptionsTracklistRenderer":{"captionTracks":[{"languageCode":"en","baseUrl":"https://www.youtube.com/api/timedtext"}]}}}`
	case "/api/timedtext":
		body = `<transcript><text start="0">hello</text></transcript>`
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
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
