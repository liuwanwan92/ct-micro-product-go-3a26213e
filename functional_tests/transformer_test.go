//go:build integration
// +build integration

package tests

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jarcoal/httpmock"
	"github.com/shadowshot-x/micro-product-go/ordertransformerservice"
	"go.uber.org/zap"
)

// newTestController creates a TransformerController pointed at the repo
// fixture directories.  Each call returns a fresh controller so tests
// never share mutable state.
func newTestController(t *testing.T) *ordertransformerservice.TransformerController {
	t.Helper()
	log, _ := zap.NewProduction()
	t.Cleanup(func() { log.Sync() })

	ctrl := ordertransformerservice.NewTransformerController(log)
	ctrl.Store_json_dir = "../ordertransformerservice/json_store/"
	ctrl.Region_rules_dir = "../ordertransformerservice/region_rules/"
	return ctrl
}

// registerHTTPBinMock activates httpmock and registers a 200 OK responder
// for httpbin.org/post.  Cleanup is registered via t.Cleanup.
func registerHTTPBinMock(t *testing.T) {
	t.Helper()
	httpmock.Activate()
	t.Cleanup(func() { httpmock.DeactivateAndReset() })

	httpmock.RegisterResponder("POST", "https://httpbin.org/post",
		func(req *http.Request) (*http.Response, error) {
			return httpmock.NewJsonResponse(200, map[string]string{"status": "ok"})
		},
	)
}

// ---------------------------------------------------------------------------
// Functional (integration) tests — exercise the full chain from HTTP handler
// to the mocked external POST call.
// ---------------------------------------------------------------------------

func TestTransformerHandlerEndToEnd(t *testing.T) {
	registerHTTPBinMock(t)
	ctrl := newTestController(t)

	req, err := http.NewRequest("GET", "/transformer/transform", nil)
	if err != nil {
		t.Fatalf("[setup] create request: %v", err)
	}

	rw := httptest.NewRecorder()
	handler := http.HandlerFunc(ctrl.TransformerHandler)
	handler.ServeHTTP(rw, req)

	body := rw.Body.String()
	want := "Files Parsed and Validated"
	if !strings.Contains(body, want) {
		t.Errorf("[contract:body] want body containing %q, got: %s", want, body)
	}
}

func TestTransformerHandlerStatusContract(t *testing.T) {
	registerHTTPBinMock(t)
	ctrl := newTestController(t)

	req, err := http.NewRequest("GET", "/transformer/transform", nil)
	if err != nil {
		t.Fatalf("[setup] create request: %v", err)
	}

	rw := httptest.NewRecorder()
	handler := http.HandlerFunc(ctrl.TransformerHandler)
	handler.ServeHTTP(rw, req)

	if rw.Code != http.StatusOK {
		t.Errorf("[contract:status] want %d, got %d (body: %s)",
			http.StatusOK, rw.Code, rw.Body.String())
	}
}

func TestTransformerHandlerBodyContainsFilteredOrders(t *testing.T) {
	registerHTTPBinMock(t)
	ctrl := newTestController(t)

	req, err := http.NewRequest("GET", "/transformer/transform", nil)
	if err != nil {
		t.Fatalf("[setup] create request: %v", err)
	}

	rw := httptest.NewRecorder()
	handler := http.HandlerFunc(ctrl.TransformerHandler)
	handler.ServeHTTP(rw, req)

	body := rw.Body.String()

	// After fixing fixtures, APAC order "1" should pass validation.
	// The response body includes fmt.Sprintf("%v", filteredFiles).
	if !strings.Contains(body, "Files Parsed and Validated") {
		t.Errorf("[contract:body] missing success prefix in: %s", body)
	}

	// At least one order should have been filtered through
	if !strings.Contains(body, "abc@example.com") {
		t.Errorf("[contract:body] expected filtered orders to contain 'abc@example.com', got: %s", body)
	}
}

func TestTransformerHandlerRepeatedCallsProduceSameResult(t *testing.T) {
	registerHTTPBinMock(t)
	ctrl := newTestController(t)

	var bodies []string
	for i := 0; i < 3; i++ {
		req, err := http.NewRequest("GET", "/transformer/transform", nil)
		if err != nil {
			t.Fatalf("[setup] create request %d: %v", i, err)
		}
		rw := httptest.NewRecorder()
		handler := http.HandlerFunc(ctrl.TransformerHandler)
		handler.ServeHTTP(rw, req)

		if rw.Code != http.StatusOK {
			t.Fatalf("[contract:status] call %d: want %d, got %d", i, http.StatusOK, rw.Code)
		}
		bodies = append(bodies, rw.Body.String())
	}

	// All calls should produce identical output
	for i := 1; i < len(bodies); i++ {
		if bodies[i] != bodies[0] {
			t.Errorf("[contract:idempotent] call %d differs from call 0:\n  call-0: %s\n  call-%d: %s",
				i, bodies[0], i, bodies[i])
		}
	}
}
