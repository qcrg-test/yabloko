package reportverify

import "testing"

func TestReportDecisionGuards(t *testing.T) {
	fixture := func() (Snapshot, Result, Policy) {
		score := .98
		s := Snapshot{Step: "report", AttachmentsValid: true, Settings: Settings{
			Enabled: true, Mode: "automatic", ApproveThreshold: .9, RejectThreshold: .95, AllowReject: true,
			Criteria: []Criterion{{Kind: "exact_text", Text: "Указан цвет", Value: "синий"}},
		}, Objective: []Check{{Criterion: 1, State: "pass", Evidence: "report"}}}
		var result Result
		for _, name := range s.Agents() {
			result.Agents = append(result.Agents, Finding{Agent: name, Status: "COMPLETE", Recommendation: "approve",
				Score: &score, Checked: []int{1}, Fulfilled: []int{1}, Evidence: []string{"report"},
				Calls: []Call{{Tool: "get_report", Evidence: "report"}}, Summary: "Есть точная фраза."})
		}
		return s, result, Policy{AllowApprove: true, AllowReject: true}
	}
	reject := func(s *Snapshot, r *Result) {
		s.Objective[0].State = "fail"
		for i := range r.Agents {
			r.Agents[i].Recommendation = "reject"
			r.Agents[i].Fulfilled = nil
			r.Agents[i].Unfulfilled = []int{1}
		}
	}
	for _, tc := range []struct {
		name, outcome string
		change        func(*Snapshot, *Result, *Policy)
	}{
		{"consensus", "APPROVED", func(*Snapshot, *Result, *Policy) {}},
		{"recommend only", "MANUAL", func(s *Snapshot, _ *Result, _ *Policy) { s.Settings.Mode = "recommend" }},
		{"global approve disabled", "MANUAL", func(_ *Snapshot, _ *Result, p *Policy) { p.AllowApprove = false }},
		{"duplicate", "MANUAL", func(s *Snapshot, _ *Result, _ *Policy) { s.TextDuplicate = true }},
		{"visual unknown", "MANUAL", func(s *Snapshot, _ *Result, _ *Policy) { s.RequiresVisual = true }},
		{"invented source", "MANUAL", func(_ *Snapshot, r *Result, _ *Policy) { r.Agents[0].Evidence = []string{"invented"} }},
		{"agent failure", "MANUAL", func(_ *Snapshot, r *Result, _ *Policy) { r.Agents[0].Status = "INCOMPLETE" }},
		{"threshold", "MANUAL", func(s *Snapshot, _ *Result, _ *Policy) { s.Settings.ApproveThreshold = .99 }},
		{"verified rejection", "REJECTED", func(s *Snapshot, r *Result, _ *Policy) { reject(s, r) }},
		{"global reject disabled", "MANUAL", func(s *Snapshot, r *Result, p *Policy) { reject(s, r); p.AllowReject = false }},
		{"subjective rejection", "MANUAL", func(s *Snapshot, r *Result, _ *Policy) { reject(s, r); s.Objective[0].State = "manual" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, r, p := fixture()
			tc.change(&s, &r, &p)
			if decision := Decide(s, r, p); decision.Outcome != tc.outcome {
				t.Fatalf("got %+v, want %s", decision, tc.outcome)
			}
		})
	}
}

func TestPhotoDecision(t *testing.T) {
	const high = .98
	for _, test := range []struct {
		name, outcome string
		change        func(*Snapshot, *Result, *Policy)
	}{
		{"photo only with complementary evidence", "APPROVED", func(*Snapshot, *Result, *Policy) {}},
		{"photo and exact text", "APPROVED", func(s *Snapshot, r *Result, _ *Policy) {
			s.Step, s.Body = "report", "Собраны отходы"
			s.Settings.Criteria = append(s.Settings.Criteria, Criterion{Kind: "exact_text", Text: "Указаны отходы", Value: "отходы"})
			s.Objective = append(s.Objective, Check{Criterion: 3, State: "pass", Evidence: "report"})
			report := r.Agents[0]
			report.Agent, report.Checked, report.Fulfilled = "report", []int{3}, []int{3}
			r.Agents[0].Checked, r.Agents[0].Fulfilled = []int{1, 2, 3}, []int{1, 2, 3}
			r.Agents = append(r.Agents, report)
		}},
		{"missing required photo", "MANUAL", func(s *Snapshot, _ *Result, _ *Policy) { s.Attachments = nil }},
		{"corrupt file", "MANUAL", func(s *Snapshot, _ *Result, _ *Policy) { s.AttachmentsValid = false }},
		{"reused photo", "MANUAL", func(s *Snapshot, _ *Result, _ *Policy) { s.PhotoDuplicate = true }},
		{"wrong attachment ID", "MANUAL", func(_ *Snapshot, r *Result, _ *Policy) { r.Photos[0].AttachmentID = 5 }},
		{"wrong criterion", "MANUAL", func(_ *Snapshot, r *Result, _ *Policy) { r.Photos[0].Matched = []int{5} }},
		{"irrelevant photo", "MANUAL", func(_ *Snapshot, r *Result, _ *Policy) { r.Photos[0].Matched, r.Photos[0].Unmatched = nil, []int{1} }},
		{"model down", "MANUAL", func(_ *Snapshot, r *Result, _ *Policy) { r.Photos[0].AnalysisStatus = "unavailable" }},
		{"blurry photo", "MANUAL", func(_ *Snapshot, r *Result, _ *Policy) { r.Photos[0].AnalysisStatus = "unusable" }},
		{"contradiction", "MANUAL", func(_ *Snapshot, r *Result, _ *Policy) {
			r.Photos[0].Inconsistencies = []string{"Мешок другого цвета"}
		}},
		{"low score", "MANUAL", func(s *Snapshot, _ *Result, _ *Policy) { s.Settings.ApproveThreshold = .99 }},
		{"global policy", "MANUAL", func(_ *Snapshot, _ *Result, p *Policy) { p.AllowApprove = false }},
		{"recommend only", "MANUAL", func(s *Snapshot, _ *Result, _ *Policy) { s.Settings.Mode = "recommend" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			score, sufficient := high, true
			s := Snapshot{Step: "photo", RequiresVisual: true, AttachmentsValid: true, Attachments: []Attachment{{ID: 1}, {ID: 2}},
				Settings: Settings{Enabled: true, Mode: "automatic", ApproveThreshold: .90, RejectThreshold: .95,
					Criteria: []Criterion{{Kind: "visual", Text: "Мешки"}, {Kind: "visual", Text: "Очищенный участок"}}},
				Objective: []Check{{Criterion: 1, State: "visual"}, {Criterion: 2, State: "visual"}}}
			r := Result{}
			for _, name := range s.Agents() {
				r.Agents = append(r.Agents, Finding{Agent: name, Status: "COMPLETE", Recommendation: "approve", Score: &score,
					Checked: []int{1, 2}, Fulfilled: []int{1, 2}, Evidence: []string{"report"},
					Calls: []Call{{Tool: "get_report", Evidence: "report"}}, Summary: "Согласованное дерево доказательств."})
			}
			for i := range 2 {
				r.Photos = append(r.Photos, PhotoFinding{AttachmentID: int64(i + 1), AnalysisStatus: "analyzed", Observed: "Результат уборки",
					Matched: []int{i + 1}, Unverifiable: []int{2 - i}, Sufficient: &sufficient, Score: &score, Recommendation: "approve", Explanation: "Есть признак."})
			}
			p := Policy{AllowApprove: true}
			test.change(&s, &r, &p)
			if got := Decide(s, r, p); got.Outcome != test.outcome {
				t.Fatalf("got %+v, want %s", got, test.outcome)
			}
		})
	}
}
