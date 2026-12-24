package amount

import (
	"encoding/json"
	"testing"
)

const largest = "170141183460469231731687303715884105727" // 2^127 - 1

func TestParse(t *testing.T) {
	for _, s := range []string{"0", "1", "500", largest} {
		if a, err := Parse(s); err != nil || a.String() != s {
			t.Errorf("%s: got %s, %v", s, a, err)
		}
	}
	for _, s := range []string{"", "-1", "+1", "01", "1.0", "1e3", " 1", "1_000", "٣", "170141183460469231731687303715884105728"} {
		if a, err := Parse(s); err == nil {
			t.Errorf("%q was read as %s", s, a)
		}
	}
}

// With ordinary number types, both of these would be rounded and look equal.
func TestLargeAmountsAreExact(t *testing.T) {
	a, _ := Parse(largest)
	one, _ := Parse("1")
	b := a.Sub(one)
	if a.Equal(b) || !b.Add(one).Equal(a) {
		t.Errorf("%s and %s", a, b)
	}
}

func TestZeroValue(t *testing.T) {
	var zero Amount
	one, _ := Parse("1")
	if zero.String() != "0" || !zero.Add(one).Equal(one) || zero.Sub(one).String() != "-1" || zero.String() != "0" {
		t.Error("the zero value does not work as 0, or it was changed")
	}
}

func TestJSONRefusesNumbers(t *testing.T) {
	var a Amount
	if json.Unmarshal([]byte(`500`), &a) == nil {
		t.Error("accepted a JSON number")
	}
	if err := json.Unmarshal([]byte(`"500"`), &a); err != nil || a.String() != "500" {
		t.Errorf("got %s, %v", a, err)
	}
}
