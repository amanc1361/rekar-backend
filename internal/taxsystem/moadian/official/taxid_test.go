package official

import (
	"testing"
	"time"
)

func TestTaxIDOfficialLayoutAndChecksum(t *testing.T) {
	tests := []struct {
		memory     string
		serial     int64
		issued     time.Time
		wantTaxID  string
		wantSerial string
	}{
		{"A1B2C3", 1, time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC), "A1B2C30509B00000000019", "0000000001"},
		{"AA56CD", 123456, time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC), "AA56CD04D19000001E2401", "000001E240"},
	}
	for _, tt := range tests {
		got, serial, err := (TaxID{}).Generate(tt.memory, tt.issued, tt.serial)
		if err != nil || got != tt.wantTaxID || serial != tt.wantSerial {
			t.Fatalf("Generate(%s,%d)=(%s,%s,%v), want (%s,%s)", tt.memory, tt.serial, got, serial, err, tt.wantTaxID, tt.wantSerial)
		}
	}
}

func TestTaxIDRejectsInvalidInputs(t *testing.T) {
	for _, tc := range []struct {
		memory string
		serial int64
	}{{"ABC", 1}, {"ABC-12", 1}, {"ABC123", 0}} {
		if _, _, err := (TaxID{}).Generate(tc.memory, time.Now(), tc.serial); err == nil {
			t.Fatalf("expected invalid input error for %+v", tc)
		}
	}
}
