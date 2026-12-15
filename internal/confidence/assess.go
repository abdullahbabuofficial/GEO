package confidence

import (
	"strings"
	"time"
)

// Assessment is the advisory TrustAssessment shape exposed by core-api.
// Scores are advisory only — never proof of authenticity or spoofing.
type Assessment struct {
	DeviceID       string    `json:"device_id"`
	AssessedAt     time.Time `json:"assessed_at"`
	AggregateScore float64   `json:"aggregate_score"`
	Confidence     string    `json:"confidence"` // low | medium | high
	Signals        []Signal  `json:"signals"`
	Caveats        []string  `json:"caveats"`
	RulesetVersion string    `json:"ruleset_version,omitempty"`
	Status         Status    `json:"status,omitempty"`
	Coverage       float64   `json:"coverage,omitempty"`
}

// Signal is one labeled evidence contribution for a trust assessment.
type Signal struct {
	Source     string    `json:"source"` // device_gnss | camara | heuristics
	Mode       string    `json:"mode"`   // simulator | provider | none
	Label      string    `json:"label"`  // Simulated | Provider | Device
	Score      float64   `json:"score"`  // 0..1 advisory
	Summary    string    `json:"summary"`
	ObservedAt time.Time `json:"observed_at"`
}

// AssessInput carries optional live-location evidence for Assess.
type AssessInput struct {
	DeviceID string
	Input
	// CamaraMode labels carrier evidence as simulator or provider when present.
	CamaraMode string // "simulator" | "provider" | ""
}

// Assess evaluates location evidence into an OpenAPI-shaped TrustAssessment.
// Missing carrier evidence reduces coverage and is recorded as a caveat —
// it never produces a spoofing accusation.
func Assess(in AssessInput, now time.Time) Assessment {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	res := Evaluate(in.Input, now)

	agg := 0.0
	conf := "low"
	if res.Score != nil {
		agg = float64(*res.Score) / 100.0
		switch {
		case *res.Score >= 70:
			conf = "high"
		case *res.Score >= 40:
			conf = "medium"
		default:
			conf = "low"
		}
	}

	signals := make([]Signal, 0, 3)
	obs := now
	if in.ObservedAt != nil {
		obs = *in.ObservedAt
	}

	if in.AccuracyM != nil || in.Mocked != nil || in.IntegrityOK != nil {
		signals = append(signals, Signal{
			Source:     "device_gnss",
			Mode:       "none",
			Label:      "Device",
			Score:      clamp01(deviceSignalScore(in.Input)),
			Summary:    "Device GNSS / OS location evidence",
			ObservedAt: obs,
		})
	}

	if in.NetworkAgreement != nil || in.RecentSIMSwap != nil {
		mode := strings.ToLower(strings.TrimSpace(in.CamaraMode))
		if mode != "provider" {
			mode = "simulator"
		}
		label := "Simulated"
		if mode == "provider" {
			label = "Provider"
		}
		signals = append(signals, Signal{
			Source:     "camara",
			Mode:       mode,
			Label:      label,
			Score:      clamp01(camaraSignalScore(in.Input)),
			Summary:    "Carrier / CAMARA enrichment evidence",
			ObservedAt: obs,
		})
	}

	if in.TimestampConsistent != nil || len(res.Reasons) > 0 {
		signals = append(signals, Signal{
			Source:     "heuristics",
			Mode:       "none",
			Label:      "Device",
			Score:      clamp01(heuristicSignalScore(in.Input, res)),
			Summary:    "Freshness and consistency heuristics",
			ObservedAt: obs,
		})
	}

	caveats := make([]string, 0, len(res.Reasons)+1)
	for _, r := range res.Reasons {
		// Keep advisory language; never upgrade carrier gaps into accusations.
		if r == "carrier_evidence_unavailable" {
			caveats = append(caveats, "Carrier verification unavailable; coverage reduced only")
			continue
		}
		caveats = append(caveats, r)
	}
	if res.Status == StatusUnknown {
		caveats = append(caveats, "Insufficient evidence for a scored assessment")
	}
	if caveats == nil {
		caveats = []string{}
	}

	return Assessment{
		DeviceID:       in.DeviceID,
		AssessedAt:     now.UTC(),
		AggregateScore: agg,
		Confidence:     conf,
		Signals:        signals,
		Caveats:        caveats,
		RulesetVersion: res.RulesetVersion,
		Status:         res.Status,
		Coverage:       res.Coverage,
	}
}

func deviceSignalScore(in Input) float64 {
	score := 0.85
	if in.Mocked != nil && *in.Mocked {
		score -= 0.5
	}
	if in.IntegrityOK != nil && !*in.IntegrityOK {
		score -= 0.3
	}
	if in.AccuracyM != nil {
		switch {
		case *in.AccuracyM > 500:
			score -= 0.35
		case *in.AccuracyM > 100:
			score -= 0.2
		case *in.AccuracyM > 50:
			score -= 0.1
		}
	}
	return score
}

func camaraSignalScore(in Input) float64 {
	score := 0.7
	if in.NetworkAgreement != nil {
		if *in.NetworkAgreement {
			score = 0.9
		} else {
			score = 0.35
		}
	}
	if in.RecentSIMSwap != nil && *in.RecentSIMSwap {
		score -= 0.25
	}
	return score
}

func heuristicSignalScore(in Input, res Result) float64 {
	if res.Score != nil {
		return float64(*res.Score) / 100.0
	}
	score := 0.5
	if in.TimestampConsistent != nil && !*in.TimestampConsistent {
		score -= 0.3
	}
	return score
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
