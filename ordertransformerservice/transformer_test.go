package ordertransformerservice

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jarcoal/httpmock"
	"github.com/shadowshot-x/micro-product-go/ordertransformerservice/store"
	"go.uber.org/zap"
)

func TestValidation(t *testing.T) {
	t.Parallel()

	baseOrder := func() store.Order {
		return store.Order{
			OrderId:     "1",
			ProductList: []string{"2", "3"},
			Amount:      100,
			UserEmail:   "abc@example.com",
		}
	}

	baseRules := func() RulesCompilation {
		return RulesCompilation{
			rules: map[string]store.Rules{
				"APAC": {
					Region: "APAC",
					RuleList: []store.Rule{
						{
							AmountFilter: "<200",
							EmailFilter:  "abc@example.com",
						},
					},
				},
			},
		}
	}

	t.Run("all rules pass", func(t *testing.T) {
		t.Parallel()
		order := baseOrder()
		rules := baseRules()
		check, err := validation(order, rules, "APAC")
		if err != nil {
			t.Fatalf("validation returned unexpected error: %v", err)
		}
		if !check {
			t.Fatalf("validation rejected order that should pass: order.Amount=%v, rule.AmountFilter=%q, order.UserEmail=%q, rule.EmailFilter=%q",
				order.Amount, rules.rules["APAC"].RuleList[0].AmountFilter, order.UserEmail, rules.rules["APAC"].RuleList[0].EmailFilter)
		}
	})

	t.Run("amount filter gt rejects low amount", func(t *testing.T) {
		t.Parallel()
		order := baseOrder()
		rules := baseRules()
		rules.rules["APAC"] = store.Rules{
			Region: "APAC",
			RuleList: []store.Rule{
				{AmountFilter: ">200", EmailFilter: "abc@example.com"},
			},
		}
		check, err := validation(order, rules, "APAC")
		if err != nil {
			t.Fatalf("validation returned unexpected error: %v", err)
		}
		if check {
			t.Fatalf("amount filter '>200' should reject order with Amount=%v", order.Amount)
		}
	})

	t.Run("amount filter eq rejects non-equal amount", func(t *testing.T) {
		t.Parallel()
		order := baseOrder()
		rules := baseRules()
		rules.rules["APAC"] = store.Rules{
			Region: "APAC",
			RuleList: []store.Rule{
				{AmountFilter: "=200", EmailFilter: "abc@example.com"},
			},
		}
		check, err := validation(order, rules, "APAC")
		if err != nil {
			t.Fatalf("validation returned unexpected error: %v", err)
		}
		if check {
			t.Fatalf("amount filter '=200' should reject order with Amount=%v", order.Amount)
		}
	})

	t.Run("amount filter lt rejects over-limit", func(t *testing.T) {
		t.Parallel()
		order := baseOrder()
		rules := baseRules()
		rules.rules["APAC"] = store.Rules{
			Region: "APAC",
			RuleList: []store.Rule{
				{AmountFilter: "<10", EmailFilter: "abc@example.com"},
			},
		}
		check, err := validation(order, rules, "APAC")
		if err != nil {
			t.Fatalf("validation returned unexpected error: %v", err)
		}
		if check {
			t.Fatalf("amount filter '<10' should reject order with Amount=%v", order.Amount)
		}
	})

	t.Run("email filter rejects mismatched email", func(t *testing.T) {
		t.Parallel()
		order := baseOrder()
		rules := baseRules()
		rules.rules["APAC"] = store.Rules{
			Region: "APAC",
			RuleList: []store.Rule{
				{AmountFilter: "<200", EmailFilter: "wrong@example.com"},
			},
		}
		check, err := validation(order, rules, "APAC")
		if err != nil {
			t.Fatalf("validation returned unexpected error: %v", err)
		}
		if check {
			t.Fatalf("email filter %q should reject order with UserEmail=%q",
				rules.rules["APAC"].RuleList[0].EmailFilter, order.UserEmail)
		}
	})

	t.Run("blacklist rejects matching product", func(t *testing.T) {
		t.Parallel()
		order := baseOrder()
		rules := baseRules()
		rules.rules["APAC"] = store.Rules{
			Region: "APAC",
			RuleList: []store.Rule{
				{AmountFilter: "<200", EmailFilter: "abc@example.com", BlacklistProduct: []string{"2"}},
			},
		}
		check, err := validation(order, rules, "APAC")
		if err != nil {
			t.Fatalf("validation returned unexpected error: %v", err)
		}
		if check {
			t.Fatalf("blacklist %v should reject order with ProductList=%v",
				rules.rules["APAC"].RuleList[0].BlacklistProduct, order.ProductList)
		}
	})

	t.Run("blacklist allows non-matching product", func(t *testing.T) {
		t.Parallel()
		order := baseOrder()
		rules := baseRules()
		rules.rules["APAC"] = store.Rules{
			Region: "APAC",
			RuleList: []store.Rule{
				{AmountFilter: "<200", EmailFilter: "abc@example.com", BlacklistProduct: []string{"99"}},
			},
		}
		check, err := validation(order, rules, "APAC")
		if err != nil {
			t.Fatalf("validation returned unexpected error: %v", err)
		}
		if !check {
			t.Fatalf("blacklist %v should NOT reject order with ProductList=%v",
				rules.rules["APAC"].RuleList[0].BlacklistProduct, order.ProductList)
		}
	})

	t.Run("malformed amount filter returns error", func(t *testing.T) {
		t.Parallel()
		order := baseOrder()
		rules := baseRules()
		rules.rules["APAC"] = store.Rules{
			Region: "APAC",
			RuleList: []store.Rule{
				{AmountFilter: ">>>>"},
			},
		}
		_, err := validation(order, rules, "APAC")
		if err == nil {
			t.Fatal("validation should return error for malformed AmountFilter '>>>>'")
		}
	})

	t.Run("empty rules pass everything", func(t *testing.T) {
		t.Parallel()
		order := baseOrder()
		rules := RulesCompilation{
			rules: map[string]store.Rules{
				"APAC": {Region: "APAC", RuleList: []store.Rule{{}}},
			},
		}
		check, err := validation(order, rules, "APAC")
		if err != nil {
			t.Fatalf("validation returned unexpected error: %v", err)
		}
		if !check {
			t.Fatal("empty rule (no filters set) should pass all orders")
		}
	})
}

func TestParser(t *testing.T) {
	t.Parallel()

	t.Run("valid fixtures in temp dirs", func(t *testing.T) {
		t.Parallel()
		orderDir := t.TempDir()
		rulesDir := t.TempDir()

		orderJSON := `{
			"region": "APAC",
			"orderlist": [{
				"orderid": "1",
				"amount": 33.44,
				"useremail": "abc@example.com",
				"create_at": ""
			}]
		}`
		if err := os.WriteFile(orderDir+"/apacOrder.json", []byte(orderJSON), 0644); err != nil {
			t.Fatalf("failed to write order fixture: %v", err)
		}

		ruleYAML := `region: APAC
rulelist:
  - amountfilter: "<18000"
`
		if err := os.WriteFile(rulesDir+"/apacDirective.yaml", []byte(ruleYAML), 0644); err != nil {
			t.Fatalf("failed to write rule fixture: %v", err)
		}

		oc, rc, err := parser(orderDir+"/", rulesDir+"/")
		if err != nil {
			t.Fatalf("parser returned unexpected error: %v", err)
		}

		if oc.APAC.Region != "APAC" {
			t.Errorf("OrderCompilation.APAC.Region: got %q, want %q", oc.APAC.Region, "APAC")
		}
		if len(oc.APAC.OrderList) != 1 {
			t.Fatalf("OrderCompilation.APAC.OrderList length: got %d, want 1", len(oc.APAC.OrderList))
		}
		if oc.APAC.OrderList[0].OrderId != "1" {
			t.Errorf("APAC order[0].OrderId: got %q, want %q", oc.APAC.OrderList[0].OrderId, "1")
		}
		if oc.APAC.OrderList[0].Amount != 33.44 {
			t.Errorf("APAC order[0].Amount: got %v, want %v", oc.APAC.OrderList[0].Amount, 33.44)
		}

		apacRules, ok := rc.rules["APAC"]
		if !ok {
			t.Fatal("RulesCompilation missing key 'APAC'")
		}
		if apacRules.Region != "APAC" {
			t.Errorf("rules[APAC].Region: got %q, want %q", apacRules.Region, "APAC")
		}
		if len(apacRules.RuleList) != 1 {
			t.Fatalf("rules[APAC].RuleList length: got %d, want 1", len(apacRules.RuleList))
		}
		if apacRules.RuleList[0].AmountFilter != "<18000" {
			t.Errorf("rules[APAC].RuleList[0].AmountFilter: got %q, want %q", apacRules.RuleList[0].AmountFilter, "<18000")
		}
	})

	t.Run("non-existent order directory", func(t *testing.T) {
		t.Parallel()
		rulesDir := t.TempDir()
		_, _, err := parser("/nonexistent-path-for-test/", rulesDir+"/")
		if err == nil {
			t.Fatal("parser should return error for non-existent order directory")
		}
	})

	t.Run("non-existent rules directory", func(t *testing.T) {
		t.Parallel()
		orderDir := t.TempDir()
		orderJSON := `{"region": "APAC", "orderlist": []}`
		if err := os.WriteFile(orderDir+"/orders.json", []byte(orderJSON), 0644); err != nil {
			t.Fatalf("failed to write fixture: %v", err)
		}
		_, _, err := parser(orderDir+"/", "/nonexistent-path-for-test/")
		if err == nil {
			t.Fatal("parser should return error for non-existent rules directory")
		}
	})

	t.Run("malformed JSON in order file", func(t *testing.T) {
		t.Parallel()
		orderDir := t.TempDir()
		rulesDir := t.TempDir()
		if err := os.WriteFile(orderDir+"/bad.json", []byte("{not json"), 0644); err != nil {
			t.Fatalf("failed to write fixture: %v", err)
		}
		ruleYAML := `region: APAC
rulelist:
  - amountfilter: "<100"
`
		if err := os.WriteFile(rulesDir+"/directive.yaml", []byte(ruleYAML), 0644); err != nil {
			t.Fatalf("failed to write fixture: %v", err)
		}
		_, _, err := parser(orderDir+"/", rulesDir+"/")
		if err == nil {
			t.Fatal("parser should return error for malformed JSON")
		}
	})
}

func TestParserWithRepoFixtures(t *testing.T) {
	t.Parallel()

	orderDir := "./json_store/"
	rulesDir := "./region_rules/"

	if _, err := os.Stat(orderDir); os.IsNotExist(err) {
		t.Skip("repo fixture directories not found (test must run from ordertransformerservice/)")
	}

	oc, rc, err := parser(orderDir, rulesDir)
	if err != nil {
		t.Fatalf("parser failed with repo fixtures: %v", err)
	}

	// All fixture order files have region: "APAC" in their content, so parser
	// classifies all of them as APAC (last file wins). EU/NA/SA remain empty.
	if oc.APAC.Region != "APAC" {
		t.Errorf("APAC orders region: got %q, want %q", oc.APAC.Region, "APAC")
	}
	if len(oc.APAC.OrderList) == 0 {
		t.Error("APAC orders: expected non-empty OrderList from fixtures")
	}
	for i, order := range oc.APAC.OrderList {
		if order.OrderId == "" {
			t.Errorf("APAC order[%d].OrderId is empty", i)
		}
		if order.Amount == 0 {
			t.Errorf("APAC order[%d].Amount is zero", i)
		}
		// ProductList is nil due to the "poductlist" typo in fixture JSON
		if order.ProductList != nil {
			t.Errorf("APAC order[%d].ProductList: got %v, want nil (fixture uses 'poductlist' key)", i, order.ProductList)
		}
	}

	// All rule fixture files also have region: APAC, so only APAC key is populated
	apacRules, ok := rc.rules["APAC"]
	if !ok {
		t.Fatal("rules compilation missing 'APAC' key")
	}
	if apacRules.Region != "APAC" {
		t.Errorf("rules[APAC].Region: got %q, want %q", apacRules.Region, "APAC")
	}
	if len(apacRules.RuleList) == 0 {
		t.Error("rules[APAC].RuleList is empty")
	}
}

// httpmock replaces http.DefaultTransport globally, so these subtests
// must NOT run in parallel with each other.
func TestProcessOrderTransformation(t *testing.T) {
	t.Run("empty order list", func(t *testing.T) {
		httpmock.Activate()
		defer httpmock.DeactivateAndReset()

		httpmock.RegisterResponder("POST", "https://httpbin.org/post", func(req *http.Request) (*http.Response, error) {
			return httpmock.NewJsonResponse(200, "200 OK")
		})

		resp, err := processOrderTransformation([]store.Order{})
		if err != nil {
			t.Fatalf("processOrderTransformation returned unexpected error: %v", err)
		}
		if !strings.Contains(resp, "200 OK") {
			t.Errorf("response body: got %q, want to contain %q", resp, "200 OK")
		}
	})

	t.Run("with actual orders", func(t *testing.T) {
		httpmock.Activate()
		defer httpmock.DeactivateAndReset()

		httpmock.RegisterResponder("POST", "https://httpbin.org/post", func(req *http.Request) (*http.Response, error) {
			return httpmock.NewJsonResponse(200, map[string]string{"status": "received"})
		})

		orders := []store.Order{
			{OrderId: "1", Amount: 50, UserEmail: "test@example.com"},
			{OrderId: "2", Amount: 75, UserEmail: "test2@example.com"},
		}
		resp, err := processOrderTransformation(orders)
		if err != nil {
			t.Fatalf("processOrderTransformation returned unexpected error: %v", err)
		}
		if !strings.Contains(resp, "received") {
			t.Errorf("response body: got %q, want to contain %q", resp, "received")
		}

		callCount := httpmock.GetTotalCallCount()
		if callCount != 1 {
			t.Errorf("expected exactly 1 HTTP call, got %d", callCount)
		}
	})

	t.Run("http error", func(t *testing.T) {
		httpmock.Activate()
		defer httpmock.DeactivateAndReset()

		httpmock.RegisterResponder("POST", "https://httpbin.org/post", func(req *http.Request) (*http.Response, error) {
			return nil, fmt.Errorf("simulated network error")
		})

		_, err := processOrderTransformation([]store.Order{})
		if err == nil {
			t.Fatal("processOrderTransformation should return error on HTTP failure")
		}
	})
}

// httpmock is global; do not parallelize with other httpmock tests.
func TestTransformerHandler(t *testing.T) {
	orderDir := "./json_store/"
	rulesDir := "./region_rules/"

	if _, err := os.Stat(orderDir); os.IsNotExist(err) {
		t.Skip("repo fixture directories not found (test must run from ordertransformerservice/)")
	}

	log, _ := zap.NewProduction()
	defer log.Sync()

	t.Run("success with repo fixtures", func(t *testing.T) {
		httpmock.Activate()
		defer httpmock.DeactivateAndReset()

		httpmock.RegisterResponder("POST", "https://httpbin.org/post", func(req *http.Request) (*http.Response, error) {
			return httpmock.NewJsonResponse(200, "200 OK")
		})

		ctrl := &TransformerController{
			logger:           log,
			Store_json_dir:   orderDir,
			Region_rules_dir: rulesDir,
		}

		req := httptest.NewRequest("GET", "/transformer/transform", nil)
		rr := httptest.NewRecorder()
		ctrl.TransformerHandler(rr, req)

		if rr.Code != http.StatusOK {
			t.Errorf("status code: got %d, want %d", rr.Code, http.StatusOK)
		}
		body := rr.Body.String()
		if !strings.Contains(body, "Files Parsed and Validated") {
			t.Errorf("response body: got %q, want to contain %q", body, "Files Parsed and Validated")
		}
	})

	t.Run("bad order directory returns 500", func(t *testing.T) {
		ctrl := &TransformerController{
			logger:           log,
			Store_json_dir:   "/nonexistent-test-dir/",
			Region_rules_dir: rulesDir,
		}

		req := httptest.NewRequest("GET", "/transformer/transform", nil)
		rr := httptest.NewRecorder()
		ctrl.TransformerHandler(rr, req)

		if rr.Code != http.StatusInternalServerError {
			t.Errorf("status code: got %d, want %d", rr.Code, http.StatusInternalServerError)
		}
		body := rr.Body.String()
		if !strings.Contains(body, "Error Parsing Files and rules") {
			t.Errorf("response body: got %q, want to contain %q", body, "Error Parsing Files and rules")
		}
	})
}
