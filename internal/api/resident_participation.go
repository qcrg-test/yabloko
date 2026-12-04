package api

import "github.com/qcrg-test/yabloko/internal/core"

func residentParticipation(p core.Participation, err error) (core.Participation, error) {
	if len(p.ReviewHistory) > 0 && p.ReviewHistory[0].ID > p.ReportID {
		p.ReviewResult = p.ReviewHistory[0].Action
	}
	for _, decision := range p.ReviewHistory {
		if decision.Comment != "" {
			p.ReviewReason = decision.Comment
			break
		}
	}
	p.ReviewHistory = nil
	p.VerificationStatus, p.VerificationOutcome, p.VerificationReason = "", "", ""
	p.AgentRecommendation, p.AutomaticDecision = "", false
	return p, err
}
