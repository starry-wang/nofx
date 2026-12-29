package security

import (
	"context"
	"testing"
)

func TestModelGatewayExact(t *testing.T) {
	const base = "https://gateway.example.org/custom/v1"
	t.Setenv("STARRY_MODEL_BASE", base)
	t.Setenv("STARRY_MODEL_LAN_IP", "10.10.1.1")
	tr := ModelGateway(base)
	if tr == nil || tr.Proxy != nil || tr.TLSClientConfig != nil {
		t.Fatal("bad transport")
	}
	if _, e := tr.DialContext(context.Background(), "tcp", "other.example.org:443"); e == nil {
		t.Fatal("host mismatch")
	}
	for _, b := range []string{base + "/other", base + "?key=x", "https://other.example.org/custom/v1"} {
		if ModelGateway(b) != nil {
			t.Fatal("scope")
		}
	}
	for _, a := range []string{"127.0.0.1", "169.254.169.254", "8.8.8.8", ""} {
		t.Setenv("STARRY_MODEL_LAN_IP", a)
		if ModelGateway(base) != nil {
			t.Fatal("invalid address")
		}
	}
}
