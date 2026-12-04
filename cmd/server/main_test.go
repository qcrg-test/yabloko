package main

import "testing"

func TestConfigureReviewerProvider(t *testing.T) {
	t.Setenv("LLM_ENABLED", "true")
	t.Setenv("LLM_PROVIDER", "")
	t.Setenv("LLM_BASE_URL", "http://127.0.0.1:11434/v1")
	t.Setenv("OLLAMA_BASE_URL", "http://127.0.0.1:11434")
	t.Setenv("REPORT_VISION", "auto")
	t.Setenv("AIJUJU_API_KEY", "")
	local, err := configureReviewer(t.Context())
	if err != nil || local == nil || !local.SupportsReportImages() {
		t.Fatalf("default reviewer must support local vision: %v", err)
	}

	t.Setenv("LLM_PROVIDER", "aijuju")
	if reviewer, err := configureReviewer(t.Context()); err == nil || reviewer != nil {
		t.Fatal("AIJuju must require its own token")
	}
	t.Setenv("AIJUJU_API_KEY", "test-token")
	remote, err := configureReviewer(t.Context())
	if err != nil || remote == nil || remote.SupportsReportImages() {
		t.Fatalf("AIJuju reviewer must be text-only: %v", err)
	}

	t.Setenv("LLM_PROVIDER", "unknown")
	if _, err := configureReviewer(t.Context()); err == nil {
		t.Fatal("unknown provider was accepted")
	}
	t.Setenv("LLM_ENABLED", "false")
	if reviewer, err := configureReviewer(t.Context()); reviewer != nil || err != nil {
		t.Fatalf("LLM_ENABLED=false must disable both providers: %v", err)
	}
}
