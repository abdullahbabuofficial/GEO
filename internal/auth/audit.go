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

// VerifyAuditPage turns a newest-first fetch of at most limit+1 rows into the
// page that is returned and a verification of that page only.
//
// The extra row, when the fetch returned limit+1, is a truncation probe. The
// oldest returned row must still link to that probe, so clearing its PrevHash
// and recomputing the page cannot look like genesis. includesGenesis is true
// only when nothing was truncated and the oldest returned row has an empty
// PrevHash. A retained chain whose predecessor was purged stays internally
// valid and is not treated as genesis.
func VerifyAuditPage(fetchedDesc []AuditEvent, limit int) (page []AuditEvent, nextCursor int64, includesGenesis bool, valid bool) {
	truncated := limit > 0 && len(fetchedDesc) > limit
	var probe *AuditEvent
	if truncated {
		probeCopy := fetchedDesc[limit]
		probe = &probeCopy
		page = append([]AuditEvent(nil), fetchedDesc[:limit]...)
		if len(page) > 0 {
			nextCursor = page[len(page)-1].ID
		}
	} else if len(fetchedDesc) > 0 {
		page = append([]AuditEvent(nil), fetchedDesc...)
	}
	if len(page) == 0 {
		return page, 0, false, true
	}
	asc := make([]AuditEvent, len(page))
	for i := range page {
		asc[len(page)-1-i] = page[i]
	}
	oldest := asc[0]
	includesGenesis = !truncated && len(oldest.PrevHash) == 0
	valid = VerifyAuditChain(asc, includesGenesis)
	if truncated && valid && !bytes.Equal(oldest.PrevHash, probe.Hash) {
		valid = false
	}
	return page, nextCursor, includesGenesis, valid
}

// ChainStatus reports how much of the hash chain the returned page proves.
// events are newest-first. A page that does not contain the genesis row is
// unverified even when the rows it does contain are internally consistent.
func ChainStatus(eventsNewestFirst []AuditEvent, valid bool) string {
	if len(eventsNewestFirst) == 0 {
		return "empty"
	}
	if !valid {
		return "integrity_failed"
	}
	oldest := eventsNewestFirst[len(eventsNewestFirst)-1]
	if len(oldest.PrevHash) == 0 {
		return "verified"
	}
	return "unverified"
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
