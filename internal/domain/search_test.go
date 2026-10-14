package domain_test

import (
	"testing"

	"contexta/internal/domain"
)

func TestMatchScoreRanksIDsAboveTitlesAboveBody(t *testing.T) {
	it := item("INT-001", domain.CategoryIntegration, 4)
	it.Title = "Provider timeouts and retries"
	it.Body = "Calls to BillerHub time out after 5 seconds."
	it.Facts = []domain.Fact{{Key: "provider.submit_timeout_seconds", Value: "5"}}

	idScore := domain.MatchScore(it, "INT-001", "")
	titleScore := domain.MatchScore(it, "retries", "")
	bodyScore := domain.MatchScore(it, "billerhub", "")
	if !(idScore > titleScore && titleScore > bodyScore && bodyScore > 0) {
		t.Fatalf("ranking wrong: id=%d title=%d body=%d", idScore, titleScore, bodyScore)
	}
	if domain.MatchScore(it, "submit_timeout", "") == 0 {
		t.Fatalf("fact keys should be searchable")
	}
	if domain.MatchScore(it, "Daniel", "Daniel Okafor Backend Developer") == 0 {
		t.Fatalf("owner names passed as extra text should be searchable")
	}
}

func TestMatchScoreRequiresEveryTerm(t *testing.T) {
	it := item("INT-001", domain.CategoryIntegration, 4)
	it.Title = "Provider timeouts"
	if domain.MatchScore(it, "provider refunds", "") != 0 {
		t.Fatalf("all terms must match")
	}
	if domain.MatchScore(it, "  ", "") != 1 {
		t.Fatalf("an empty query matches everything")
	}
}

func TestNextIDNeverReusesNumbers(t *testing.T) {
	existing := []string{"BR-001", "BR-003", "API-007", "BR-x"}
	if got := domain.NextID("BR", existing); got != "BR-004" {
		t.Fatalf("NextID = %s, want BR-004", got)
	}
	if got := domain.NextID("QA", existing); got != "QA-001" {
		t.Fatalf("NextID = %s, want QA-001", got)
	}
}
