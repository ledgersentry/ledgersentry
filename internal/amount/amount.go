// Package amount reads token amounts exactly. Stellar contracts use 128-bit
// whole numbers, which are too large for Go's number types and for JSON numbers
// in many languages, so amounts are always written as text.
package amount

import (
	"encoding/json"
	"fmt"
	"math/big"
)

// max is the largest amount a Stellar token can hold: 2^127 - 1.
var max = new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 127), big.NewInt(1))

// Amount is a whole number of the token's smallest unit. The zero value is 0.
// Values are never changed after they are made.
type Amount struct{ v *big.Int }

// Parse reads plain digits. It refuses signs, spaces, leading zeros and
// decimals, so that one amount has exactly one form.
func Parse(s string) (Amount, error) {
	ok := s != "" && (s == "0" || s[0] != '0')
	for _, c := range s {
		ok = ok && c >= '0' && c <= '9'
	}
	if !ok {
		return Amount{}, fmt.Errorf("%q is not a whole amount", s)
	}
	v, _ := new(big.Int).SetString(s, 10)
	if v.Cmp(max) > 0 {
		return Amount{}, fmt.Errorf("%s is larger than a Stellar token amount can be", s)
	}
	return Amount{v}, nil
}

func (a Amount) big() *big.Int {
	if a.v == nil {
		return new(big.Int)
	}
	return a.v
}

// Add returns a + b.
func (a Amount) Add(b Amount) Amount { return Amount{new(big.Int).Add(a.big(), b.big())} }

// Sub returns a - b. The result can be below zero, which a real balance never
// is; the comparer then reports a mismatch.
func (a Amount) Sub(b Amount) Amount { return Amount{new(big.Int).Sub(a.big(), b.big())} }

// Equal reports whether both amounts are the same number.
func (a Amount) Equal(b Amount) bool { return a.big().Cmp(b.big()) == 0 }

// String returns plain digits, with a minus sign if the number is below zero.
func (a Amount) String() string { return a.big().String() }

// MarshalJSON writes the amount as text.
func (a Amount) MarshalJSON() ([]byte, error) { return json.Marshal(a.String()) }

// UnmarshalJSON accepts only text. A JSON number may already have been rounded
// by the program that wrote it.
func (a *Amount) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return fmt.Errorf("an amount must be written as text, like \"500\", not %s", data)
	}
	v, err := Parse(s)
	*a = v
	return err
}
