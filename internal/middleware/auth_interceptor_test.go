package middleware

import (
	"context"
	"net/http"
	"testing"

	"connectrpc.com/connect"

	"vihi-search-service/internal/config"
)

type fakeRequest struct {
	connect.AnyRequest
	procedure string
	header    http.Header
}

func (f *fakeRequest) Spec() connect.Spec  { return connect.Spec{Procedure: f.procedure} }
func (f *fakeRequest) Header() http.Header { return f.header }

func runInterceptor(t *testing.T, procedure string, header http.Header) error {
	t.Helper()
	cfg := &config.Config{}
	cfg.Service.InternalEndpoints = map[string]bool{
		"/search.v1.SearchService/GetPopularSearches": true,
	}
	cfg.Service.PublicEndpoints = map[string]bool{}
	cfg.Service.AdminEndpoints = map[string][]string{}

	interceptor := NewAuthInterceptor(cfg)
	next := connect.UnaryFunc(func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		return nil, nil
	})
	_, err := interceptor.WrapUnary(next)(context.Background(), &fakeRequest{procedure: procedure, header: header})
	return err
}

// Regression: GetPopularSearches must accept internal service callers.
// Feed-service's Discover trending-searches client sends only X-Service-Name;
// before this endpoint was registered as internal, the call fell through to the
// protected path and failed Unauthenticated, leaving the rail silently empty.
func TestGetPopularSearchesAcceptsServicePrincipal(t *testing.T) {
	h := http.Header{}
	h.Set(HeaderServiceName, "feed-service")
	if err := runInterceptor(t, "/search.v1.SearchService/GetPopularSearches", h); err != nil {
		t.Fatalf("service principal should be accepted, got: %v", err)
	}
}

func TestGetPopularSearchesRejectsAnonymous(t *testing.T) {
	err := runInterceptor(t, "/search.v1.SearchService/GetPopularSearches", http.Header{})
	if connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("anonymous caller should be PermissionDenied, got: %v", err)
	}
}

func TestGetPopularSearchesRejectsGatewayHeaders(t *testing.T) {
	h := http.Header{}
	h.Set(HeaderServiceName, "feed-service")
	h.Set(HeaderUserID, "some-user")
	if err := runInterceptor(t, "/search.v1.SearchService/GetPopularSearches", h); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("gateway-header caller should be PermissionDenied, got: %v", err)
	}
}

// Search stays protected (requires gateway auth headers).
func TestSearchStillRequiresAuth(t *testing.T) {
	h := http.Header{}
	h.Set(HeaderServiceName, "feed-service")
	if err := runInterceptor(t, "/search.v1.SearchService/Search", h); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("Search without gateway auth should be Unauthenticated, got: %v", err)
	}
}
