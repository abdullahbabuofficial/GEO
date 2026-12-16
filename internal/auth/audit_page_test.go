package auth

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func linkedAuditChain(n int) []AuditEvent {
	var prev []byte
	out := make([]AuditEvent, n)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < n; i++ {
		ev := AuditEvent{
			ID:        int64(i + 1),
			OwnerID:   "owner-1",
			Actor:     "owner",
			Action:    fmt.Sprintf("evt.%d", i+1),
			CreatedAt: base.Add(time.Duration(i) * time.Second),
			Metadata:  map[string]any{},
		}
		ev.PrevHash = append([]byte(nil), prev...)
		ev.Hash = ComputeAuditEventHash(ev.PrevHash, ev)
		prev = ev.Hash
		out[i] = ev
	}
	return out
}

func newestLimitPlusOne(asc []AuditEvent, limit int) []AuditEvent {
	start := 0
	if limit > 0 && len(asc) > limit+1 {
		start = len(asc) - (limit + 1)
	}
	desc := make([]AuditEvent, 0, len(asc)-start)
	for i := len(asc) - 1; i >= start; i-- {
		desc = append(desc, asc[i])
	}
	return desc
}

func TestVerifyAuditPageBoundary(t *testing.T) {
	const limit = 3
	cases := []struct {
		name           string
		n              int
		tamper         bool
		includesGen    bool
		wantValid      bool
		wantLen        int
		wantCursor     bool
		genesisInRange bool
	}{
		{name: "limit-1 with genesis", n: limit - 1, includesGen: true, wantValid: true, wantLen: limit - 1, genesisInRange: true},
		{name: "limit with genesis", n: limit, includesGen: true, wantValid: true, wantLen: limit, genesisInRange: true},
		{name: "limit+1 drops genesis probe", n: limit + 1, includesGen: false, wantValid: true, wantLen: limit, wantCursor: true, genesisInRange: false},
		{name: "limit+2 drops genesis probe", n: limit + 2, includesGen: false, wantValid: true, wantLen: limit, wantCursor: true, genesisInRange: false},
		{name: "tampered row in full window", n: limit, tamper: true, includesGen: true, wantValid: false, wantLen: limit, genesisInRange: true},
		{name: "tampered row in truncated window", n: limit + 2, tamper: true, includesGen: false, wantValid: false, wantLen: limit, wantCursor: true, genesisInRange: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			asc := linkedAuditChain(tc.n)
			if tc.tamper {
				// Tamper a row that remains inside the returned page (a newest row).
				asc[len(asc)-1].Hash[0] ^= 0xff
			}
			fetched := newestLimitPlusOne(asc, limit)
			page, cursor, includesGenesis, valid := VerifyAuditPage(fetched, limit)
			require.Equal(t, tc.includesGen, includesGenesis)
			require.Equal(t, tc.wantValid, valid)
			require.Len(t, page, tc.wantLen)
			if tc.wantCursor {
				require.NotZero(t, cursor)
				require.Equal(t, page[len(page)-1].ID, cursor)
			} else {
				require.Zero(t, cursor)
			}
			oldest := page[len(page)-1]
			require.Equal(t, tc.genesisInRange, len(oldest.PrevHash) == 0)
			wantStatus := "integrity_failed"
			if tc.wantValid && tc.genesisInRange {
				wantStatus = "verified"
			} else if tc.wantValid {
				wantStatus = "unverified"
			}
			require.Equal(t, wantStatus, ChainStatus(page, valid))
		})
	}
}

func TestRetainedChainWithoutGenesisIsUnverified(t *testing.T) {
	const limit = 3
	asc := linkedAuditChain(limit + 1)
	// Drop the genesis row the way retention_purge_audit_events does. The new
	// oldest row still points at the deleted predecessor, and the survivor set
	// fits in one page.
	retained := asc[1:]
	fetched := newestLimitPlusOne(retained, limit)
	require.Len(t, fetched, limit)
	page, cursor, includesGenesis, valid := VerifyAuditPage(fetched, limit)
	require.False(t, includesGenesis)
	require.True(t, valid)
	require.Zero(t, cursor)
	require.NotEmpty(t, page[len(page)-1].PrevHash)
	require.Equal(t, "unverified", ChainStatus(page, valid))
}

func TestTamperedRetainedChainIsIntegrityFailed(t *testing.T) {
	const limit = 3
	asc := linkedAuditChain(limit + 1)
	retained := asc[1:]

	broken := append([]AuditEvent(nil), retained...)
	broken[1].Hash[0] ^= 0xff
	page, _, includesGenesis, valid := VerifyAuditPage(newestLimitPlusOne(broken, limit), limit)
	require.False(t, includesGenesis)
	require.False(t, valid)
	require.Equal(t, "integrity_failed", ChainStatus(page, valid))

	// Drop a middle row. The successor still names the deleted hash, so the
	// gap is not a retention prefix and must not be reported as unverified.
	gapped := []AuditEvent{retained[0], retained[2]}
	page, _, includesGenesis, valid = VerifyAuditPage(newestLimitPlusOne(gapped, limit), limit)
	require.False(t, includesGenesis)
	require.False(t, valid)
	require.Equal(t, "integrity_failed", ChainStatus(page, valid))
}

func TestTruncatedPageCannotForgeGenesis(t *testing.T) {
	const limit = 3
	asc := linkedAuditChain(limit + 2)
	fetched := newestLimitPlusOne(asc, limit)
	require.Greater(t, len(fetched), limit)
	// Rewrite the oldest row that will be returned: empty PrevHash and a
	// matching hash. The discarded probe row still has the real parent hash.
	oldestIdx := limit - 1
	fetched[oldestIdx].PrevHash = nil
	fetched[oldestIdx].Hash = ComputeAuditEventHash(nil, fetched[oldestIdx])
	page, _, includesGenesis, valid := VerifyAuditPage(fetched, limit)
	require.False(t, includesGenesis)
	require.False(t, valid)
	require.Equal(t, "integrity_failed", ChainStatus(page, valid))
}

func TestMemoryStoreAuditPageMatchesBoundary(t *testing.T) {
	ctx := context.Background()
	const limit = 3
	for _, n := range []int{limit - 1, limit, limit + 1, limit + 2} {
		t.Run(fmt.Sprintf("rows_%d", n), func(t *testing.T) {
			store := NewMemoryStore()
			const ownerID = "00000000-0000-4000-8000-0000000000aa"
			for i := 1; i <= n; i++ {
				_, err := store.AppendAuditEvent(ctx, AuditEvent{
					OwnerID: ownerID,
					Actor:   "owner",
					Action:  fmt.Sprintf("evt.%d", i),
				})
				require.NoError(t, err)
			}
			page, cursor, valid, err := store.ListAuditEventsPage(ctx, ownerID, limit, 0)
			require.NoError(t, err)
			require.True(t, valid)
			if n <= limit {
				require.Len(t, page, n)
				require.Zero(t, cursor)
				require.Empty(t, page[len(page)-1].PrevHash)
				require.Equal(t, "verified", ChainStatus(page, valid))
				return
			}
			require.Len(t, page, limit)
			require.NotZero(t, cursor)
			require.NotEmpty(t, page[len(page)-1].PrevHash)
			require.Equal(t, "unverified", ChainStatus(page, valid))

			// The following page reaches genesis.
			rest, cursor2, valid2, err := store.ListAuditEventsPage(ctx, ownerID, limit, cursor)
			require.NoError(t, err)
			require.True(t, valid2)
			require.Zero(t, cursor2)
			require.NotEmpty(t, rest)
			require.Empty(t, rest[len(rest)-1].PrevHash)
			require.Equal(t, "verified", ChainStatus(rest, valid2))
		})
	}
}
