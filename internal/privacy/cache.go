package privacy

// Cache-Control header values for privacy-sensitive GEO responses.
const (
	// CacheControlNoStore forbids shared and private caches from storing the response.
	CacheControlNoStore = "no-store"

	// CacheControlNoStoreNoCache combines no-store with no-cache and must-revalidate
	// for live location and session-bearing responses.
	CacheControlNoStoreNoCache = "no-store, no-cache, must-revalidate, private"

	// CacheControlPrivateShort allows a short private cache for non-location metadata.
	CacheControlPrivateShort = "private, max-age=60"

	// HeaderCacheControl is the standard Cache-Control header name.
	HeaderCacheControl = "Cache-Control"

	// HeaderPragma accompanies no-store for legacy HTTP/1.0 intermediaries.
	HeaderPragma = "Pragma"

	// PragmaNoCache is the legacy no-cache pragma value.
	PragmaNoCache = "no-cache"
)
