package source

import (
	"crypto/sha256"
	"errors"
	"regexp"
	"strings"
)

// Asset is a token that was issued by a Stellar account, such as USDC.
type Asset struct {
	Code   string
	Issuer string
	issuer [32]byte
}

var codePattern = regexp.MustCompile(`^[A-Za-z0-9]{1,12}$`)

// ParseAsset reads the usual form CODE:ISSUER.
func ParseAsset(s string) (Asset, error) {
	code, issuer, _ := strings.Cut(s, ":")
	if !codePattern.MatchString(code) {
		return Asset{}, errors.New("write the asset as CODE:ISSUER, for example USDC:G...")
	}
	version, id, err := decode(issuer)
	if err != nil || version != accountVersion {
		return Asset{}, errors.New("the issuer must be an account address that starts with G")
	}
	return Asset{Code: code, Issuer: issuer, issuer: id}, nil
}

func (a Asset) xdr() []byte {
	kind, size := uint32(1), 4
	if len(a.Code) > 4 {
		kind, size = 2, 12
	}
	code := make([]byte, size)
	copy(code, a.Code)
	b := append(u32(nil, kind), code...)
	b = u32(b, 0) // an ed25519 key
	return append(b, a.issuer[:]...)
}

// contract works out the address of the asset's built-in contract. It depends
// only on the asset and the network, so nobody has to be asked for it.
func (a Asset) contract(passphrase string) [32]byte {
	network := sha256.Sum256([]byte(passphrase))
	b := append(u32(nil, 8), network[:]...) // 8: ENVELOPE_TYPE_CONTRACT_ID
	b = u32(b, 1)                           // 1: CONTRACT_ID_PREIMAGE_FROM_ASSET
	return sha256.Sum256(append(b, a.xdr()...))
}
