package ordertransformerservice

import (
	"fmt"
	"io/ioutil"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/jarcoal/httpmock"
	"github.com/shadowshot-x/micro-product-go/ordertransformerservice/store"
)

// ---------------------------------------------------------------------------
// TestValidation — each subtest uses an INDEPENDENT copy of allRules so
// mutations in one subtest cannot cascade into the next.
// ---------------------------------------------------------------------------

func TestValidation(t *testing.T) {
	order := store.Order{
		OrderId:     "1",
		ProductList: []string{"2", "3"},
		Amount:      100,
		UserEmail:   "abc@example.com",
	}

	// freshRules returns a new, independent RulesCompilation for each subtest.
	freshRules := func() RulesCompilation {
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

	t.Run("All Good", func(t *testing.T) {
		allRules := freshRules()
		check, err := validation(order, allRules, "APAC")
		if err != nil {
			t.Fatalf("[validation:all-good] unexpected error: %v", err)
		}
		if !check {
			t.Fatalf("[validation:all-good] order{amount=100, email=abc@example.com} should pass rules{<200, email=abc@example.com}, got rejected")
		}
	})

	t.Run("Amount Filter: >200 rejects amount=100", func(t *testing.T) {
		allRules := freshRules()
		allRules.rules["APAC"] = store.Rules{
			Region: "APAC",
			RuleList: []store.Rule{{AmountFilter: ">200"}},
		}
		check, err := validation(order, allRules, "APAC")
		if err != nil {
			t.Fatalf("[validation:amount>] unexpected error: %v", err)
		}
		if check {
			t.Fatalf("[validation:amount>] AmountFilter '>200' should reject amount=100, got accepted")
		}
	})

	t.Run("Amount Filter: =200 rejects amount=100", func(t *testing.T) {
		allRules := freshRules()
		allRules.rules["APAC"] = store.Rules{
			Region: "APAC",
			RuleList: []store.Rule{{AmountFilter: "=200"}},
		}
		check, err := validation(order, allRules, "APAC")
		if err != nil {
			t.Fatalf("[validation:amount=] unexpected error: %v", err)
		}
		if check {
			t.Fatalf("[validation:amount=] AmountFilter '=200' should reject amount=100, got accepted")
		}
	})

	t.Run("Amount Filter: <10 rejects amount=100", func(t *testing.T) {
		allRules := freshRules()
		allRules.rules["APAC"] = store.Rules{
			Region: "APAC",
			RuleList: []store.Rule{{AmountFilter: "<10"}},
		}
		check, err := validation(order, allRules, "APAC")
		if err != nil {
			t.Fatalf("[validation:amount<] unexpected error: %v", err)
		}
		if check {
			t.Fatalf("[validation:amount<] AmountFilter '<10' should reject amount=100, got accepted")
		}
	})

	t.Run("Email Filter: mismatch rejects", func(t *testing.T) {
		allRules := freshRules()
		allRules.rules["APAC"] = store.Rules{
			Region: "APAC",
			RuleList: []store.Rule{{EmailFilter: "incorrect@example.com"}},
		}
		check, err := validation(order, allRules, "APAC")
		if err != nil {
			t.Fatalf("[validation:email] unexpected error: %v", err)
		}
		if check {
			t.Fatalf("[validation:email] EmailFilter 'incorrect@example.com' should reject email='abc@example.com', got accepted")
		}
	})

	t.Run("Blacklist: product '2' in order rejects", func(t *testing.T) {
		allRules := freshRules()
		allRules.rules["APAC"] = store.Rules{
			Region: "APAC",
			RuleList: []store.Rule{{BlacklistProduct: []string{"2"}}},
		}
		check, err := validation(order, allRules, "APAC")
		if err != nil {
			t.Fatalf("[validation:blacklist] unexpected error: %v", err)
		}
		if check {
			t.Fatalf("[validation:blacklist] BlacklistProduct ['2'] should reject order with products [2,3], got accepted")
		}
	})

	t.Run("Error: malformed filter returns error", func(t *testing.T) {
		allRules := freshRules()
		allRules.rules["APAC"] = store.Rules{
			Region: "APAC",
			RuleList: []store.Rule{{AmountFilter: ">>>>"}},
		}
		_, err := validation(order, allRules, "APAC")
		if err == nil {
			t.Fatalf("[validation:bad-filter] malformed AmountFilter '>>>>' should return error, got nil")
		}
	})
}

// ---------------------------------------------------------------------------
// TestParser — uses temp dirs with proper cleanup.
// ---------------------------------------------------------------------------

func TestParser(t *testing.T) {
	t.Run("single region APAC", func(t *testing.T) {
		dir1, err := ioutil.TempDir("", "parser-test-orders-*")
		if err != nil {
			t.Fatalf("[setup] unable to create temp dir for orders: %v", err)
		}
		defer os.RemoveAll(dir1)

		dir2, err := ioutil.TempDir("", "parser-test-rules-*")
		if err != nil {
			t.Fatalf("[setup] unable to create temp dir for rules: %v", err)
		}
		defer os.RemoveAll(dir2)

		orderContent := `{
			"region": "APAC",
			"orderlist": [{
				"orderid":     "1",
				"amount":      33.44,
				"useremail":   "abc@example.com",
				"create_at":   ""
			}]
		}`
		if err := ioutil.WriteFile(dir1+"/apacOrder.json", []byte(orderContent), 0644); err != nil {
			t.Fatalf("[setup] write order file: %v", err)
		}

		ruleContent := "region: APAC\nrulelist:\n  - amountfilter: \"<18000\"\n"
		if err := ioutil.WriteFile(dir2+"/apacDirective.yaml", []byte(ruleContent), 0644); err != nil {
			t.Fatalf("[setup] write rule file: %v", err)
		}

		oc, rc, err := parser(dir1+"/", dir2+"/")
		if err != nil {
			t.Fatalf("[parser] unexpected error: %v", err)
		}

		// Field-by-field assertions for precise diagnostics
		if len(oc.APAC.OrderList) != 1 {
			t.Fatalf("[parser:APAC] expected 1 order, got %d", len(oc.APAC.OrderList))
		}
		gotOrder := oc.APAC.OrderList[0]
		if gotOrder.OrderId != "1" {
			t.Errorf("[parser:APAC] order.OrderId: want '1', got %q", gotOrder.OrderId)
		}
		if gotOrder.Amount != 33.44 {
			t.Errorf("[parser:APAC] order.Amount: want 33.44, got %f", gotOrder.Amount)
		}
		if gotOrder.UserEmail != "abc@example.com" {
			t.Errorf("[parser:APAC] order.UserEmail: want 'abc@example.com', got %q", gotOrder.UserEmail)
		}

		apacRules, ok := rc.rules["APAC"]
		if !ok {
			t.Fatalf("[parser:APAC] rules map missing 'APAC' key")
		}
		if len(apacRules.RuleList) != 1 {
			t.Fatalf("[parser:APAC] expected 1 rule, got %d", len(apacRules.RuleList))
		}
		if apacRules.RuleList[0].AmountFilter != "<18000" {
			t.Errorf("[parser:APAC] rule.AmountFilter: want '<18000', got %q", apacRules.RuleList[0].AmountFilter)
		}
	})

	t.Run("multi-region isolation", func(t *testing.T) {
		dir1, err := ioutil.TempDir("", "parser-multi-orders-*")
		if err != nil {
			t.Fatalf("[setup] %v", err)
		}
		defer os.RemoveAll(dir1)

		dir2, err := ioutil.TempDir("", "parser-multi-rules-*")
		if err != nil {
			t.Fatalf("[setup] %v", err)
		}
		defer os.RemoveAll(dir2)

		for _, region := range []string{"APAC", "EU", "NA", "SA"} {
			orderJSON := fmt.Sprintf(`{"region":"%s","orderlist":[{"orderid":"%s-1","amount":99.99,"useremail":"test@test.com","create_at":""}]}`, region, region)
			if err := ioutil.WriteFile(fmt.Sprintf("%s/orders_%s.json", dir1, region), []byte(orderJSON), 0644); err != nil {
				t.Fatalf("[setup] write %s orders: %v", region, err)
			}

			ruleYAML := fmt.Sprintf("region: %s\nrulelist:\n  - amountfilter: \">10\"\n", region)
			if err := ioutil.WriteFile(fmt.Sprintf("%s/directive_%s.yaml", dir2, region), []byte(ruleYAML), 0644); err != nil {
				t.Fatalf("[setup] write %s rules: %v", region, err)
			}
		}

		oc, rc, err := parser(dir1+"/", dir2+"/")
		if err != nil {
			t.Fatalf("[parser] unexpected error: %v", err)
		}

		for _, tc := range []struct {
			region string
			orders []store.Order
		}{
			{"APAC", oc.APAC.OrderList},
			{"EU", oc.EU.OrderList},
			{"NA", oc.NA.OrderList},
			{"SA", oc.SA.OrderList},
		} {
			if len(tc.orders) != 1 {
				t.Errorf("[parser:%s] expected 1 order, got %d — region may have bled from another file", tc.region, len(tc.orders))
				continue
			}
			wantID := tc.region + "-1"
			if tc.orders[0].OrderId != wantID {
				t.Errorf("[parser:%s] order.OrderId: want %q, got %q", tc.region, wantID, tc.orders[0].OrderId)
			}
		}

		for _, region := range []string{"APAC", "EU", "NA", "SA"} {
			if _, ok := rc.rules[region]; !ok {
				t.Errorf("[parser:%s] rules map missing key %q", region, region)
			}
		}
	})

	t.Run("missing directory returns error", func(t *testing.T) {
		_, _, err := parser("/nonexistent/orders/", "/nonexistent/rules/")
		if err == nil {
			t.Fatalf("[parser] expected error for missing directory, got nil")
		}
	})
}

// ---------------------------------------------------------------------------
// TestProcessOrderTransformation — uses httpmock with proper per-test
// activation/deactivation.
// ---------------------------------------------------------------------------

func TestProcessOrderTransformation(t *testing.T) {
	httpmock.Activate()
	defer httpmock.DeactivateAndReset()

	httpmock.RegisterResponder("POST", "https://httpbin.org/post",
		func(req *http.Request) (*http.Response, error) {
			return httpmock.NewJsonResponse(200, map[string]string{"status": "ok"})
		},
	)

	resp, err := processOrderTransformation([]store.Order{})
	if err != nil {
		t.Fatalf("[process] unexpected error: %v", err)
	}

	// The mock returns a JSON object containing "ok"
	if !strings.Contains(resp, "ok") {
		t.Fatalf("[process] response should contain 'ok', got: %s", resp)
	}
}

func TestProcessOrderTransformation_WithOrders(t *testing.T) {
	httpmock.Activate()
	defer httpmock.DeactivateAndReset()

	httpmock.RegisterResponder("POST", "https://httpbin.org/post",
		func(req *http.Request) (*http.Response, error) {
			return httpmock.NewJsonResponse(200, map[string]string{"received": "true"})
		},
	)

	orders := []store.Order{
		{OrderId: "1", Amount: 50.0, UserEmail: "test@test.com"},
	}
	resp, err := processOrderTransformation(orders)
	if err != nil {
		t.Fatalf("[process] unexpected error with orders: %v", err)
	}
	if resp == "" {
		t.Fatalf("[process] response body is empty")
	}
}

func TestProcessOrderTransformation_NetworkError(t *testing.T) {
	httpmock.Activate()
	defer httpmock.DeactivateAndReset()

	httpmock.RegisterResponder("POST", "https://httpbin.org/post",
		httpmock.NewErrorResponder(fmt.Errorf("simulated timeout")),
	)

	_, err := processOrderTransformation([]store.Order{})
	if err == nil {
		t.Fatalf("[process] expected error on network failure, got nil")
	}
}
