package catalog

import "testing"

// TestParseTiers checks that steps read in any order come back sorted, and that bad steps make the whole text invalid.
func TestParseTiers(t *testing.T) {
	cur := CurrencyOf("USD")
	got, ok := parseTiers("50: 0.30\n\n10: 0.40\n", cur)
	if !ok || len(got) != 2 || got[0] != (PriceTier{10, 40}) || got[1] != (PriceTier{50, 30}) {
		t.Fatalf("parseTiers = %v, %v", got, ok)
	}
	for _, bad := range []string{"1: 0.40", "10 0.40", "10: free", "10: 0.40\n10: 0.30", "x: 0.40"} {
		if _, ok := parseTiers(bad, cur); ok {
			t.Errorf("parseTiers(%q) accepted", bad)
		}
	}
	if got, ok := parseTiers("", cur); !ok || len(got) != 0 {
		t.Errorf("empty text = %v, %v; want no steps and valid", got, ok)
	}
}

// TestTierPrice checks that the largest step the quantity reaches sets the price.
func TestTierPrice(t *testing.T) {
	steps := []PriceTier{{10, 40}, {50, 30}}
	if _, ok := tierPrice(steps, 9); ok {
		t.Error("9 pieces reach a step")
	}
	if p, _ := tierPrice(steps, 10); p != 40 {
		t.Errorf("10 pieces = %d, want 40", p)
	}
	if p, _ := tierPrice(steps, 80); p != 30 {
		t.Errorf("80 pieces = %d, want 30", p)
	}
}

// TestApplyTiersCountsEverySize checks that the quantity adds up over the sizes of one product, and that a bulk price
// never raises a line.
func TestApplyTiersCountsEverySize(t *testing.T) {
	tiers := map[int64][]PriceTier{1: {{10, 40}}, 2: {{10, 90}}}
	lines := []Line{{ProductID: 1, Price: 50, Qty: 6}, {ProductID: 1, Price: 50, Qty: 4}, {ProductID: 2, Price: 50, Qty: 2}}
	applyTiers(lines, tiers)
	if lines[0].Price != 40 || lines[1].Price != 40 {
		t.Errorf("product 1 lines = %d, %d; want 40 each (10 pieces in all)", lines[0].Price, lines[1].Price)
	}
	if lines[2].Price != 50 {
		t.Errorf("product 2 line = %d; a bulk price above the line price must not apply", lines[2].Price)
	}
}
