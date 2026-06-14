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

func TestTransformerEndToEnd(t *testing.T) {
	log, _ := zap.NewProduction()
	defer log.Sync()

	transc := ordertransformerservice.NewTransformerController(log)
	transc.Store_json_dir = "../ordertransformerservice/json_store/"
	transc.Region_rules_dir = "../ordertransformerservice/region_rules/"

	httpmock.Activate()
	defer httpmock.DeactivateAndReset()

	httpmock.RegisterResponder("POST", "https://httpbin.org/post", func(req *http.Request) (*http.Response, error) {
		resp, err := httpmock.NewJsonResponse(200, "200 OK")
		if err != nil {
			return httpmock.NewStringResponse(500, "Error Generating Response"), nil
		}
		return resp, nil
	})

	req, err := http.NewRequest("GET", "/transformer/transform", nil)
	if err != nil {
		t.Fatalf("failed to create request: %v", err)
	}

	rr := httptest.NewRecorder()
	h := http.HandlerFunc(transc.TransformerHandler)
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("status code: got %d, want %d. Body: %s", rr.Code, http.StatusOK, rr.Body.String())
	}

	body := rr.Body.String()
	want := "Files Parsed and Validated"
	if !strings.Contains(body, want) {
		t.Errorf("response body missing expected prefix.\n  got:  %q\n  want: contains %q", body, want)
	}

	callCount := httpmock.GetTotalCallCount()
	if callCount != 1 {
		t.Errorf("expected 1 POST to httpbin.org, got %d", callCount)
	}
}
