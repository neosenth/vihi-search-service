# Search Service Audit Report

**Date:** 2026-02-05  
**Scope:** vihi-search-service — auth, outbound calls, config, security, and consistency gaps.

---

## 1. Executive Summary

The audit found **one critical bug** (personalization never runs due to context key mismatch), **two auth/header gaps** (ixns GetUserLikes/GetUserBookmarks not forwarding gateway auth headers), and several **improvement items** (cache vs personalization, transport, rate limiting, readiness). The user-service SearchUsers auth forwarding fix is already in place.

---

## 2. Critical Issues

### 2.1 Personalization never runs (context key mismatch) — **BUG**

**Location:** `internal/service/search.go` line 167

**Issue:** The search service checks for authenticated user with:
```go
if userIDStr, ok := ctx.Value("user_id").(string); ok && userIDStr != "" {
```
The auth middleware stores the user ID with a **typed** context key:
```go
const userIDKey contextKey = "user_id"
ctx = context.WithValue(ctx, userIDKey, userID)
```
In Go, `ctx.Value("user_id")` and `ctx.Value(userIDKey)` are **different keys** (different types). So `ctx.Value("user_id")` always returns `nil`, and personalization is **never** applied.

**Fix:** Use the same key as the middleware, e.g. `middleware.GetUserIDFromContext(ctx)` instead of `ctx.Value("user_id").(string)`.

---

### 2.2 Ixns client: GetUserLikes / GetUserBookmarks missing auth headers

**Location:** `internal/client/ixns_client.go`

**Issue:** 
- **GetUserLikes** and **GetUserBookmarks** are **not** internal endpoints in ixns-service; they require gateway auth (X-User-ID, X-Authenticated). The search service calls them without setting these headers, so ixns will reject or fail to resolve the user (GetUserBookmarks gets user **only** from context via headers).
- GetUserLikes passes `user_id` in the request body; ixns handler accepts body or context. Without headers, ixns auth middleware does not set user in context; the handler then uses body user_id — but the middleware may still require X-User-ID for non-internal endpoints, so the call can fail with unauthenticated.
- GetUserBookmarks does **not** take user_id in the body; the handler gets user **only** from `getUserIDFromContext(ctx)`. So without forwarded headers, GetUserBookmarks **always** fails for search-service callers.

**Fix:** In ixns_client, when calling GetUserLikes and GetUserBookmarks, forward gateway auth headers from context (same pattern as user_client.SearchUsers): read user ID from context (e.g. via middleware.GetUserIDFromContext) and set `X-User-ID` and `X-Authenticated: true` on the outgoing request.

**Note:** GetUserEngagementProfile and BatchGetVideoInteractionStates use **internal** endpoint semantics (X-Service-Name). They are correctly configured. BatchGetVideoInteractionStates in ixns expects user from context; when called with only X-Service-Name, context has no user — that is an ixns API design consideration; search currently does not call BatchGetVideoInteractionStates in the personalization path.

---

## 3. High / Medium Issues

### 3.1 Cache key ignores user identity

**Location:** `internal/cache/redis.go` — `getSearchKey(query, types)`

**Issue:** Cache key is `prefix:search:{query}:{types}`. It does **not** include user_id. So:
- All users share the same cached result for a given query and types.
- When there is a cache hit, the handler returns the cached response **before** personalization runs (see flow in `search.go`: cache hit returns at line 94; personalization runs only after cache miss and upstream fetch). So personalized results are **never** served on cache hit.

**Recommendation:** Either:
- Do not cache when the request is authenticated (e.g. when user_id is in context), so authenticated users always get personalized results; or
- Document that cache is best-effort and may serve non-personalized results on cache hit; or
- Introduce a per-user cache key for authenticated requests (with TTL/size limits to avoid explosion).

---

### 3.2 Ixns client uses plain HTTP client (no HTTP/2)

**Location:** `internal/client/ixns_client.go` — `NewIxnsClient`

**Issue:** User and video clients use `newHTTP2Client(cfg.Timeout)` (h2c). Ixns client uses `&http.Client{Timeout: cfg.Timeout}`. Connect/gRPC typically prefers HTTP/2. In environments where the ixns service expects HTTP/2, the ixns client may fail or fall back to HTTP/1.1 in a way that is not desired.

**Recommendation:** Use the same transport as user/video clients for consistency: `newHTTP2Client(cfg.Timeout)` (and ensure `internal/client/transport.go` is used by ixns client, or factor a shared transport).

---

### 3.3 No rate limiting

**Location:** Service-wide

**Issue:** There is no per-user or per-IP rate limiting on Search or SearchAutocomplete. A single client can issue unlimited requests and stress upstream services (user, video, ixns) and Redis.

**Recommendation:** Add rate limiting (e.g. per X-User-ID when present, else per IP or connection) at gateway or in search-service middleware, with configurable limits.

---

### 3.4 Ready endpoint does not check dependencies

**Location:** `cmd/server/main.go` — `/ready` handler

**Issue:** The ready handler always returns 200 with "Ready" and does not actually check user-service, video-service, or Redis. A pod could be marked ready while dependencies are unreachable.

**Recommendation:** Optionally add lightweight dependency checks (e.g. ping or short timeout call to one upstream) and return 503 if critical dependencies are down, so orchestrators do not send traffic to an instance that cannot serve requests.

---

## 4. Lower-Priority / Consistency

### 4.1 Video client: optional auth forwarding (future-proofing)

**Location:** `internal/client/video_client.go`

**Issue:** SearchVideos and SearchHashtags do not set any headers. Currently video-service allows these RPCs without auth (optional user in context). If video-service later requires auth for these procedures, search would see the same class of failure as with user-service SearchUsers before the fix.

**Recommendation:** Consider forwarding X-User-ID (and X-Authenticated) when present in context, for consistency and future compatibility, unless video-service explicitly documents that these endpoints must remain unauthenticated.

---

### 4.2 InternalEndpoints empty

**Location:** `internal/config/config.go` — `Service.InternalEndpoints: make(map[string]bool)`

**Issue:** Search service has no internal-only procedures configured. If you later add internal RPCs (e.g. for other services to call), they should be listed here and the middleware will enforce X-Service-Name.

**Recommendation:** No change until internal procedures exist; keep in mind when adding new RPCs.

---

### 4.3 Autocomplete: RecordSearch uses context.Background()

**Location:** `internal/service/search.go` — recording search for autocomplete

**Issue:** `go func() { _ = s.autocomplete.RecordSearch(context.Background(), query) }()` detaches from request context. This is often intentional for fire-and-forget, but the background context has no timeout; if Redis is slow, the goroutine can linger.

**Recommendation:** Consider a short timeout or a dedicated context with a few seconds timeout for the recording call, to avoid leaking goroutines on Redis issues.

---

## 5. Summary Table

| # | Category        | Issue                                      | Severity  | Fix location / action                    |
|---|-----------------|--------------------------------------------|-----------|------------------------------------------|
| 1 | Auth / context  | Personalization never runs (context key)   | Critical  | `service/search.go` use middleware helper |
| 2 | Auth / headers  | Ixns GetUserLikes/GetUserBookmarks no auth | High      | `client/ixns_client.go` forward headers   |
| 3 | Cache           | Cache key has no user; no personalization on hit | Medium | Cache policy or skip cache when auth’d   |
| 4 | Transport       | Ixns client not using HTTP/2               | Medium    | `client/ixns_client.go` use h2c client  |
| 5 | Resilience      | No rate limiting                           | Medium    | Middleware or gateway                    |
| 6 | Resilience      | Ready does not check dependencies          | Low       | `main.go` ready handler                  |
| 7 | Consistency     | Video client could forward auth             | Low       | `client/video_client.go` (optional)      |
| 8 | Config          | InternalEndpoints empty                    | Info      | N/A until internal RPCs added           |
| 9 | Async           | RecordSearch with Background context       | Low       | Optional timeout for record call          |

---

## 6. Recommended Fix Order

1. **Immediate:** Fix personalization context key in `search.go` (use `middleware.GetUserIDFromContext(ctx)`).
2. **Immediate:** Forward auth headers in ixns_client for GetUserLikes and GetUserBookmarks when user is in context.
3. **Short term:** Align ixns client transport with user/video (HTTP/2).
4. **Short term:** Decide cache vs personalization policy and document or implement (e.g. skip cache when authenticated).
5. **Backlog:** Rate limiting, readiness checks, optional video auth forwarding, RecordSearch context.

---

## 7. References

- User-service auth: `vihi-user-service/internal/middleware/auth_interceptor.go` (X-User-ID, X-Authenticated, InternalEndpoints).
- Video-service user client: `vihi-video-service/internal/client/user_client.go` (X-Service-Name for internal GetUser).
- Ixns internal endpoints: `vihi-ixns-service/internal/config/config.go` (GetUserEngagementProfile, BatchGetVideoInteractionStates internal; GetUserLikes, GetUserBookmarks require auth).
