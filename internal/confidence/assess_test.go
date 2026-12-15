package confidence

import (
	"testing"
	"time"
)

func TestAssessMapsEvaluateScore(t *testing.T) {
	now := time.Date(2026, 3, 15, 12, 0, 0, 0, time.UTC)
	acc := 8.0
	mocked := false
	a := Assess(AssessInput{
		DeviceID: "dev-1",
		Input: Input{
			AccuracyM:  &acc,
			ObservedAt: ptr(now.Add(-2 * time.Second)),
			ReceivedAt: ptr(now),
			Mocked:     &mocked,
		},
	}, now)
	if a.DeviceID != "dev-1" {
		t.Fatalf("device_id=%s", a.DeviceID)
	}
	if a.AggregateScore <= 0 || a.AggregateScore > 1 {
		t.Fatalf("aggregate_score=%v", a.AggregateScore)
	}
	if a.Confidence == "" {
		t.Fatal("missing confidence")
	}
	if len(a.Signals) == 0 {
		t.Fatal("expected signals")
	}
	for _, s := range a.Signals {
		if s.Source == "" || s.Label == "" {
			t.Fatalf("incomplete signal %+v", s)
		}
	}
}

func TestAssessUnknownWithoutEvidence(t *testing.T) {
	a := Assess(AssessInput{DeviceID: "dev-2"}, time.Now().UTC())
	if a.AggregateScore != 0 {
		t.Fatalf("score=%v", a.AggregateScore)
	}
	if a.Confidence != "low" {
		t.Fatalf("confidence=%s", a.Confidence)
	}
	found := false
	for _, c := range a.Caveats {
		if c != "" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("expected caveats for unknown assessment")
	}
}
