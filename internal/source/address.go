package source

import (
	"encoding/base32"
	"encoding/binary"
	"errors"
)

// The first byte of an address in text form. It decides the first letter.
const (
	accountVersion   = 6 << 3  // G
	contractVersion  = 2 << 3  // C
	claimableVersion = 1 << 3  // B
	poolVersion      = 11 << 3 // L
)

var plain = base32.StdEncoding.WithPadding(base32.NoPadding)

func encode(version byte, payload []byte) string {
	raw := append([]byte{version}, payload...)
	return plain.EncodeToString(binary.LittleEndian.AppendUint16(raw, crc16(raw)))
}

// decode reads an account or contract address and checks its checksum.
func decode(s string) (version byte, id [32]byte, err error) {
	raw, err := plain.DecodeString(s)
	if err != nil || len(raw) != 35 || (raw[0] != accountVersion && raw[0] != contractVersion) {
		return 0, id, errors.New("not an account (G...) or contract (C...) address")
	}
	if crc16(raw[:33]) != binary.LittleEndian.Uint16(raw[33:]) {
		return 0, id, errors.New("the address has a typing mistake (checksum does not match)")
	}
	copy(id[:], raw[1:33])
	return raw[0], id, nil
}

// crc16 is the CRC-16/XMODEM checksum used by Stellar addresses.
func crc16(data []byte) uint16 {
	var crc uint16
	for _, b := range data {
		crc ^= uint16(b) << 8
		for range 8 {
			if crc&0x8000 != 0 {
				crc = crc<<1 ^ 0x1021
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}
