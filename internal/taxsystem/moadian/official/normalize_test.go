package official

import "testing"

// جدول ۱ دستورالعمل: {"k2":"v1","k4":"v2","k3":{"k1":"v4","K5":"v5"}} ← v1#v4#v5#v2
func TestNormalizeTable1(t *testing.T) {
	got, err := Normalize([]byte(`{"k2":"v1","k4":"v2","k3":{"k1":"v4","K5":"v5"}}`), nil)
	if err != nil || got != "v1#v4#v5#v2" {
		t.Fatalf("got %q err %v", got, err)
	}
}

func TestNormalizeRules(t *testing.T) {
	cases := []struct{ body, want string }{
		{`{"a":"x#y","b":null,"d":1}`, "x##y###1"},                                            // # ← ## ؛ null ← # (یعنی ### بین دو مقدار)
		{`{"a":"x","b":null,"c":"","d":1}`, "x#####1"},                                        // دو تهیِ پیاپی (رفتار کد جاوا)
		{`{"packets":[{"uid":"u1"},{"uid":"u2"}]}`, "u1#u2"},                                  // آرایه: E0، E1 به همان ترتیب
		{`[{"uid":"u1"}]`, "u1"},                                                              // ریشه‌ی آرایه ← packets
		{`{"vra":0.09,"am":1,"fee":1000000,"r":9.0,"big":1.0E7}`, "1#1.0E7#1000000#9.0#0.09"}, // Double.toString جاوا
		{`{"retry":false,"data":{"username":"A1"}}`, "A1#false"},
	}
	for _, c := range cases {
		if got, err := Normalize([]byte(c.body), nil); err != nil || got != c.want {
			t.Errorf("%s ← %q (انتظار %q) %v", c.body, got, c.want, err)
		}
	}
	// ادغام سرآیندها (شکل ۲): Authorization، requestTraceId، timestamp + packet
	got, _ := Normalize([]byte(`{"packet":{"uid":null,"packetType":"GET_TOKEN"}}`), map[string]string{"requestTraceId": "R", "timestamp": "9", "Authorization": "Bearer T"})
	if got != "Bearer T#GET_TOKEN###R#9" {
		t.Errorf("ادغام سرآیند: %q", got)
	}
}

// Collator انگلیسی جاوا: بی‌حساسیت به بزرگی حروف؛ «.» پیش از رقم و حرف؛ پیشوند کوتاه‌تر اول
func TestCollatorOrder(t *testing.T) {
	order := []string{"Authorization", "packet.data", "packet.data.username", "packetType", "requestTraceId", "timestamp"}
	for i := 0; i+1 < len(order); i++ {
		if !collatorLess(order[i], order[i+1]) || collatorLess(order[i+1], order[i]) {
			t.Errorf("%s باید پیش از %s باشد", order[i], order[i+1])
		}
	}
	if !collatorLess("header.indati2m", "header.indatim") || !collatorLess("k3.k1", "k3.K5") || !collatorLess("body.E1", "body.E10") {
		t.Error("ترتیب رقم/حرف یا پیشوند")
	}
}
