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
