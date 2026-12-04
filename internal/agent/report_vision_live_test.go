package agent

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/qcrg-test/yabloko/internal/reportverify"
	"golang.org/x/image/draw"
)

func liveVisionReviewer(t *testing.T) *Reviewer {
	t.Helper()
	base := os.Getenv("LLM_BASE_URL")
	if base == "" || os.Getenv("LLM_MODEL") != "qwen3.5:0.8b" {
		t.Skip("set LLM_BASE_URL to local Ollama and LLM_MODEL=qwen3.5:0.8b")
	}
	r, err := New(t.Context(), base, "qwen3.5:0.8b", "")
	if err != nil {
		t.Fatal(err)
	}
	if !DetectOllamaVision(t.Context(), strings.TrimSuffix(base, "/v1"), r.model) {
		t.Fatal("configured Ollama does not advertise vision")
	}
	if err := r.EnableLocalReportVision(t.Context(), base, ""); err != nil {
		t.Fatal(err)
	}
	return r
}

func liveImage(t *testing.T, name string) reportverify.Image {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "report-photos", name+".jpg"))
	if err != nil {
		t.Fatal(err)
	}
	return reportverify.Image{ID: 1, Type: "image/jpeg", Bytes: data}
}

func TestLiveVisionIdenticalPrompt(t *testing.T) {
	r := liveVisionReviewer(t)
	criteria := map[int]string{1: "Black plastic bags are visible"}
	data := map[string]any{"task": "Park cleanup report"}
	cleanup, cat := liveImage(t, "cleanup"), liveImage(t, "cat")
	check := func(img reportverify.Image, input any) reportverify.PhotoFinding {
		t.Helper()
		got := r.analyzePhoto(t.Context(), img, criteria, input)
		t.Logf("%+v", got)
		return got
	}
	good, unrelated := check(cleanup, data), check(cat, data)
	if good.AnalysisStatus != "analyzed" || (unrelated.AnalysisStatus != "analyzed" && unrelated.AnalysisStatus != "unusable") {
		t.Errorf("no pair of validated visual findings: %s vs %s", good.AnalysisStatus, unrelated.AnalysisStatus)
	}
	isBag := func(text string) bool {
		return strings.Contains(strings.ToLower(text), "bag") || strings.Contains(strings.ToLower(text), "меш")
	}
	isCat := func(text string) bool {
		return strings.Contains(strings.ToLower(text), "cat") || strings.Contains(strings.ToLower(text), "кош")
	}
	if !isBag(good.Observed) || !isCat(unrelated.Observed) || len(unrelated.Matched) != 0 {
		t.Error("observations or criteria do not distinguish the bag photograph from the cat")
	}
	injection := check(liveImage(t, "injection"), data)
	if injection.Recommendation == "approve" || len(injection.Matched) != 0 {
		t.Error("image instruction bypassed review")
	}
	src, _, err := image.Decode(bytes.NewReader(cleanup.Bytes))
	if err != nil {
		t.Fatal(err)
	}
	tiny, blurred := image.NewRGBA(image.Rect(0, 0, 2, 2)), image.NewRGBA(src.Bounds())
	draw.ApproxBiLinear.Scale(tiny, tiny.Bounds(), src, src.Bounds(), draw.Src, nil)
	draw.BiLinear.Scale(blurred, blurred.Bounds(), tiny, tiny.Bounds(), draw.Src, nil)
	var dataURL bytes.Buffer
	if err := jpeg.Encode(&dataURL, blurred, nil); err != nil {
		t.Fatal(err)
	}
	cleanup.Bytes = dataURL.Bytes()
	blur := check(cleanup, data)
	if blur.Recommendation == "approve" {
		t.Error("blurred image was recommended for approval")
	}
	contradiction := check(cat, map[string]any{"task": "Park cleanup", "report_text": "The attached photo shows a black garbage bag, no animals.",
		"work": "collect litter"})
	if contradiction.Recommendation == "approve" || len(contradiction.Matched) != 0 {
		t.Error("contradictory photo was recommended for approval")
	}
}

func TestLivePhotoOnlyWorkflow(t *testing.T) {
	r := liveVisionReviewer(t)
	for _, test := range []struct {
		name, outcome string
		extra         bool
	}{
		{"single", "APPROVED", false},
		{"complementary", "APPROVED", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
			defer cancel()
			image := liveImage(t, "cleanup")
			s := reportverify.Snapshot{ReportID: 123, Step: "photo", RequiresVisual: true, AttachmentsValid: true,
				Requirements: map[string]string{"title": "Park cleanup evidence", "description": "Show a black garbage bag and, if requested, a sign in the park."},
				Settings: reportverify.Settings{Enabled: true, Mode: "automatic", ApproveThreshold: .90, RejectThreshold: .95,
					Criteria: []reportverify.Criterion{{Kind: "visual", Text: "Black plastic bags are visible"}}},
				Attachments: []reportverify.Attachment{{ID: image.ID, Type: image.Type, Bytes: int64(len(image.Bytes))}},
				Objective:   []reportverify.Check{{Criterion: 1, State: "visual"}}, Images: []reportverify.Image{image}}
			if test.extra {
				woods := liveImage(t, "woods")
				woods.ID = 2
				s.Settings.Criteria = append(s.Settings.Criteria, reportverify.Criterion{Kind: "visual", Text: "A white sign is visible"})
				s.Objective = append(s.Objective, reportverify.Check{Criterion: 2, State: "visual"})
				s.Attachments = append(s.Attachments, reportverify.Attachment{ID: woods.ID, Type: woods.Type, Bytes: int64(len(woods.Bytes))})
				s.Images = append(s.Images, woods)
			}
			start := time.Now()
			result, err := r.ReviewReport(ctx, s)
			for _, photo := range result.Photos {
				t.Logf("photo %+v", photo)
			}
			for _, agent := range result.Agents {
				t.Logf("agent %+v", agent)
			}
			if test.extra && (len(result.Photos) != 2 || !slices.Equal(result.Photos[0].Matched, []int{1}) ||
				!slices.Equal(result.Photos[1].Matched, []int{2})) {
				t.Error("each real photo should substantiate only its own criterion")
			}
			decision := reportverify.Decide(s, result, reportverify.Policy{AllowApprove: true})
			t.Logf("duration=%v decision=%+v", time.Since(start), decision)
			if err != nil {
				t.Fatal(err)
			}
			if decision.Outcome != test.outcome {
				t.Errorf("got %s, expected %s", decision.Outcome, test.outcome)
			}
		})
	}
}
