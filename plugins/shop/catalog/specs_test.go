package catalog

import "testing"

// TestParseSpecs checks that each "Name: value" line becomes one row, and that lines without a name or value are skipped.
func TestParseSpecs(t *testing.T) {
	got := ParseSpecs("Thread: M8\n  Material :  stainless steel \nno colon here\n: no name\nEmpty:\n")
	want := []Spec{{"Thread", "M8"}, {"Material", "stainless steel"}}
	if len(got) != len(want) {
		t.Fatalf("got %d rows, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("row %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

// TestCleanSpecsReadsBack checks that a saved spec sheet reads back to the same rows.
func TestCleanSpecsReadsBack(t *testing.T) {
	saved := cleanSpecs("  Thread:M8 \n\nBore:  25 mm\njunk")
	if saved != "Thread: M8\nBore: 25 mm" {
		t.Fatalf("cleanSpecs = %q", saved)
	}
	if rows := ParseSpecs(saved); len(rows) != 2 {
		t.Fatalf("saved sheet reads back %d rows, want 2", len(rows))
	}
}

// TestParseSpecsLimit checks that a spec sheet stops at maxSpecs rows.
func TestParseSpecsLimit(t *testing.T) {
	text := ""
	for i := 0; i < maxSpecs+5; i++ {
		text += "Row: value\n"
	}
	if n := len(ParseSpecs(text)); n != maxSpecs {
		t.Fatalf("got %d rows, want %d", n, maxSpecs)
	}
}
