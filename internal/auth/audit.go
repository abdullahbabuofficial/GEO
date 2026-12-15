package auth

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"time"
)

// ComputeAuditEventHash deterministically computes the SHA-256 chain hash for an audit event.
// CreatedAt is normalized to UTC microsecond precision to match PostgreSQL TIMESTAMPTZ storage.
func ComputeAuditEventHash(prevHash []byte, evt AuditEvent) []byte {
	metaBytes := []byte("{}")
	if len(evt.Metadata) > 0 {
		if b, err := json.Marshal(evt.Metadata); err == nil {
			metaBytes = b
		}
	}
	ts := evt.CreatedAt.UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano)

	h := sha256.New()
	h.Write(prevHash)
	h.Write([]byte("|"))
	h.Write([]byte(evt.OwnerID))
	h.Write([]byte("|"))
	h.Write([]byte(evt.Actor))
	h.Write([]byte("|"))
	h.Write([]byte(evt.Action))
	h.Write([]byte("|"))
	h.Write([]byte(evt.ResourceType))
	h.Write([]byte("|"))
	h.Write([]byte(evt.ResourceID))
	h.Write([]byte("|"))
	h.Write(metaBytes)
	h.Write([]byte("|"))
	h.Write([]byte(ts))
	return h.Sum(nil)
}

// VerifyAuditChain checks hash integrity and prev_hash linkage for events ordered oldest-first.
// When includesGenesis is true, the first event must have an empty PrevHash.
func VerifyAuditChain(eventsAsc []AuditEvent, includesGenesis bool) bool {
	if len(eventsAsc) == 0 {
		return true
	}
	if includesGenesis && len(eventsAsc[0].PrevHash) != 0 {
		return false
	}
	for i := range eventsAsc {
		ev := eventsAsc[i]
		expected := ComputeAuditEventHash(ev.PrevHash, ev)
		if !bytes.Equal(ev.Hash, expected) {
			return false
		}
		if i > 0 && !bytes.Equal(ev.PrevHash, eventsAsc[i-1].Hash) {
			return false
		}
	}
	return true
}
