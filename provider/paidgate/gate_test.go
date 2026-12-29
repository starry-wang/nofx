package paidgate_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/ethereum/go-ethereum/crypto"
	"nofx/mcp"
	"nofx/provider/nofxos"
	"nofx/provider/paidgate"
	"nofx/provider/vergex"
)

func TestFailClosedWithConfiguredWallet(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer srv.Close()
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	fixture := fmt.Sprintf("%x", crypto.FromECDSA(key))
	t.Setenv("STARRY_PAID_DATA", "1")
	if !paidgate.Enabled() {
		t.Fatal("explicit opt-in rejected")
	}
	n, err := nofxos.NewClaw402DataClient(srv.URL, fixture, mcp.NewNoopLogger())
	if err != nil {
		t.Fatal(err)
	}
	v, err := vergex.NewClient(srv.URL, fixture, mcp.NewNoopLogger())
	if err != nil {
		t.Fatal(err)
	}
	for _, flag := range []string{"", "0", "true", "1 ", "yes"} {
		t.Setenv("STARRY_PAID_DATA", flag)
		if _, err := n.DoRequest("/api/ai500/list"); !errors.Is(err, paidgate.ErrDisabled) {
			t.Fatalf("nofx %q: %v", flag, err)
		}
		if _, err := v.GetDirectionChangeLeaderboard(context.Background()); !errors.Is(err, paidgate.ErrDisabled) {
			t.Fatalf("vergex %q: %v", flag, err)
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("unexpected requests: %d", calls.Load())
	}
}
