package agent

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/qcrg-test/yabloko/internal/moderation"
)

func TestAIJujuToolCallContent(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(
		`{"model":"test","messages":[{"role":"assistant","tool_calls":[]},{"role":"assistant","content":null,"tool_calls":[]},{"role":"assistant","content":"preserved","tool_calls":[]},{"role":"tool","content":"evidence"}]}`))
	transport := aijujuTransport{next: testRoundTrip(func(outbound *http.Request) (*http.Response, error) {
		defer outbound.Body.Close()
		wire, err := io.ReadAll(outbound.Body)
		if err != nil {
			t.Fatal(err)
		}
		want := `{"messages":[{"content":"","role":"assistant","tool_calls":[]},{"content":"","role":"assistant","tool_calls":[]},{"content":"preserved","role":"assistant","tool_calls":[]},{"content":"evidence","role":"tool"}],"model":"test"}`
		if string(wire) != want || outbound.ContentLength != int64(len(wire)) {
			t.Fatalf("unexpected normalized payload %s", wire)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
	})}
	if _, err := transport.RoundTrip(req); err != nil {
		t.Fatal(err)
	}
}

type testRoundTrip func(*http.Request) (*http.Response, error)

func (f testRoundTrip) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestLiveAIJujuModeration(t *testing.T) {
	if os.Getenv("AIJUJU_LIVE_MODEL") == "" {
		t.Skip("set AIJUJU_LIVE_MODEL to run the synthetic moderation probe")
	}
	reviewer := liveTextReviewer(t)
	result, err := reviewer.Review(t.Context(), moderation.ReviewInput{
		VersionID: 81, Title: "Уборка вымышленного сквера",
		Description: "Соберите мусор на дорожках вымышленного сквера и опишите результат.",
		Category:    "Экология", Points: 25, MaxPoints: 50, PolicyVersion: "test",
		Method: "report",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, finding := range result.Agents {
		if finding.Status != "COMPLETE" || len(finding.Events) == 0 || finding.Score == nil {
			t.Fatalf("missing real structured recommendation: %+v", finding)
		}
		t.Logf("%s recommendation=%s tools=%v", finding.Name, finding.Verdict, finding.Events)
	}
}
