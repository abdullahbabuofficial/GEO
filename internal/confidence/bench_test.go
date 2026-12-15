package confidence

import (
	"testing"
	"time"
)

var benchAssessmentSink Assessment

func BenchmarkConfidenceAssess(b *testing.B) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	observed := now.Add(-5 * time.Second)
	accuracyM := 12.5
	mocked := false
	integrityOK := true
	networkAgreement := true
	recentSIMSwap := false
	timestampConsistent := true

	in := AssessInput{
		DeviceID:   "dev-bench-1",
		CamaraMode: "provider",
		Input: Input{
			AccuracyM:           &accuracyM,
			ObservedAt:          &observed,
			ReceivedAt:          &now,
			Mocked:              &mocked,
			IntegrityOK:         &integrityOK,
			NetworkAgreement:    &networkAgreement,
			RecentSIMSwap:       &recentSIMSwap,
			TimestampConsistent: &timestampConsistent,
		},
	}

	probe := Assess(in, now)
	if len(probe.Signals) != 3 || probe.Confidence != "high" {
		b.Fatalf("unexpected baseline assessment: signals=%d confidence=%q", len(probe.Signals), probe.Confidence)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchAssessmentSink = Assess(in, now)
	}
}
