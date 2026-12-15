package handlers

import (
	"net/http"
	"os"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/confidence"
)

// TrustAssessments returns advisory trust assessments for devices with live evidence.
// GET /api/v1/trust — OpenAPI TrustAssessment list.
func (a *API) TrustAssessments(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")

	deviceFilter := r.URL.Query().Get("device_id")
	now := time.Now().UTC()
	points := a.loadLivePoints(r.Context(), sess.OwnerID, now)

	mode := os.Getenv("CAMARA_MODE")
	items := make([]confidence.Assessment, 0, len(points))
	for _, pt := range points {
		if deviceFilter != "" && pt.DeviceID != deviceFilter {
			continue
		}
		in := confidence.AssessInput{
			DeviceID:   pt.DeviceID,
			CamaraMode: mode,
			Input: confidence.Input{
				AccuracyM:  pt.AccuracyM,
				ObservedAt: &pt.RecordedAt,
				ReceivedAt: &pt.ReceivedAt,
				Mocked:     pt.Mocked,
			},
		}
		items = append(items, confidence.Assess(in, now))
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"assessments":  items,
		"generated_at": now,
	})
}
