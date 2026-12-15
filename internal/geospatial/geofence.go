package geospatial

// FenceKind identifies geofence geometry.
type FenceKind string

const (
	FenceCircle  FenceKind = "circle"
	FencePolygon FenceKind = "polygon"
)

// Geofence is a named spatial region used for enter/exit detection.
type Geofence struct {
	ID      string    `json:"id"`
	Kind    FenceKind `json:"kind"`
	Circle  *Circle   `json:"circle,omitempty"`
	Polygon *Polygon  `json:"polygon,omitempty"`
}

// Contains reports whether p is inside the fence.
func (g Geofence) Contains(p Point) bool {
	switch g.Kind {
	case FenceCircle:
		if g.Circle == nil {
			return false
		}
		return PointInCircle(p, *g.Circle)
	case FencePolygon:
		if g.Polygon == nil {
			return false
		}
		return PointInPolygon(p, *g.Polygon)
	default:
		return false
	}
}

// Transition is an enter/exit event between two consecutive samples.
type Transition string

const (
	TransitionNone  Transition = "none"
	TransitionEnter Transition = "enter"
	TransitionExit  Transition = "exit"
)

// DetectTransition compares previous and current containment for a fence.
// unknownPrev means there was no prior sample; only an Enter is emitted if now inside.
func DetectTransition(fence Geofence, prev *Point, curr Point) Transition {
	insideNow := fence.Contains(curr)
	if prev == nil {
		if insideNow {
			return TransitionEnter
		}
		return TransitionNone
	}
	insidePrev := fence.Contains(*prev)
	switch {
	case !insidePrev && insideNow:
		return TransitionEnter
	case insidePrev && !insideNow:
		return TransitionExit
	default:
		return TransitionNone
	}
}

// DetectTransitionFromState compares a prior boolean inside/outside state against curr
// without storing any prior coordinate. Returns the transition and the new inside state.
func DetectTransitionFromState(prevInside *bool, fence Geofence, curr Point) (Transition, bool) {
	insideNow := fence.Contains(curr)
	if prevInside == nil {
		if insideNow {
			return TransitionEnter, true
		}
		return TransitionNone, false
	}
	switch {
	case !*prevInside && insideNow:
		return TransitionEnter, true
	case *prevInside && !insideNow:
		return TransitionExit, false
	default:
		return TransitionNone, insideNow
	}
}

// DetectTransitions evaluates multiple fences for a movement sample.
func DetectTransitions(fences []Geofence, prev *Point, curr Point) map[string]Transition {
	out := make(map[string]Transition, len(fences))
	for _, f := range fences {
		out[f.ID] = DetectTransition(f, prev, curr)
	}
	return out
}
