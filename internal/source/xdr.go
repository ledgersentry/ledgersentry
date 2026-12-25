package source

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"math/big"

	"github.com/ledgersentry/ledgersentry/internal/amount"
)

// XDR is Stellar's binary format. Only the few parts that are needed are
// written out here, so that the check depends on as little shared code as
// possible. The numbers come from https://github.com/stellar/stellar-xdr
// (Stellar-ledger-entries.x and Stellar-contract.x). Anything unexpected is an
// error, never a guess.
const (
	entryTrustline    = 1 // LedgerEntryType
	entryContractData = 6

	addressAccount   = 0 // SCAddressType
	addressContract  = 1
	addressClaimable = 3
	addressPool      = 4

	durabilityPersistent = 1

	valI128    = 10 // SCValType
	valSymbol  = 15
	valVec     = 16
	valMap     = 17
	valAddress = 18
)

func u32(b []byte, v uint32) []byte { return binary.BigEndian.AppendUint32(b, v) }

func symbol(b []byte, s string) []byte {
	b = append(u32(b, uint32(len(s))), s...)
	for len(b)%4 != 0 { // XDR fills up to a multiple of four bytes
		b = append(b, 0)
	}
	return b
}

// balanceKey is where the balance of one holder is kept: a trustline for an
// account, and a value inside the asset's contract for a contract.
func (a Asset) balanceKey(holder string, contract [32]byte) (string, error) {
	version, id, err := decode(holder)
	if err != nil {
		return "", fmt.Errorf("%s: %w", holder, err)
	}
	var b []byte
	if version == accountVersion {
		b = u32(u32(b, entryTrustline), 0) // 0: an ed25519 key
		b = append(b, id[:]...)
		b = append(b, a.xdr()...)
	} else {
		b = u32(u32(b, entryContractData), addressContract)
		b = append(b, contract[:]...)
		b = u32(u32(u32(b, valVec), 1), 2) // 1: the list is present, 2: its length
		b = symbol(u32(b, valSymbol), "Balance")
		b = u32(u32(b, valAddress), addressContract)
		b = append(b, id[:]...)
		b = u32(b, durabilityPersistent)
	}
	return base64.StdEncoding.EncodeToString(b), nil
}

// readBalance reads the entry that was asked for with key. An entry repeats its
// key, so an answer about somebody else is noticed.
func readBalance(key, entry string) (amount.Amount, error) {
	want, err := base64.StdEncoding.DecodeString(key)
	if err != nil {
		return amount.Amount{}, err
	}
	d := start(entry)
	kind := d.uint32()
	if d.err == nil && kind != binary.BigEndian.Uint32(want) {
		return amount.Amount{}, errors.New("the server answered with another kind of entry")
	}
	if kind == entryContractData {
		d.expect("extension", 0)
	}
	if got := d.bytes(len(want) - 4); d.err == nil && string(got) != string(want[4:]) {
		return amount.Amount{}, errors.New("the server answered with somebody else's entry")
	}
	if kind == entryTrustline {
		high := d.uint32()
		low := d.uint32()
		if d.err != nil {
			return amount.Amount{}, d.err
		}
		return whole(new(big.Int).SetInt64(int64(uint64(high)<<32 | uint64(low))))
	}
	return d.amount()
}

type decoder struct {
	rest []byte
	err  error
}

func start(text string) *decoder {
	raw, err := base64.StdEncoding.DecodeString(text)
	return &decoder{rest: raw, err: err}
}

func (d *decoder) bytes(n int) []byte {
	if d.err == nil && (n < 0 || len(d.rest) < n) {
		d.err = errors.New("the data ends too early")
	}
	if d.err != nil {
		return nil
	}
	out := d.rest[:n]
	d.rest = d.rest[n:]
	return out
}

func (d *decoder) uint32() uint32 {
	if b := d.bytes(4); b != nil {
		return binary.BigEndian.Uint32(b)
	}
	return 0
}

func (d *decoder) expect(field string, want uint32) {
	if got := d.uint32(); d.err == nil && got != want {
		d.err = fmt.Errorf("%s is %d, expected %d", field, got, want)
	}
}

func (d *decoder) symbol() string {
	d.expect("value type", valSymbol)
	n := d.uint32()
	if n > 32 && d.err == nil { // the longest symbol that Stellar allows
		d.err = errors.New("a symbol is too long")
	}
	out := string(d.bytes(int(n)))
	d.bytes(int((4 - n%4) % 4))
	return out
}

// address reads any kind of holder and returns its usual text form.
func (d *decoder) address() string {
	d.expect("value type", valAddress)
	switch kind := d.uint32(); {
	case d.err != nil:
		return ""
	case kind == addressAccount:
		d.expect("key type", 0)
		return encode(accountVersion, d.bytes(32))
	case kind == addressContract:
		return encode(contractVersion, d.bytes(32))
	case kind == addressClaimable:
		d.expect("claimable balance version", 0)
		return encode(claimableVersion, append([]byte{0}, d.bytes(32)...))
	case kind == addressPool:
		return encode(poolVersion, d.bytes(32))
	default:
		d.err = fmt.Errorf("unknown kind of address (%d)", kind)
		return ""
	}
}

// amount reads a number, or the "amount" field of a map. The keys of a map are
// sorted, so "amount" comes first in both maps that Stellar assets use.
func (d *decoder) amount() (amount.Amount, error) {
	kind := d.uint32()
	if d.err == nil && kind == valMap {
		d.expect("map", 1)
		d.uint32() // the number of fields
		if key := d.symbol(); d.err == nil && key != "amount" {
			d.err = fmt.Errorf("the first field is %q, expected \"amount\"", key)
		}
		kind = d.uint32()
	}
	if d.err == nil && kind != valI128 {
		d.err = fmt.Errorf("the amount has type %d, expected %d", kind, valI128)
	}
	raw := d.bytes(16)
	if d.err != nil {
		return amount.Amount{}, d.err
	}
	if raw[0]&0x80 != 0 {
		return amount.Amount{}, errors.New("the amount is negative")
	}
	return whole(new(big.Int).SetBytes(raw))
}

func whole(v *big.Int) (amount.Amount, error) { return amount.Parse(v.String()) }
