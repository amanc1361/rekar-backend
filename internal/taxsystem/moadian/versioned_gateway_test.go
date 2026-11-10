package moadian

import (
	"context"
	"testing"
)

type recordingGateway struct{ checks int }

func (*recordingGateway) Status() string { return "ok" }
func (g *recordingGateway) Check(context.Context, *Credentials) (string, error) {
	g.checks++
	return "ok", nil
}
func (*recordingGateway) Send(context.Context, *Credentials, *Submission) (*SendResult, error) {
	return &SendResult{}, nil
}
func (*recordingGateway) Inquire(context.Context, *Credentials, string) (*InquiryResult, error) {
	return &InquiryResult{}, nil
}

func TestVersionedGatewayDefaultsToV1(t *testing.T) {
	v1 := &recordingGateway{}
	v2 := &V2Gateway{}
	g := NewVersionedGateway(v1, v2)
	if _, err := g.Check(context.Background(), &Credentials{}); err != nil {
		t.Fatal(err)
	}
	if v1.checks != 1 {
		t.Fatalf("default version must route to v1; checks=%d", v1.checks)
	}
}

func TestVersionedGatewayRejectsV2OnlyOperationInV1(t *testing.T) {
	g := NewVersionedGateway(&recordingGateway{}, &V2Gateway{})
	if _, err := g.Taxpayer(context.Background(), &Credentials{APIVersion: APIVersionV1}, "14001234567"); err == nil {
		t.Fatal("v2-only operation must fail clearly while v1 is selected")
	}
}
