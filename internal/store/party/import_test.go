package party

import "testing"

func TestPartyTypeFromExcel(t *testing.T) {
	tests := map[string]Type{
		"": TypeBuyerSeller, "خریدار/فروشنده": TypeBuyerSeller, "خریدار و فروشنده": TypeBuyerSeller,
		"بازاریاب": TypeMarketer, "کارمند": TypeEmployee, "employee": TypeEmployee,
	}
	for value, want := range tests {
		got, ok := partyType(value)
		if !ok || got != want {
			t.Errorf("partyType(%q) = %q, %v; want %q", value, got, ok, want)
		}
	}
	if _, ok := partyType("نامعتبر"); ok {
		t.Error("نوع ناشناخته نباید پذیرفته شود")
	}
}

func TestOpeningStatusFromExcel(t *testing.T) {
	tests := map[string]OpeningStatus{
		"": OpeningNone, "بی‌حساب": OpeningNone, "بدون مانده": OpeningNone,
		"بدهکار": OpeningDebtor, "بستانکار": OpeningCreditor,
	}
	for value, want := range tests {
		got, ok := openingStatus(value)
		if !ok || got != want {
			t.Errorf("openingStatus(%q) = %q, %v; want %q", value, got, ok, want)
		}
	}
}

func TestActivityChannelsFromExcel(t *testing.T) {
	tests := []struct {
		value, mobile, email string
		sms, mail, ok        bool
	}{
		{"خیر", "", "", false, false, true},
		{"پیامک", "09121234567", "", true, false, true},
		{"ایمیل", "", "a@example.com", false, true, true},
		{"پیامک و ایمیل", "09121234567", "a@example.com", true, true, true},
		{"هر دو", "09121234567", "a@example.com", true, true, true},
		{"بله", "09121234567", "", true, false, true},
		{"بله", "", "", false, false, false},
		{"نامعتبر", "09121234567", "", false, false, false},
	}
	for _, tc := range tests {
		sms, mail, ok := activityChannels(tc.value, tc.mobile, tc.email)
		if sms != tc.sms || mail != tc.mail || ok != tc.ok {
			t.Errorf("activityChannels(%q) = %v,%v,%v; want %v,%v,%v", tc.value, sms, mail, ok, tc.sms, tc.mail, tc.ok)
		}
	}
}
