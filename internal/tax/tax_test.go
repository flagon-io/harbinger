package tax

import "testing"

// Each line rounds on its own, half to even; inclusive tax and its taxable amount always sum to what was shown.
func TestApplyRoundsEachLineHalfToEven(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		amount   int64
		behavior string
		percent  string
		want     Taxed
	}{
		{10000, Exclusive, "0", Taxed{10000, 0, 10000}},      // Delaware: zero rated
		{10000, Exclusive, "", Taxed{10000, 0, 10000}},       // no rate on file
		{10000, Exclusive, "6.25", Taxed{10000, 625, 10625}}, // exact
		{10, Exclusive, "25", Taxed{10, 2, 12}},              // 2.5 rounds to the even 2
		{30, Exclusive, "25", Taxed{30, 8, 38}},              // 7.5 rounds to the even 8
		{1999, Exclusive, "8.875", Taxed{1999, 177, 2176}},   // 177.41
		{11900, Inclusive, "19", Taxed{10000, 1900, 11900}},  // exact
		{1000, Inclusive, "20", Taxed{833, 167, 1000}},       // 166.67
		{-1000, Exclusive, "25", Taxed{-1000, -250, -1250}},  // a credit
		{105, Inclusive, "5", Taxed{100, 5, 105}},            // 5 exactly
		{1, Exclusive, "50", Taxed{1, 0, 1}},                 // 0.5 rounds to the even 0
		{3, Exclusive, "50", Taxed{3, 2, 5}},                 // 1.5 rounds to the even 2
		{123456789, Exclusive, "7.5", Taxed{123456789, 9259259, 132716048}},
	} {
		got, err := Apply(c.amount, c.behavior, c.percent)
		if err != nil || got != c.want {
			t.Errorf("%d %s at %s%%: %+v %v, want %+v", c.amount, c.behavior, c.percent, got, err, c.want)
		}
	}
	if _, err := Apply(1, "both", "5"); err == nil {
		t.Error("a behavior that's neither passed")
	}
}

// A document's tax is the sum of its lines' rounded taxes, never the rounding of their sum.
func TestADocumentSumsRoundedLines(t *testing.T) {
	t.Parallel()
	var sum int64
	for range 3 {
		l, _ := Apply(10, Exclusive, "25") // 2.5 each, rounded to 2
		sum += l.Tax
	}
	if sum != 6 { // never round(7.5) = 8
		t.Fatalf("%d, want 6", sum)
	}
}
