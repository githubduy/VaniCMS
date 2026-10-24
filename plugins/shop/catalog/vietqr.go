package catalog

import (
	"fmt"
	"strconv"
	"strings"
)

// VietQR builds the EMVCo payload scanned by Vietnamese banking apps (NAPAS 247 transfer to an account).
func VietQR(bin, account string, amount int64, note string) string {
	tlv := func(id, v string) string { return fmt.Sprintf("%s%02d%s", id, len(v), v) }
	merchant := tlv("00", "A000000727") + tlv("01", tlv("00", bin)+tlv("01", account)) + tlv("02", "QRIBFTTA")
	p := tlv("00", "01") + tlv("01", "12") + tlv("38", merchant) + tlv("53", "704")
	if amount > 0 {
		p += tlv("54", strconv.FormatInt(amount, 10))
	}
	p += tlv("58", "VN")
	if note = asciiNote(note); note != "" {
		p += tlv("62", tlv("08", note))
	}
	p += "6304"
	return p + fmt.Sprintf("%04X", crc16(p))
}

// crc16 is CRC-16/CCITT-FALSE (poly 0x1021, init 0xFFFF) as required by EMVCo.
func crc16(s string) uint16 {
	crc := uint16(0xFFFF)
	for i := 0; i < len(s); i++ {
		crc ^= uint16(s[i]) << 8
		for b := 0; b < 8; b++ {
			if crc&0x8000 != 0 {
				crc = crc<<1 ^ 0x1021
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}

// asciiNote keeps a transfer note bank apps accept: ASCII letters/digits/spaces, max 25 chars.
func asciiNote(s string) string {
	s = strings.ReplaceAll(Slugify(s), "-", " ")
	if s == "item" {
		return ""
	}
	if len(s) > 25 {
		s = s[:25]
	}
	return strings.ToUpper(s)
}
