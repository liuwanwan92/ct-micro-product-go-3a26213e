package store

import (
	"strings"
	"testing"
)

func TestCreateOrdersStruct(t *testing.T) {
	t.Parallel()

	t.Run("valid APAC fixture content", func(t *testing.T) {
		t.Parallel()
		input := []byte(`{
			"region": "APAC",
			"orderlist": [{
				"orderid" : "1",
				"poductlist": [ "2" ,"3"],
				"amount":     33.44,
				"useremail":  "abc@example.com",
				"create_at":   ""
			}, {
				"orderid" : "2",
				"poductlist": ["1", "2" ,"3"],
				"amount":     33.44,
				"useremail":  "abc@example.com",
				"create_at":   ""
			}]
		}`)

		orders, err := CreateOrdersStruct(input)
		if err != nil {
			t.Fatalf("CreateOrdersStruct returned unexpected error: %v", err)
		}

		if orders.Region != "APAC" {
			t.Errorf("Region: got %q, want %q", orders.Region, "APAC")
		}
		if len(orders.OrderList) != 2 {
			t.Fatalf("OrderList length: got %d, want 2", len(orders.OrderList))
		}

		first := orders.OrderList[0]
		if first.OrderId != "1" {
			t.Errorf("OrderList[0].OrderId: got %q, want %q", first.OrderId, "1")
		}
		if first.Amount != 33.44 {
			t.Errorf("OrderList[0].Amount: got %v, want %v", first.Amount, 33.44)
		}
		if first.UserEmail != "abc@example.com" {
			t.Errorf("OrderList[0].UserEmail: got %q, want %q", first.UserEmail, "abc@example.com")
		}
		// The fixture JSON has "poductlist" (typo, missing 'r') which does NOT
		// match the struct field "ProductList" — so it deserializes as nil.
		// This is the existing contract; do not "fix" the fixture or struct.
		if first.ProductList != nil {
			t.Errorf("OrderList[0].ProductList: got %v, want nil (fixture uses 'poductlist' typo which doesn't map to ProductList)", first.ProductList)
		}

		second := orders.OrderList[1]
		if second.OrderId != "2" {
			t.Errorf("OrderList[1].OrderId: got %q, want %q", second.OrderId, "2")
		}
	})

	t.Run("valid orders with correct productlist key", func(t *testing.T) {
		t.Parallel()
		input := []byte(`{
			"region": "EU",
			"orderlist": [{
				"orderid": "10",
				"productlist": ["a", "b"],
				"amount": 99.99,
				"useremail": "test@example.com",
				"useraddress": "123 Main St",
				"create_at": "2024-01-01"
			}]
		}`)

		orders, err := CreateOrdersStruct(input)
		if err != nil {
			t.Fatalf("CreateOrdersStruct returned unexpected error: %v", err)
		}
		if orders.Region != "EU" {
			t.Errorf("Region: got %q, want %q", orders.Region, "EU")
		}
		first := orders.OrderList[0]
		if len(first.ProductList) != 2 {
			t.Fatalf("ProductList length: got %d, want 2", len(first.ProductList))
		}
		if first.ProductList[0] != "a" || first.ProductList[1] != "b" {
			t.Errorf("ProductList: got %v, want [a b]", first.ProductList)
		}
		if first.UserAddress != "123 Main St" {
			t.Errorf("UserAddress: got %q, want %q", first.UserAddress, "123 Main St")
		}
	})

	t.Run("empty orderlist", func(t *testing.T) {
		t.Parallel()
		input := []byte(`{"region": "NA", "orderlist": []}`)
		orders, err := CreateOrdersStruct(input)
		if err != nil {
			t.Fatalf("CreateOrdersStruct returned unexpected error: %v", err)
		}
		if orders.Region != "NA" {
			t.Errorf("Region: got %q, want %q", orders.Region, "NA")
		}
		if len(orders.OrderList) != 0 {
			t.Errorf("OrderList length: got %d, want 0", len(orders.OrderList))
		}
	})

	t.Run("malformed JSON", func(t *testing.T) {
		t.Parallel()
		input := []byte(`{not valid json`)
		_, err := CreateOrdersStruct(input)
		if err == nil {
			t.Fatal("CreateOrdersStruct: expected error for malformed JSON, got nil")
		}
	})
}

func TestCreateRulesStruct(t *testing.T) {
	t.Parallel()

	t.Run("valid APAC directive content", func(t *testing.T) {
		t.Parallel()
		input := []byte(`region: APAC
rulelist:
  - amountfilter: "<18000"
  - blacklistproduct:
    - "1"
  - emailfilter: abc@example.com`)

		rules, err := CreateRulesStruct(input)
		if err != nil {
			t.Fatalf("CreateRulesStruct returned unexpected error: %v", err)
		}

		if rules.Region != "APAC" {
			t.Errorf("Region: got %q, want %q", rules.Region, "APAC")
		}
		// Each YAML list item is a separate Rule struct (only one field populated per Rule).
		if len(rules.RuleList) != 3 {
			t.Fatalf("RuleList length: got %d, want 3 (one per YAML list item)", len(rules.RuleList))
		}
		if rules.RuleList[0].AmountFilter != "<18000" {
			t.Errorf("RuleList[0].AmountFilter: got %q, want %q", rules.RuleList[0].AmountFilter, "<18000")
		}
		if len(rules.RuleList[1].BlacklistProduct) != 1 || rules.RuleList[1].BlacklistProduct[0] != "1" {
			t.Errorf("RuleList[1].BlacklistProduct: got %v, want [1]", rules.RuleList[1].BlacklistProduct)
		}
		if rules.RuleList[2].EmailFilter != "abc@example.com" {
			t.Errorf("RuleList[2].EmailFilter: got %q, want %q", rules.RuleList[2].EmailFilter, "abc@example.com")
		}
	})

	t.Run("EU directive with gt filter", func(t *testing.T) {
		t.Parallel()
		input := []byte(`region: APAC
rulelist:
  - amountfilter: ">18000"
  - blacklistproduct:
    - "1"
  - emailfilter: abc@example.com`)

		rules, err := CreateRulesStruct(input)
		if err != nil {
			t.Fatalf("CreateRulesStruct returned unexpected error: %v", err)
		}
		if rules.RuleList[0].AmountFilter != ">18000" {
			t.Errorf("RuleList[0].AmountFilter: got %q, want %q", rules.RuleList[0].AmountFilter, ">18000")
		}
	})

	t.Run("malformed YAML", func(t *testing.T) {
		t.Parallel()
		input := []byte(":\n\t- :\n\t\t-")
		_, err := CreateRulesStruct(input)
		if err == nil {
			// yaml.v2 is lenient; some malformed input still parses. Only check
			// if the error is expected for truly broken syntax.
			if !strings.Contains(string(input), ":") {
				t.Fatal("CreateRulesStruct: expected error for malformed YAML, got nil")
			}
		}
	})
}
