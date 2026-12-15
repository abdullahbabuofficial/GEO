package confidence

import (
	"strings"
	"testing"
	"time"
)

func ptr[T any](v T) *T { return &v }

func TestStatusBands(t *testing.T) {
	cases := []struct {
		score int
		want  Status
	}{
		{100, StatusHigh},
		{90, StatusHigh},
		{89, StatusGood},
		{70, StatusGood},
		{69, StatusUncertain},
		{40, StatusUncertain},
		{39, StatusSignificant},
		{0, StatusSignificant},
	}
	for _, tc := range cases {
		if got := StatusForScore(tc.score); got != tc.want {
			t.Fatalf("score %d: got %s want %s", tc.score, got, tc.want)
		}
	}
}

func TestEvaluateV1_UnknownWhenEmpty(t *testing.T) {
	res := EvaluateV1(Input{}, time.Now().UTC())
	if res.Score != nil {
		t.Fatalf("expected nil score, got %v", *res.Score)
	}
	if res.Status != StatusUnknown {
		t.Fatalf("status %s", res.Status)
	}
	if res.RulesetVersion != RulesetV1 {
		t.Fatalf("ruleset %s", res.RulesetVersion)
	}
}

func TestMissingCarrierNotSpoofingAccusation(t *testing.T) {
	now := time.Date(2026, 3, 15, 12, 0, 0, 0, time.UTC)
	res := EvaluateV1(Input{
		AccuracyM:           ptr(5.0),
		ObservedAt:          ptr(now.Add(-5 * time.Second)),
		ReceivedAt:          ptr(now),
		Mocked:              ptr(false),
		IntegrityOK:         ptr(true),
		NetworkAgreement:    nil, // missing carrier
		TimestampConsistent: ptr(true),
	}, now)

	if res.Score == nil {
		t.Fatal("expected a score")
	}
	for _, r := range res.Reasons {
		low := strings.ToLower(r)
		if strings.Contains(low, "spoof") {
			t.Fatalf("missing carrier must not accuse spoofing: %v", res.Reasons)
		}
	}
	var net EvidenceItem
	for _, e := range res.Evidence {
		if e.Kind == EvidenceNetworkVerification {
			net = e
			break
		}
	}
	if net.Present {
		t.Fatal("network evidence should be absent")
	}
	if net.Note != "carrier_unavailable" {
		t.Fatalf("note=%s", net.Note)
	}
	if net.Impact != 0 {
		t.Fatalf("missing carrier must not penalize as spoof: impact=%v", net.Impact)
	}
	found := false
	for _, r := range res.Reasons {
		if r == "carrier_evidence_unavailable" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected carrier_evidence_unavailable reason: %v", res.Reasons)
	}
}

func TestWeight_MockFlag(t *testing.T) {
	now := time.Now().UTC()
	base := EvaluateV1(Input{Mocked: ptr(false)}, now)
	mocked := EvaluateV1(Input{Mocked: ptr(true)}, now)
	if base.Score == nil || mocked.Score == nil {
		t.Fatal("scores required")
	}
	delta := *base.Score - *mocked.Score
	if delta != int(V1Weights.MockFlag) {
		t.Fatalf("mock weight delta=%d want %.0f", delta, V1Weights.MockFlag)
	}
}

func TestWeight_Integrity(t *testing.T) {
	now := time.Now().UTC()
	ok := EvaluateV1(Input{IntegrityOK: ptr(true)}, now)
	bad := EvaluateV1(Input{IntegrityOK: ptr(false)}, now)
	if *ok.Score-*bad.Score != int(V1Weights.Integrity) {
		t.Fatalf("integrity delta %d", *ok.Score-*bad.Score)
	}
}

func TestWeight_NetworkDisagree(t *testing.T) {
	now := time.Now().UTC()
	agree := EvaluateV1(Input{NetworkAgreement: ptr(true)}, now)
	disagree := EvaluateV1(Input{NetworkAgreement: ptr(false)}, now)
	if *agree.Score-*disagree.Score != int(V1Weights.NetworkVerification) {
		t.Fatalf("network delta %d", *agree.Score-*disagree.Score)
	}
}

func TestWeight_SIMSwap(t *testing.T) {
	now := time.Now().UTC()
	clean := EvaluateV1(Input{RecentSIMSwap: ptr(false)}, now)
	swap := EvaluateV1(Input{RecentSIMSwap: ptr(true)}, now)
	if *clean.Score-*swap.Score != int(V1Weights.SIMSwap) {
		t.Fatalf("sim swap delta %d", *clean.Score-*swap.Score)
	}
}

func TestWeight_Timestamp(t *testing.T) {
	now := time.Now().UTC()
	ok := EvaluateV1(Input{TimestampConsistent: ptr(true)}, now)
	bad := EvaluateV1(Input{TimestampConsistent: ptr(false)}, now)
	if *ok.Score-*bad.Score != int(V1Weights.TimestampConsistency) {
		t.Fatalf("timestamp delta %d", *ok.Score-*bad.Score)
	}
}

func TestWeight_AccuracyBands(t *testing.T) {
	now := time.Now().UTC()
	fine := EvaluateV1(Input{AccuracyM: ptr(5.0)}, now)
	coarse := EvaluateV1(Input{AccuracyM: ptr(1000.0)}, now)
	if *fine.Score-*coarse.Score != int(V1Weights.Accuracy) {
		t.Fatalf("accuracy full penalty delta %d", *fine.Score-*coarse.Score)
	}
	mid := EvaluateV1(Input{AccuracyM: ptr(75.0)}, now)
	want := int(V1Weights.Accuracy * 0.5)
	if *fine.Score-*mid.Score != want {
		t.Fatalf("accuracy mid delta %d want %d", *fine.Score-*mid.Score, want)
	}
}

func TestWeight_Freshness(t *testing.T) {
	now := time.Date(2026, 3, 15, 12, 0, 0, 0, time.UTC)
	fresh := EvaluateV1(Input{ObservedAt: ptr(now), ReceivedAt: ptr(now)}, now)
	stale := EvaluateV1(Input{ObservedAt: ptr(now.Add(-1 * time.Hour)), ReceivedAt: ptr(now)}, now)
	if *fresh.Score-*stale.Score != int(V1Weights.Freshness) {
		t.Fatalf("freshness delta %d", *fresh.Score-*stale.Score)
	}
}

func TestHighScoreHappyPath(t *testing.T) {
	now := time.Date(2026, 3, 15, 12, 0, 0, 0, time.UTC)
	res := EvaluateV1(Input{
		AccuracyM:           ptr(5.0),
		ObservedAt:          ptr(now.Add(-2 * time.Second)),
		ReceivedAt:          ptr(now),
		Mocked:              ptr(false),
		IntegrityOK:         ptr(true),
		NetworkAgreement:    ptr(true),
		RecentSIMSwap:       ptr(false),
		TimestampConsistent: ptr(true),
	}, now)
	if res.Score == nil || *res.Score != 100 {
		t.Fatalf("score=%v", res.Score)
	}
	if res.Status != StatusHigh {
		t.Fatalf("status=%s", res.Status)
	}
	if res.Coverage != 1 {
		t.Fatalf("coverage=%v", res.Coverage)
	}
}
