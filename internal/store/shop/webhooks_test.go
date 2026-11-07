package shop

import (
	"net"
	"testing"
)

func TestWebhookSecretEncryptionAndSignature(t *testing.T) {
	box := newWebhookSecretBox("master-one")
	ciphertext, err := box.seal("whsec_example")
	if err != nil {
		t.Fatal(err)
	}
	if string(ciphertext) == "whsec_example" {
		t.Fatal("secret must not be stored as plaintext")
	}
	plain, err := box.open(ciphertext)
	if err != nil || plain != "whsec_example" {
		t.Fatalf("plain=%q err=%v", plain, err)
	}
	if _, err := newWebhookSecretBox("master-two").open(ciphertext); err == nil {
		t.Fatal("a different master secret must not decrypt the value")
	}
	one := webhookSignature("whsec_example", "100", []byte(`{"ok":true}`))
	two := webhookSignature("whsec_example", "100", []byte(`{"ok":true}`))
	if one != two || one == webhookSignature("whsec_example", "101", []byte(`{"ok":true}`)) {
		t.Fatal("signature must be deterministic and cover the timestamp")
	}
}

func TestNormalizeWebhookURLAndPublicIP(t *testing.T) {
	got, err := normalizeWebhookURL("https://Hooks.Example.COM/rekar")
	if err != nil || got != "https://hooks.example.com/rekar" {
		t.Fatalf("url=%q err=%v", got, err)
	}
	for _, invalid := range []string{
		"http://hooks.example.com/rekar",
		"https://127.0.0.1/rekar",
		"https://hooks.example.com:8443/rekar",
		"https://hooks.example.com/rekar?token=secret",
	} {
		if _, err := normalizeWebhookURL(invalid); err == nil {
			t.Fatalf("invalid URL accepted: %s", invalid)
		}
	}
	for _, blocked := range []string{"127.0.0.1", "10.0.0.1", "169.254.169.254", "100.64.0.1", "::1", "fd00::1"} {
		if webhookPublicIP(net.ParseIP(blocked)) {
			t.Fatalf("private destination accepted: %s", blocked)
		}
	}
	if !webhookPublicIP(net.ParseIP("8.8.8.8")) {
		t.Fatal("public destination rejected")
	}
}

func TestNormalizeWebhookEvents(t *testing.T) {
	events, err := normalizeWebhookEvents([]string{"order.updated", "product.updated", "order.updated"})
	if err != nil || len(events) != 2 || events[0] != "order.updated" || events[1] != "product.updated" {
		t.Fatalf("events=%v err=%v", events, err)
	}
	if _, err := normalizeWebhookEvents([]string{"accounting.exported"}); err == nil {
		t.Fatal("unknown event must be rejected")
	}
}
