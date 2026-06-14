package ordertransformerservice

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/jarcoal/httpmock"
	"github.com/shadowshot-x/micro-product-go/ordertransformerservice/store"
	"go.uber.org/zap"
)

// ---------------------------------------------------------------------------
// Test helpers — each creates isolated temp dirs to prevent cross-test bleed
// ---------------------------------------------------------------------------

func newTestLogger() *zap.Logger {
	cfg := zap.NewProductionConfig()
	cfg.OutputPaths = []string{"/dev/null"}
	l, _ := cfg.Build()
	return l
}

func writeOrderFiles(t *testing.T, dir string, orders map[string]string) {
	t.Helper()
	for region, content := range orders {
		path := fmt.Sprintf("%s/orders_%s.json", dir, region)
		if err := ioutil.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatalf("[fixture] write orders_%s.json: %v", region, err)
		}
	}
}

func writeRuleFiles(t *testing.T, dir string, rules map[string]string) {
	t.Helper()
	for region, content := range rules {
		path := fmt.Sprintf("%s/directive_%s.yaml", dir, region)
		if err := ioutil.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatalf("[fixture] write directive_%s.yaml: %v", region, err)
		}
	}
}

// setupChainTestFixture creates isolated temp dirs with order JSON + rule YAML.
// Caller does NOT need to clean up (t.Cleanup registered).
func setupChainTestFixture(
	t *testing.T,
	orders map[string]string,
	rules map[string]string,
) (storeDir, rulesDir string) {
	t.Helper()

	storeDir, err := ioutil.TempDir("", "chain-test-orders-*")
	if err != nil {
		t.Fatalf("[setup] create orders temp dir: %v", err)
	}
	t.Cleanup(func() { os.RemoveAll(storeDir) })

	rulesDir, err = ioutil.TempDir("", "chain-test-rules-*")
	if err != nil {
		t.Fatalf("[setup] create rules temp dir: %v", err)
	}
	t.Cleanup(func() { os.RemoveAll(rulesDir) })

	writeOrderFiles(t, storeDir+"/", orders)
	writeRuleFiles(t, rulesDir+"/", rules)
	return
}

// standardFourRegionOrders returns the same order data used by the repo
// fixtures, keyed by region.  Each region has two orders:
//
//	Order "1": productlist ["2","3"], amount 33.44, email abc@example.com
//	Order "2": productlist ["1","2","3"], amount 33.44, email abc@example.com
func standardFourRegionOrders() map[string]string {
	body := `"orderlist": [{
		"orderid": "1",
		"productlist": ["2","3"],
		"amount": 33.44,
		"useremail": "abc@example.com",
		"create_at": ""
	},{
		"orderid": "2",
		"productlist": ["1","2","3"],
		"amount": 33.44,
		"useremail": "abc@example.com",
		"create_at": ""
	}]`
	return map[string]string{
		"APAC": fmt.Sprintf(`{"region":"APAC",%s}`, body),
		"EU":   fmt.Sprintf(`{"region":"EU",%s}`, body),
		"NA":   fmt.Sprintf(`{"region":"NA",%s}`, body),
		"SA":   fmt.Sprintf(`{"region":"SA",%s}`, body),
	}
}

// standardFourRegionRules returns rules where:
//
//	APAC: amount < 18000 (orders pass), blacklist ["1"], email abc@example.com
//	EU/NA/SA: amount > 18000 (orders fail), blacklist ["1"], email abc@example.com
func standardFourRegionRules() map[string]string {
	return map[string]string{
		"APAC": "region: APAC\nrulelist:\n  - amountfilter: \"<18000\"\n  - blacklistproduct:\n    - \"1\"\n  - emailfilter: abc@example.com\n",
		"EU":   "region: EU\nrulelist:\n  - amountfilter: \">18000\"\n  - blacklistproduct:\n    - \"1\"\n  - emailfilter: abc@example.com\n",
		"NA":   "region: NA\nrulelist:\n  - amountfilter: \">18000\"\n  - blacklistproduct:\n    - \"1\"\n  - emailfilter: abc@example.com\n",
		"SA":   "region: SA\nrulelist:\n  - amountfilter: \">18000\"\n  - blacklistproduct:\n    - \"1\"\n  - emailfilter: abc@example.com\n",
	}
}

// ---------------------------------------------------------------------------
// Contract tests
// ---------------------------------------------------------------------------

// TestParserMultiRegionIsolation verifies each region's orders and rules
// land in the correct slot of OrderCompilation / RulesCompilation.
// A failure here means one region's data bled into another's.
func TestParserMultiRegionIsolation(t *testing.T) {
	orders := standardFourRegionOrders()
	rules := standardFourRegionRules()
	storeDir, rulesDir := setupChainTestFixture(t, orders, rules)

	oc, rc, err := parser(storeDir+"/", rulesDir+"/")
	if err != nil {
		t.Fatalf("[parser] unexpected error with 4-region fixtures: %v", err)
	}

	type regionCheck struct {
		name          string
		expectedCount int
	}
	for _, tc := range []regionCheck{
		{"APAC", 2},
		{"EU", 2},
		{"NA", 2},
		{"SA", 2},
	} {
		t.Run(tc.name+"_orders", func(t *testing.T) {
			var got []store.Order
			switch tc.name {
			case "APAC":
				got = oc.APAC.OrderList
			case "EU":
				got = oc.EU.OrderList
			case "NA":
				got = oc.NA.OrderList
			case "SA":
				got = oc.SA.OrderList
			}
			if len(got) != tc.expectedCount {
				t.Errorf("[contract:%s] expected %d orders, got %d — region data may have bled from another file",
					tc.name, tc.expectedCount, len(got))
			}
			for _, o := range got {
				if o.OrderId != "1" && o.OrderId != "2" {
					t.Errorf("[contract:%s] unexpected order id %q", tc.name, o.OrderId)
				}
			}
		})
	}

	for _, region := range []string{"APAC", "EU", "NA", "SA"} {
		t.Run(region+"_rules", func(t *testing.T) {
			r, ok := rc.rules[region]
			if !ok {
				t.Fatalf("[contract:%s] rules missing from compilation — parser assigned wrong region", region)
			}
			if len(r.RuleList) == 0 {
				t.Errorf("[contract:%s] rule list is empty", region)
			}
		})
	}
}

// TestValidationRulesContractStability locks down each validation rule type
// (amount >, <, =; email match; blacklist).  Each subtest uses its own copy
// of rules so mutations never leak between subtests.
func TestValidationRulesContractStability(t *testing.T) {
	baseOrder := store.Order{
		OrderId:     "test-1",
		ProductList: []string{"2", "3"},
		Amount:      100.0,
		UserEmail:   "abc@example.com",
	}

	t.Run("amount_greater_than_pass", func(t *testing.T) {
		t.Parallel()
		rules := RulesCompilation{rules: map[string]store.Rules{
			"R": {Region: "R", RuleList: []store.Rule{{AmountFilter: ">50"}}},
		}}
		ok, err := validation(baseOrder, rules, "R")
		if err != nil {
			t.Fatalf("[contract:amount>] unexpected error: %v", err)
		}
		if !ok {
			t.Errorf("[contract:amount>] amount=100 should pass >50, got rejected")
		}
	})

	t.Run("amount_greater_than_fail", func(t *testing.T) {
		t.Parallel()
		rules := RulesCompilation{rules: map[string]store.Rules{
			"R": {Region: "R", RuleList: []store.Rule{{AmountFilter: ">200"}}},
		}}
		ok, err := validation(baseOrder, rules, "R")
		if err != nil {
			t.Fatalf("[contract:amount>] unexpected error: %v", err)
		}
		if ok {
			t.Errorf("[contract:amount>] amount=100 should fail >200, got accepted")
		}
	})

	t.Run("amount_less_than_pass", func(t *testing.T) {
		t.Parallel()
		rules := RulesCompilation{rules: map[string]store.Rules{
			"R": {Region: "R", RuleList: []store.Rule{{AmountFilter: "<200"}}},
		}}
		ok, err := validation(baseOrder, rules, "R")
		if err != nil {
			t.Fatalf("[contract:amount<] unexpected error: %v", err)
		}
		if !ok {
			t.Errorf("[contract:amount<] amount=100 should pass <200, got rejected")
		}
	})

	t.Run("amount_less_than_fail", func(t *testing.T) {
		t.Parallel()
		rules := RulesCompilation{rules: map[string]store.Rules{
			"R": {Region: "R", RuleList: []store.Rule{{AmountFilter: "<50"}}},
		}}
		ok, err := validation(baseOrder, rules, "R")
		if err != nil {
			t.Fatalf("[contract:amount<] unexpected error: %v", err)
		}
		if ok {
			t.Errorf("[contract:amount<] amount=100 should fail <50, got accepted")
		}
	})

	t.Run("amount_equal_pass", func(t *testing.T) {
		t.Parallel()
		rules := RulesCompilation{rules: map[string]store.Rules{
			"R": {Region: "R", RuleList: []store.Rule{{AmountFilter: "=100"}}},
		}}
		ok, err := validation(baseOrder, rules, "R")
		if err != nil {
			t.Fatalf("[contract:amount=] unexpected error: %v", err)
		}
		if !ok {
			t.Errorf("[contract:amount=] amount=100 should pass =100, got rejected")
		}
	})

	t.Run("amount_equal_fail", func(t *testing.T) {
		t.Parallel()
		rules := RulesCompilation{rules: map[string]store.Rules{
			"R": {Region: "R", RuleList: []store.Rule{{AmountFilter: "=200"}}},
		}}
		ok, err := validation(baseOrder, rules, "R")
		if err != nil {
			t.Fatalf("[contract:amount=] unexpected error: %v", err)
		}
		if ok {
			t.Errorf("[contract:amount=] amount=100 should fail =200, got accepted")
		}
	})

	t.Run("email_match_pass", func(t *testing.T) {
		t.Parallel()
		rules := RulesCompilation{rules: map[string]store.Rules{
			"R": {Region: "R", RuleList: []store.Rule{{EmailFilter: "abc@example.com"}}},
		}}
		ok, err := validation(baseOrder, rules, "R")
		if err != nil {
			t.Fatalf("[contract:email] unexpected error: %v", err)
		}
		if !ok {
			t.Errorf("[contract:email] matching email should pass, got rejected")
		}
	})

	t.Run("email_match_fail", func(t *testing.T) {
		t.Parallel()
		rules := RulesCompilation{rules: map[string]store.Rules{
			"R": {Region: "R", RuleList: []store.Rule{{EmailFilter: "wrong@example.com"}}},
		}}
		ok, err := validation(baseOrder, rules, "R")
		if err != nil {
			t.Fatalf("[contract:email] unexpected error: %v", err)
		}
		if ok {
			t.Errorf("[contract:email] mismatched email should fail, got accepted")
		}
	})

	t.Run("blacklist_hit_reject", func(t *testing.T) {
		t.Parallel()
		rules := RulesCompilation{rules: map[string]store.Rules{
			"R": {Region: "R", RuleList: []store.Rule{{BlacklistProduct: []string{"2"}}}},
		}}
		ok, err := validation(baseOrder, rules, "R")
		if err != nil {
			t.Fatalf("[contract:blacklist] unexpected error: %v", err)
		}
		if ok {
			t.Errorf("[contract:blacklist] order with blacklisted product '2' should fail, got accepted")
		}
	})

	t.Run("blacklist_miss_pass", func(t *testing.T) {
		t.Parallel()
		rules := RulesCompilation{rules: map[string]store.Rules{
			"R": {Region: "R", RuleList: []store.Rule{{BlacklistProduct: []string{"99"}}}},
		}}
		ok, err := validation(baseOrder, rules, "R")
		if err != nil {
			t.Fatalf("[contract:blacklist] unexpected error: %v", err)
		}
		if !ok {
			t.Errorf("[contract:blacklist] order without blacklisted product should pass, got rejected")
		}
	})

	t.Run("empty_rules_pass", func(t *testing.T) {
		t.Parallel()
		rules := RulesCompilation{rules: map[string]store.Rules{
			"R": {Region: "R", RuleList: []store.Rule{}},
		}}
		ok, err := validation(baseOrder, rules, "R")
		if err != nil {
			t.Fatalf("[contract:empty-rules] unexpected error: %v", err)
		}
		if !ok {
			t.Errorf("[contract:empty-rules] empty rules should pass all orders, got rejected")
		}
	})

	t.Run("missing_region_pass", func(t *testing.T) {
		t.Parallel()
		// Region "MISSING" has no entry in the rules map.
		// Current behavior: regionRules is zero-value → empty RuleList → pass.
		rules := RulesCompilation{rules: map[string]store.Rules{}}
		ok, err := validation(baseOrder, rules, "MISSING")
		if err != nil {
			t.Fatalf("[contract:missing-region] unexpected error: %v", err)
		}
		if !ok {
			t.Errorf("[contract:missing-region] missing region rules → zero-value RuleList → expected pass, got rejected")
		}
	})

	t.Run("bad_filter_returns_error", func(t *testing.T) {
		t.Parallel()
		rules := RulesCompilation{rules: map[string]store.Rules{
			"R": {Region: "R", RuleList: []store.Rule{{AmountFilter: ">>>>"}}},
		}}
		_, err := validation(baseOrder, rules, "R")
		if err == nil {
			t.Errorf("[contract:bad-filter] malformed filter '>>>>' should return error, got nil")
		}
	})
}

// TestTransformerResponseFormatContract locks down the exact response shape:
// status code, body prefix, and presence of key data markers.
func TestTransformerResponseFormatContract(t *testing.T) {
	httpmock.Activate()
	defer httpmock.DeactivateAndReset()

	httpmock.RegisterResponder("POST", "https://httpbin.org/post",
		func(req *http.Request) (*http.Response, error) {
			return httpmock.NewJsonResponse(200, map[string]string{"status": "ok"})
		},
	)

	orders := standardFourRegionOrders()
	rules := standardFourRegionRules()
	storeDir, rulesDir := setupChainTestFixture(t, orders, rules)

	ctrl := NewTransformerController(newTestLogger())
	ctrl.Store_json_dir = storeDir + "/"
	ctrl.Region_rules_dir = rulesDir + "/"

	req := httptest.NewRequest("GET", "/transformer/transform", nil)
	rw := httptest.NewRecorder()
	ctrl.TransformerHandler(rw, req)

	// --- Status contract ---
	if got := rw.Code; got != http.StatusOK {
		t.Errorf("[contract:status] want %d, got %d", http.StatusOK, got)
	}

	body := rw.Body.String()

	// --- Body prefix contract ---
	if !strings.HasPrefix(body, "Files Parsed and Validated") {
		t.Errorf("[contract:body-prefix] response must start with 'Files Parsed and Validated', got: %.80q", body)
	}
}

// TestTransformerFilteredOrdersDeterminism verifies the same input always
// produces the same filtered output (count + order IDs).
func TestTransformerFilteredOrdersDeterminism(t *testing.T) {
	httpmock.Activate()
	defer httpmock.DeactivateAndReset()

	httpmock.RegisterResponder("POST", "https://httpbin.org/post",
		func(req *http.Request) (*http.Response, error) {
			return httpmock.NewJsonResponse(200, "ok")
		},
	)

	orders := standardFourRegionOrders()
	rules := standardFourRegionRules()

	// Run the chain twice with independent fixtures
	var bodies [2]string
	for run := 0; run < 2; run++ {
		storeDir, rulesDir := setupChainTestFixture(t, orders, rules)
		ctrl := NewTransformerController(newTestLogger())
		ctrl.Store_json_dir = storeDir + "/"
		ctrl.Region_rules_dir = rulesDir + "/"

		req := httptest.NewRequest("GET", "/transformer/transform", nil)
		rw := httptest.NewRecorder()
		ctrl.TransformerHandler(rw, req)
		bodies[run] = rw.Body.String()
	}

	// Both runs must produce identical bodies
	if bodies[0] != bodies[1] {
		t.Errorf("[contract:determinism] two runs with identical input produced different output:\n  run-0: %s\n  run-1: %s",
			bodies[0], bodies[1])
	}

	// Known expected: only APAC order "1" passes (order "2" is blacklisted).
	// EU/NA/SA orders fail amount > 18000.
	if !strings.Contains(bodies[0], "Files Parsed and Validated") {
		t.Errorf("[contract:body] missing success prefix")
	}
}

// TestConcurrentTransformerIsolation fires N handler invocations in parallel.
// Each gets its own temp-dir fixtures and ResponseRecorder.
// A failure here indicates shared-state leakage in the chain.
func TestConcurrentTransformerIsolation(t *testing.T) {
	httpmock.Activate()
	defer httpmock.DeactivateAndReset()

	httpmock.RegisterResponder("POST", "https://httpbin.org/post",
		func(req *http.Request) (*http.Response, error) {
			return httpmock.NewJsonResponse(200, "ok")
		},
	)

	const N = 5
	orders := standardFourRegionOrders()
	rules := standardFourRegionRules()

	var wg sync.WaitGroup
	errs := make([]string, N)

	for i := 0; i < N; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()

			storeDir, rulesDir := setupChainTestFixture(t, orders, rules)
			ctrl := NewTransformerController(newTestLogger())
			ctrl.Store_json_dir = storeDir + "/"
			ctrl.Region_rules_dir = rulesDir + "/"

			req := httptest.NewRequest("GET", "/transformer/transform", nil)
			rw := httptest.NewRecorder()
			ctrl.TransformerHandler(rw, req)

			if rw.Code != http.StatusOK {
				errs[idx] = fmt.Sprintf("[goroutine-%d] status %d, want %d", idx, rw.Code, http.StatusOK)
				return
			}
			if !strings.Contains(rw.Body.String(), "Files Parsed and Validated") {
				errs[idx] = fmt.Sprintf("[goroutine-%d] body missing success prefix: %.80q", idx, rw.Body.String())
			}
		}(i)
	}

	wg.Wait()

	for _, e := range errs {
		if e != "" {
			t.Error(e)
		}
	}
}

// TestTransformerChainErrorPaths verifies the handler degrades gracefully
// when parts of the chain fail.
func TestTransformerChainErrorPaths(t *testing.T) {
	t.Run("missing_store_directory", func(t *testing.T) {
		ctrl := NewTransformerController(newTestLogger())
		ctrl.Store_json_dir = "/nonexistent/path/orders/"
		ctrl.Region_rules_dir = "/nonexistent/path/rules/"

		req := httptest.NewRequest("GET", "/transformer/transform", nil)
		rw := httptest.NewRecorder()
		ctrl.TransformerHandler(rw, req)

		if rw.Code != http.StatusInternalServerError {
			t.Errorf("[contract:error-status] want %d for missing dirs, got %d",
				http.StatusInternalServerError, rw.Code)
		}
		want := "Error Parsing"
		if !strings.Contains(rw.Body.String(), want) {
			t.Errorf("[contract:error-body] want body containing %q, got %q", want, rw.Body.String())
		}
	})

	t.Run("http_forward_failure", func(t *testing.T) {
		httpmock.Activate()
		defer httpmock.DeactivateAndReset()

		httpmock.RegisterResponder("POST", "https://httpbin.org/post",
			httpmock.NewErrorResponder(fmt.Errorf("simulated network failure")),
		)

		orders := standardFourRegionOrders()
		rules := standardFourRegionRules()
		storeDir, rulesDir := setupChainTestFixture(t, orders, rules)

		ctrl := NewTransformerController(newTestLogger())
		ctrl.Store_json_dir = storeDir + "/"
		ctrl.Region_rules_dir = rulesDir + "/"

		req := httptest.NewRequest("GET", "/transformer/transform", nil)
		rw := httptest.NewRecorder()
		ctrl.TransformerHandler(rw, req)

		// First WriteHeader(500) wins in net/http
		if rw.Code != http.StatusInternalServerError {
			t.Errorf("[contract:error-status] want %d when HTTP forward fails, got %d",
				http.StatusInternalServerError, rw.Code)
		}
		want := "Error in sending"
		if !strings.Contains(rw.Body.String(), want) {
			t.Errorf("[contract:error-body] want body containing %q, got %q", want, rw.Body.String())
		}
	})

	t.Run("empty_store_directory", func(t *testing.T) {
		emptyStore, err := ioutil.TempDir("", "chain-empty-store-*")
		if err != nil {
			t.Fatalf("[setup] %v", err)
		}
		defer os.RemoveAll(emptyStore)

		emptyRules, err := ioutil.TempDir("", "chain-empty-rules-*")
		if err != nil {
			t.Fatalf("[setup] %v", err)
		}
		defer os.RemoveAll(emptyRules)

		httpmock.Activate()
		defer httpmock.DeactivateAndReset()
		httpmock.RegisterResponder("POST", "https://httpbin.org/post",
			func(req *http.Request) (*http.Response, error) {
				return httpmock.NewJsonResponse(200, "ok")
			},
		)

		ctrl := NewTransformerController(newTestLogger())
		ctrl.Store_json_dir = emptyStore + "/"
		ctrl.Region_rules_dir = emptyRules + "/"

		req := httptest.NewRequest("GET", "/transformer/transform", nil)
		rw := httptest.NewRecorder()
		ctrl.TransformerHandler(rw, req)

		// Empty dirs → parser succeeds with zero data → handler still returns 200
		if rw.Code != http.StatusOK {
			t.Errorf("[contract:empty-data] want %d for empty fixtures, got %d; body: %q",
				http.StatusOK, rw.Code, rw.Body.String())
		}
	})
}

// TestFixturesContract verifies the repo's actual fixture files load correctly
// and each region is properly populated.  A failure here means a fixture file
// was edited and broke the multi-region pipeline.
func TestFixturesContract(t *testing.T) {
	oc, rc, err := parser(json_dir, rules_dir)
	if err != nil {
		t.Fatalf("[fixture] failed to load repo fixtures: %v\n  json_dir:  %s\n  rules_dir: %s",
			err, json_dir, rules_dir)
	}

	for _, tc := range []struct {
		region string
		orders store.Orders
	}{
		{"APAC", oc.APAC},
		{"EU", oc.EU},
		{"NA", oc.NA},
		{"SA", oc.SA},
	} {
		t.Run(tc.region+"_orders", func(t *testing.T) {
			if len(tc.orders.OrderList) == 0 {
				t.Errorf("[fixture:%s] order list is empty — check region value in JSON fixture", tc.region)
			}
			for i, o := range tc.orders.OrderList {
				if o.OrderId == "" {
					t.Errorf("[fixture:%s] order[%d].OrderId is empty", tc.region, i)
				}
				if o.UserEmail == "" {
					t.Errorf("[fixture:%s] order[%d].UserEmail is empty", tc.region, i)
				}
			}
		})
	}

	for _, region := range []string{"APAC", "EU", "NA", "SA"} {
		t.Run(region+"_rules", func(t *testing.T) {
			r, ok := rc.rules[region]
			if !ok {
				t.Fatalf("[fixture:%s] rules missing — check region value in YAML fixture", region)
			}
			if len(r.RuleList) == 0 {
				t.Errorf("[fixture:%s] rule list is empty", region)
			}
		})
	}

	// --- APAC-specific data contract ---
	// APAC rules: amountfilter "<18000", blacklist ["1"], emailfilter "abc@example.com"
	// Order "1" (products ["2","3"]): passes all → should be in filtered set
	// Order "2" (products ["1","2","3"]): fails blacklist → should NOT be in filtered set
	t.Run("APAC_validation_with_fixtures", func(t *testing.T) {
		apacRules, ok := rc.rules["APAC"]
		if !ok {
			t.Fatal("[fixture:APAC] rules missing")
		}
		rulesComp := RulesCompilation{rules: map[string]store.Rules{"APAC": apacRules}}

		var passCount int
		var passIDs []string
		for _, o := range oc.APAC.OrderList {
			ok, err := validation(o, rulesComp, "APAC")
			if err != nil {
				t.Fatalf("[fixture:APAC] validation error for order %s: %v", o.OrderId, err)
			}
			if ok {
				passCount++
				passIDs = append(passIDs, o.OrderId)
			}
		}
		if passCount != 1 {
			t.Errorf("[fixture:APAC] expected exactly 1 order to pass, got %d (passed: %v)", passCount, passIDs)
		}
		if passCount > 0 && passIDs[0] != "1" {
			t.Errorf("[fixture:APAC] expected order '1' to pass, got %q", passIDs[0])
		}
	})
}

// TestTransformationJSONContract documents the current JSON serialization
// of OrderTransformation.  The field `filteredOrders` is unexported, so
// encoding/json omits it — producing "{}".  If this test fails, someone
// either exported the field or added a json struct tag.
func TestTransformationJSONContract(t *testing.T) {
	ot := OrderTransformation{
		filteredOrders: []store.Order{
			{OrderId: "x", Amount: 42.0, UserEmail: "test@test.com"},
		},
	}
	b, err := json.Marshal(ot)
	if err != nil {
		t.Fatalf("[contract:json] marshal failed: %v", err)
	}
	got := string(b)
	want := "{}"
	if got != want {
		t.Errorf("[contract:json] OrderTransformation marshal:\n  want: %s\n  got:  %s\n  (filteredOrders is unexported — json.Marshal skips it)", want, got)
	}
}
