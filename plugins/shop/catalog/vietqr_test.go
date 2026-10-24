package catalog

import (
	"strings"
	"testing"
)

func TestCRC16CCITTFalse(t *testing.T) {
	if got := crc16("123456789"); got != 0x29B1 { // standard check value
		t.Fatalf("crc %04X", got)
	}
}

func TestVietQRPayload(t *testing.T) {
	p := VietQR("970436", "0011001234567", 398000, "Đơn A1B2C3")
	for _, want := range []string{"0010A000000727", "0006970436", "01130011001234567", "0208QRIBFTTA", "5303704", "5406398000", "5802VN", "0810DON A1B2C3"} {
		if !strings.Contains(p, want) {
			t.Errorf("payload %q missing %q", p, want)
		}
	}
	body, sum := p[:len(p)-4], p[len(p)-4:]
	if !strings.HasSuffix(body, "6304") {
		t.Fatal("CRC tag must be last")
	}
	if sum != strings.ToUpper(sum) || len(sum) != 4 {
		t.Fatal(sum)
	}
}
