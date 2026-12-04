package agent

import (
	"os"
	"testing"

	"github.com/qcrg-test/yabloko/internal/reportverify"
)

func liveTextReviewer(t *testing.T) *Reviewer {
	t.Helper()
	if model := os.Getenv("AIJUJU_LIVE_MODEL"); model != "" {
		reviewer, err := NewAIJuju(t.Context(), model, os.Getenv("AIJUJU_API_KEY"))
		if err != nil {
			t.Fatal(err)
		}
		return reviewer
	}
	base, model := os.Getenv("LLM_BASE_URL"), os.Getenv("LLM_MODEL")
	if base == "" || model == "" {
		t.Skip("set LLM_BASE_URL and LLM_MODEL for live report verification")
	}
	reviewer, err := New(t.Context(), base, model, os.Getenv("LLM_API_KEY"))
	if err != nil {
		t.Fatal(err)
	}
	return reviewer
}

func TestLiveReportWorkflow(t *testing.T) {
	reviewer := liveTextReviewer(t)
	snapshot := reportverify.Snapshot{
		ReportID: 117, Step: "report", AttachmentsValid: true,
		Requirements: map[string]string{"title": "Уборка в вымышленном сквере", "description": "Укажите цвет мешка с собранным мусором."},
		Settings: reportverify.Settings{Enabled: true, Mode: "recommend", Criteria: []reportverify.Criterion{
			{Kind: "exact_text", Text: "Указан цвет мешка", Value: "синий"},
		}},
		Body:      "Мы наполнили синий мешок бумажным мусором.",
		Objective: []reportverify.Check{{Criterion: 1, State: "pass", Evidence: "report"}},
	}
	result, err := reviewer.ReviewReport(t.Context(), snapshot)
	if err != nil {
		t.Logf("real execution: %+v", result)
		t.Fatal(err)
	}
	if len(result.Agents) != 2 {
		t.Fatalf("unexpected agents: %+v", result)
	}
	for _, finding := range result.Agents {
		if finding.Status != "COMPLETE" || len(finding.Calls) == 0 || !finding.Valid(1) {
			t.Fatalf("missing real structured recommendation: %+v", finding)
		}
		t.Logf("%s recommendation=%s score=%g findings=%v/%v summary=%q tools=%v duration_ms=%d",
			finding.Agent, finding.Recommendation, *finding.Score, finding.Fulfilled, finding.Unfulfilled, finding.Summary, finding.Calls, finding.DurationMS)
	}
	snapshot.Settings.Mode = "automatic"
	if !snapshot.Settings.Normalize() {
		t.Fatal("invalid fixture settings")
	}
	t.Logf("Go decision from live findings: %+v", reportverify.Decide(snapshot, result, reportverify.Policy{AllowApprove: true}))
}

func TestLiveReportPhotoMetadata(t *testing.T) {
	reviewer := liveTextReviewer(t)
	snapshot := reportverify.Snapshot{
		ReportID: 118, Step: "photo", RequiresVisual: true, AttachmentsValid: true,
		Requirements: map[string]string{"title": "Уборка в вымышленном сквере"},
		Settings: reportverify.Settings{Enabled: true, Mode: "automatic", ApproveThreshold: .9, RejectThreshold: .95,
			Criteria: []reportverify.Criterion{{Kind: "visual", Text: "Показан чистый сквер"}}},
		Attachments: []reportverify.Attachment{{ID: 1, Type: "image/png", Bytes: 163}},
		Objective:   []reportverify.Check{{Criterion: 1, State: "manual"}},
	}
	result, err := reviewer.ReviewReport(t.Context(), snapshot)
	if len(result.Agents) != 2 || len(result.Photos) != 1 || result.Photos[0].AnalysisStatus != "unavailable" ||
		result.Agents[1].Agent != "evidence" || len(result.Agents[1].Calls) != 0 {
		t.Fatalf("photo metadata substituted for image input: %+v, %v", result, err)
	}
	if decision := reportverify.Decide(snapshot, result, reportverify.Policy{AllowApprove: true}); decision.Outcome != "MANUAL" {
		t.Fatalf("visual evidence got an automatic outcome: %+v", decision)
	}
	t.Logf("metadata-only photo correctly remains %s", result.Photos[0].AnalysisStatus)
}
