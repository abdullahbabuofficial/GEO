package confidence

import (
	"fmt"
	"math"
	"time"
)

// RulesetV1 is the version identifier for the v1 weight table.
const RulesetV1 = "v1"

// V1Weights documents the maximum penalty (or impact magnitude) per evidence class.
// Coverage is computed over these seven classes.
var V1Weights = struct {
	Accuracy             float64
	Freshness            float64
	MockFlag             float64
	Integrity            float64
	NetworkVerification  float64
	SIMSwap              float64
	TimestampConsistency float64
}{
	Accuracy:             20,
	Freshness:            15,
	MockFlag:             40,
	Integrity:            25,
	NetworkVerification:  20,
	SIMSwap:              15,
	TimestampConsistency: 10,
}

const v1EvidenceClasses = 7

// EvaluateV1 applies ruleset v1 and returns a Location Trust Score.
// Missing carrier/network evidence reduces Coverage and is recorded as absent —
// it never emits a spoofing accusation reason.
func EvaluateV1(in Input, now time.Time) Result {
	if now.IsZero() {
		now = time.Now().UTC()
	}

	score := 100.0
	var evidence []EvidenceItem
	var reasons []string
	present := 0

	// --- accuracy ---
	if in.AccuracyM != nil {
		present++
		impact := accuracyPenaltyV1(*in.AccuracyM)
		score += impact
		ev := EvidenceItem{
			Kind:    EvidenceAccuracy,
			Present: true,
			Value:   fmt.Sprintf("%.1fm", *in.AccuracyM),
			Weight:  V1Weights.Accuracy,
			Impact:  impact,
		}
		if impact < 0 {
			ev.Note = "coarse_accuracy"
			reasons = append(reasons, fmt.Sprintf("accuracy_penalty:%.0fm", *in.AccuracyM))
		} else {
			ev.Note = "fine_accuracy"
		}
		evidence = append(evidence, ev)
	} else {
		evidence = append(evidence, EvidenceItem{
			Kind:    EvidenceAccuracy,
			Present: false,
			Weight:  V1Weights.Accuracy,
			Note:    "missing",
		})
	}

	// --- freshness ---
	recv := now
	if in.ReceivedAt != nil {
		recv = *in.ReceivedAt
	}
	if in.ObservedAt != nil {
		present++
		age := recv.Sub(*in.ObservedAt)
		impact := freshnessPenaltyV1(age)
		score += impact
		ev := EvidenceItem{
			Kind:    EvidenceFreshness,
			Present: true,
			Value:   age.String(),
			Weight:  V1Weights.Freshness,
			Impact:  impact,
		}
		if impact < 0 {
			ev.Note = "stale_fix"
			reasons = append(reasons, "freshness_penalty")
		} else {
			ev.Note = "fresh_fix"
		}
		evidence = append(evidence, ev)
	} else {
		evidence = append(evidence, EvidenceItem{
			Kind:    EvidenceFreshness,
			Present: false,
			Weight:  V1Weights.Freshness,
			Note:    "missing",
		})
	}

	// --- mock flag ---
	if in.Mocked != nil {
		present++
		impact := 0.0
		note := "not_mocked"
		if *in.Mocked {
			impact = -V1Weights.MockFlag
			note = "mock_location_detected"
			reasons = append(reasons, "mock_location_detected")
		}
		score += impact
		evidence = append(evidence, EvidenceItem{
			Kind:    EvidenceMockFlag,
			Present: true,
			Value:   fmt.Sprintf("%t", *in.Mocked),
			Weight:  V1Weights.MockFlag,
			Impact:  impact,
			Note:    note,
		})
	} else {
		evidence = append(evidence, EvidenceItem{
			Kind:    EvidenceMockFlag,
			Present: false,
			Weight:  V1Weights.MockFlag,
			Note:    "missing",
		})
	}

	// --- integrity ---
	if in.IntegrityOK != nil {
		present++
		impact := 0.0
		note := "integrity_ok"
		if !*in.IntegrityOK {
			impact = -V1Weights.Integrity
			note = "integrity_failed"
			reasons = append(reasons, "integrity_failed")
		}
		score += impact
		evidence = append(evidence, EvidenceItem{
			Kind:    EvidenceIntegrity,
			Present: true,
			Value:   fmt.Sprintf("%t", *in.IntegrityOK),
			Weight:  V1Weights.Integrity,
			Impact:  impact,
			Note:    note,
		})
	} else {
		evidence = append(evidence, EvidenceItem{
			Kind:    EvidenceIntegrity,
			Present: false,
			Weight:  V1Weights.Integrity,
			Note:    "missing",
		})
	}

	// --- network verification (carrier) ---
	// Missing carrier MUST NOT produce a spoofing accusation.
	if in.NetworkAgreement != nil {
		present++
		impact := 0.0
		note := "network_agrees"
		if !*in.NetworkAgreement {
			impact = -V1Weights.NetworkVerification
			note = "network_disagrees"
			reasons = append(reasons, "network_disagrees")
		}
		score += impact
		evidence = append(evidence, EvidenceItem{
			Kind:    EvidenceNetworkVerification,
			Present: true,
			Value:   fmt.Sprintf("%t", *in.NetworkAgreement),
			Weight:  V1Weights.NetworkVerification,
			Impact:  impact,
			Note:    note,
		})
	} else {
		evidence = append(evidence, EvidenceItem{
			Kind:    EvidenceNetworkVerification,
			Present: false,
			Weight:  V1Weights.NetworkVerification,
			Impact:  0,
			Note:    "carrier_unavailable", // coverage only — not spoofing
		})
		reasons = append(reasons, "carrier_evidence_unavailable")
	}

	// --- SIM swap (contextual) ---
	if in.RecentSIMSwap != nil {
		present++
		impact := 0.0
		note := "no_recent_sim_swap"
		if *in.RecentSIMSwap {
			impact = -V1Weights.SIMSwap
			note = "recent_sim_swap"
			reasons = append(reasons, "recent_sim_swap")
		}
		score += impact
		evidence = append(evidence, EvidenceItem{
			Kind:    EvidenceSIMSwap,
			Present: true,
			Value:   fmt.Sprintf("%t", *in.RecentSIMSwap),
			Weight:  V1Weights.SIMSwap,
			Impact:  impact,
			Note:    note,
		})
	} else {
		evidence = append(evidence, EvidenceItem{
			Kind:    EvidenceSIMSwap,
			Present: false,
			Weight:  V1Weights.SIMSwap,
			Note:    "missing",
		})
	}

	// --- timestamp consistency ---
	if in.TimestampConsistent != nil {
		present++
		impact := 0.0
		note := "timestamps_consistent"
		if !*in.TimestampConsistent {
			impact = -V1Weights.TimestampConsistency
			note = "timestamp_inconsistency"
			reasons = append(reasons, "timestamp_inconsistency")
		}
		score += impact
		evidence = append(evidence, EvidenceItem{
			Kind:    EvidenceTimestampConsistency,
			Present: true,
			Value:   fmt.Sprintf("%t", *in.TimestampConsistent),
			Weight:  V1Weights.TimestampConsistency,
			Impact:  impact,
			Note:    note,
		})
	} else {
		evidence = append(evidence, EvidenceItem{
			Kind:    EvidenceTimestampConsistency,
			Present: false,
			Weight:  V1Weights.TimestampConsistency,
			Note:    "missing",
		})
	}

	coverage := float64(present) / float64(v1EvidenceClasses)

	// Unknown when we have almost no device-side evidence to score.
	if present == 0 {
		return Result{
			Score:          nil,
			Status:         StatusUnknown,
			Coverage:       0,
			Reasons:        []string{"insufficient_evidence"},
			Evidence:       evidence,
			RulesetVersion: RulesetV1,
			At:             now.UTC(),
		}
	}

	clamped := int(math.Round(math.Max(0, math.Min(100, score))))
	status := StatusForScore(clamped)

	if reasons == nil {
		reasons = []string{}
	}

	return Result{
		Score:          &clamped,
		Status:         status,
		Coverage:       coverage,
		Reasons:        reasons,
		Evidence:       evidence,
		RulesetVersion: RulesetV1,
		At:             now.UTC(),
	}
}

// StatusForScore maps a 0–100 score to a status band.
func StatusForScore(score int) Status {
	switch {
	case score >= 90:
		return StatusHigh
	case score >= 70:
		return StatusGood
	case score >= 40:
		return StatusUncertain
	case score >= 0:
		return StatusSignificant
	default:
		return StatusUnknown
	}
}

func accuracyPenaltyV1(meters float64) float64 {
	switch {
	case meters <= 10:
		return 0
	case meters <= 50:
		return -V1Weights.Accuracy * 0.25
	case meters <= 100:
		return -V1Weights.Accuracy * 0.5
	case meters <= 500:
		return -V1Weights.Accuracy * 0.75
	default:
		return -V1Weights.Accuracy
	}
}

func freshnessPenaltyV1(age time.Duration) float64 {
	if age < 0 {
		age = -age
	}
	switch {
	case age <= 30*time.Second:
		return 0
	case age <= 2*time.Minute:
		return -V1Weights.Freshness * 0.33
	case age <= 10*time.Minute:
		return -V1Weights.Freshness * 0.66
	default:
		return -V1Weights.Freshness
	}
}

// Evaluate is the default entrypoint (currently ruleset v1).
func Evaluate(in Input, now time.Time) Result {
	return EvaluateV1(in, now)
}
