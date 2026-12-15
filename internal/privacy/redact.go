// Package privacy provides redaction, cache-control, and retention helpers
// for GEO Sentinel telemetry and API surfaces.
package privacy

import (
	"regexp"
	"strings"
)

var (
	latLonPairRe = regexp.MustCompile(`(?i)("?(?:lat(?:itude)?|lon(?:gitude)?|lng)"?\s*[:=]\s*)-?\d+(?:\.\d+)?`)
	coordPairRe  = regexp.MustCompile(`(?i)("?(?:coordinates?|position|point)"?\s*[:=]\s*\[?\s*)-?\d+(?:\.\d+)?\s*,\s*-?\d+(?:\.\d+)?`)
	msisdnRe     = regexp.MustCompile(`(?i)("?(?:msisdn|phone(?:_?number)?|mobile)"?\s*[:=]\s*"?)(\+?\d{8,15})`)
	tokenRe      = regexp.MustCompile(`(?i)("?(?:token|access_token|refresh_token|authorization|bearer|api[_-]?key|session)"?\s*[:=]\s*"?(?:Bearer\s+)?)([A-Za-z0-9\-._~+/]+=*)`)
	bearerHdrRe  = regexp.MustCompile(`(?i)(Bearer\s+)([A-Za-z0-9\-._~+/]+=*)`)
)

const redacted = "[REDACTED]"

// RedactString strips latitude/longitude, MSISDN, and token-like secrets from text.
func RedactString(s string) string {
	if s == "" {
		return s
	}
	out := s
	out = latLonPairRe.ReplaceAllString(out, `${1}`+redacted)
	out = coordPairRe.ReplaceAllString(out, `${1}`+redacted+","+redacted)
	out = msisdnRe.ReplaceAllString(out, `${1}`+redacted)
	out = tokenRe.ReplaceAllString(out, `${1}`+redacted)
	out = bearerHdrRe.ReplaceAllString(out, `${1}`+redacted)
	return out
}

// SensitiveKeys are map/object keys whose values should always be redacted.
var SensitiveKeys = map[string]struct{}{
	"lat":            {},
	"latitude":       {},
	"lon":            {},
	"lng":            {},
	"longitude":      {},
	"coordinates":    {},
	"position":       {},
	"msisdn":         {},
	"phone":          {},
	"phone_number":   {},
	"mobile":         {},
	"token":          {},
	"access_token":   {},
	"refresh_token":  {},
	"authorization":  {},
	"api_key":        {},
	"apikey":         {},
	"session":        {},
	"session_token":  {},
	"device_token":   {},
	"signature":      {},
}

// RedactMap returns a shallow copy with sensitive keys replaced by [REDACTED].
// Nested maps are walked; slices of maps are walked element-wise.
func RedactMap(in map[string]any) map[string]any {
	if in == nil {
		return nil
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		lk := strings.ToLower(k)
		if _, ok := SensitiveKeys[lk]; ok {
			out[k] = redacted
			continue
		}
		out[k] = redactValue(v)
	}
	return out
}

func redactValue(v any) any {
	switch t := v.(type) {
	case string:
		return RedactString(t)
	case map[string]any:
		return RedactMap(t)
	case []any:
		cp := make([]any, len(t))
		for i, item := range t {
			cp[i] = redactValue(item)
		}
		return cp
	default:
		return v
	}
}
