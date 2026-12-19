package cloud

import (
	"math"
	"testing"
)

func TestBillOverviewSummaryParsesFullFieldsAndProducts(t *testing.T) {
	raw := map[string]any{
		"Data": map[string]any{
			"BillingCycle": "2026-12",
			"Items": map[string]any{
				"Item": []any{
					map[string]any{
						"ProductCode":           "ecs",
						"ProductName":           "云服务器 ECS",
						"Currency":              "USD",
						"PretaxGrossAmount":     "0.4000",
						"InvoiceDiscount":       "0.0500",
						"DeductedByCoupons":     "0.0200",
						"DeductedByCashCoupons": "0.0100",
						"RoundDownDiscount":     "-0.0042",
						"PretaxAmount":          "0.3158",
						"AfterTaxAmount":        "0.3158",
						"PaymentAmount":         "0.0000",
						"OutstandingAmount":     "0.3158",
					},
					map[string]any{
						"ProductCode":       "eip",
						"ProductName":       "弹性公网 IP",
						"Currency":          "USD",
						"PretaxGrossAmount": "0.1000",
						"RoundDownDiscount": "-0.0010",
						"PretaxAmount":      "0.0990",
						"AfterTaxAmount":    "0.0990",
						"PaymentAmount":     "0.0000",
						"OutstandingAmount": "0.0990",
					},
				},
			},
		},
	}

	sum, err := billOverviewSummary(raw, "international")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sum.Currency != "USD" {
		t.Fatalf("expected USD, got %s", sum.Currency)
	}
	if math.Abs(sum.PretaxAmount-0.4148) > 1e-6 {
		t.Fatalf("expected PretaxAmount 0.4148, got %.6f", sum.PretaxAmount)
	}
	if math.Abs(sum.RoundDownDiscount-(-0.0052)) > 1e-6 {
		t.Fatalf("expected RoundDownDiscount -0.0052, got %.6f", sum.RoundDownDiscount)
	}
	if math.Abs(sum.DeductedByCoupons-0.0300) > 1e-6 {
		t.Fatalf("expected DeductedByCoupons 0.0300, got %.6f", sum.DeductedByCoupons)
	}
	if math.Abs(sum.OutstandingAmount-0.4148) > 1e-6 {
		t.Fatalf("expected OutstandingAmount 0.4148, got %.6f", sum.OutstandingAmount)
	}
	if math.Abs(sum.ByProduct["ECS"]-0.3158) > 1e-6 || math.Abs(sum.ByProduct["EIP"]-0.0990) > 1e-6 {
		t.Fatalf("unexpected product breakdown: %#v", sum.ByProduct)
	}
}

func TestBillOverviewSummaryHandlesEmptyList(t *testing.T) {
	raw := map[string]any{
		"Data": map[string]any{
			"Items": map[string]any{"Item": []any{}},
		},
	}
	sum, err := billOverviewSummary(raw, "international")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sum.Currency != "USD" || sum.PretaxAmount != 0 {
		t.Fatalf("expected zero USD summary, got %#v", sum)
	}
}
