package middleware

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	"vihi-search-service/internal/config"
)

// Context key for user ID
type contextKey string

const userIDKey contextKey = "user_id"

// Headers set by the gateway after JWT validation
const (
	HeaderUserID        = "X-User-ID"
	HeaderAuthenticated = "X-Authenticated"
)

// Headers for service-to-service communication
const (
	HeaderServiceName = "X-Service-Name" // Name of the calling service
)

// NewAuthInterceptor creates an auth interceptor that extracts user ID from headers
// and validates internal endpoints for service-to-service calls
func NewAuthInterceptor(cfg *config.Config) connect.UnaryInterceptorFunc {
	return func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			procedure := req.Spec().Procedure

			// Check if this is an internal-only endpoint (service-to-service only)
			if cfg.Service.InternalEndpoints[procedure] {
				// Internal endpoint - validate service header
				serviceName := req.Header().Get(HeaderServiceName)
				if serviceName == "" {
					return nil, connect.NewError(
						connect.CodePermissionDenied,
						errors.New("internal endpoint - service header required"),
					)
				}

				// Block if request has gateway auth headers (means it came via gateway routing)
				// Gateway auth headers indicate the request was routed through the gateway
				// Internal endpoints should only be accessible via direct service-to-service calls
				userID := req.Header().Get(HeaderUserID)
				authenticated := req.Header().Get(HeaderAuthenticated)
				if userID != "" || authenticated != "" {
					return nil, connect.NewError(
						connect.CodePermissionDenied,
						errors.New("internal endpoint - cannot be accessed via gateway"),
					)
				}

				// Internal endpoint - skip user authentication
				// Service-to-service calls don't need user context
				return next(ctx, req)
			}

			// All other endpoints - extract user ID from header (set by gateway after JWT validation)
			// The gateway validates the JWT token and passes the user ID in X-User-ID header
			userID := req.Header().Get(HeaderUserID)

			// Store in context if present (for personalization)
			if userID != "" {
				ctx = context.WithValue(ctx, userIDKey, userID)
			}

			return next(ctx, req)
		}
	}
}

// GetUserIDFromContext retrieves the user ID from context
func GetUserIDFromContext(ctx context.Context) string {
	if userID, ok := ctx.Value(userIDKey).(string); ok {
		return userID
	}
	return ""
}
