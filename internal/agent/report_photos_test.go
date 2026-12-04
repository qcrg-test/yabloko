package agent

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestEvidenceADKPreservesImageParts(t *testing.T) {
	img := liveImage(t, "cleanup")
	var negative atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var body struct {
			Model    string
			Messages []struct {
				Role    string
				Content json.RawMessage
			}
			Format json.RawMessage `json:"response_format"`
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		found := false
		for _, message := range body.Messages {
			if message.Role != "user" {
				continue
			}
			var parts []struct {
				Type  string
				Image struct{ URL string } `json:"image_url"`
			}
			if err := json.Unmarshal(message.Content, &parts); err != nil {
				t.Error(err)
				continue
			}
			for _, part := range parts {
				if part.Type != "image_url" {
					continue
				}
				found = part.Image.URL == "data:image/jpeg;base64,"+base64.StdEncoding.EncodeToString(img.Bytes)
			}
		}
		if !found || body.Model != "qwen3.5:0.8b" || !strings.Contains(string(body.Format), "json_schema") {
			t.Error("Eino adapter lost image content, schema or configured model")
			w.WriteHeader(400)
			return
		}
		content := `{"attachment_id":1,"image_quality":"clear","observed_content":"Black plastic bags","explanation":"Controlled response for transport test"}`
		if strings.Contains(string(body.Format), "visible_confirmation") {
			content = `{"observed":"Black plastic bags","confirmed":[1],"unmatched":[],"inconsistencies":[],"score":0.98}`
			if negative.Load() {
				content = `{"observed":"A cat","confirmed":[1],"unmatched":[],"inconsistencies":[],"score":0.98}`
			}
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{"id": "transport-test", "object": "chat.completion", "created": time.Now().Unix(), "model": body.Model,
			"choices": []any{map[string]any{"index": 0, "finish_reason": "stop", "message": map[string]string{"role": "assistant", "content": content}}},
		}); err != nil {
			t.Error(err)
		}
	}))
	base := server.URL + "/v1"
	r, err := New(t.Context(), base, "qwen3.5:0.8b", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.EnableLocalReportVision(t.Context(), base, ""); err != nil {
		t.Fatal(err)
	}
	got := r.analyzePhoto(t.Context(), img, map[int]string{1: "Bags"}, map[string]string{"test": "same text for any image"})
	if got.AnalysisStatus != "analyzed" || got.AttachmentID != 1 {
		t.Fatalf("unexpected result %+v", got)
	}
	negative.Store(true)
	if result := r.analyzePhoto(t.Context(), img, map[int]string{1: "Bags"}, nil); result.Recommendation != "manual_review" ||
		len(result.Matched) != 0 || len(result.Unverifiable) != 1 {
		t.Fatalf("unconfirmed classification reached an automatic recommendation: %+v", result)
	}
	server.Close()
	if got := r.analyzePhoto(t.Context(), img, map[int]string{1: "Bags"}, nil); got.AnalysisStatus != "unavailable" {
		t.Fatalf("outage got %+v", got)
	}
}

func TestVisibleCriterionHasCommonObject(t *testing.T) {
	if !visibleWordMatch("Black plastic bags are visible", "Several black trash bags", "A black garbage bag") {
		t.Fatal("singular and plural observations should share the object")
	}
	if visibleWordMatch("Black plastic bags are visible", "A black cat", "A black garbage bag") ||
		visibleWordMatch("Standing tree trunks in a wooded area", "People standing with garbage bags", "A wooded area") ||
		visibleWordMatch("Black plastic bags are visible", "Trees are densely packed", "A wooded area") ||
		visibleWordMatch("Black bags are visible", "No black bags visible", "Black bags on gravel") {
		t.Fatal("colors, movement and negated objects are not shared evidence")
	}
}
