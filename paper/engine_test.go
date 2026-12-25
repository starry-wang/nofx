package paper

import (
	"fmt"
	"math"
	"testing"
)

func sample() []Bar {
	b := make([]Bar, 205)
	for i := range b {
		b[i] = Bar{fmt.Sprintf("%04d", i), 100, 100}
	}
	b[199].Close = 105
	return b
}
func near(t *testing.T, x, y float64) {
	t.Helper()
	if math.Abs(x-y) > 1e-7 {
		t.Fatalf("got %.10f want %.10f", x, y)
	}
}
func TestModes(t *testing.T) {
	b := sample()
	b[200].Close = 80
	for _, mode := range []string{"ma200", "momentum", "hold", "ai", "hybrid"} {
		a := New(mode)
		if err := Step(&a, b, 200, .6, 1, 5, .8, 2, "buy"); err != nil {
			t.Fatal(err)
		}
		near(t, a.History[0].Target, .6)
		cost := 0.
		if mode == "ai" || mode == "hybrid" {
			cost = 2
		}
		near(t, a.AIcost, cost)
		near(t, a.Nav, a.Cash+a.Qty*80)
		near(t, a.Cash+a.Qty*100+a.Cost+a.AIcost, 10000)
		if err := Step(&a, b, 201, .6, 1, 5, .2, 2, "reduce"); err != nil {
			t.Fatal(err)
		}
		want := 0.
		if mode == "ai" {
			want = .2
		} else if mode == "hold" {
			want = .6
		}
		near(t, a.History[1].Target, want)
		near(t, a.Nav+a.Cost+a.AIcost, 10000)
	}
}
func TestHalt(t *testing.T) {
	b := sample()
	b[200].Close = 85
	b[201].Open = 75
	for _, mode := range []string{"ai", "hold"} {
		a := New(mode)
		for i := 200; i <= 202; i++ {
			if err := Step(&a, b, i, 1, 0, 0, 1, 0, ""); err != nil {
				t.Fatal(err)
			}
			if a.Halt != (mode == "ai") {
				t.Fatal(mode, i)
			}
		}
		if mode == "ai" {
			near(t, a.Nav, 7500)
			near(t, a.Qty, 0)
		} else {
			near(t, a.Nav, 10000)
		}
	}
}
func TestCosts(t *testing.T) {
	a := New("ai")
	b := sample()
	if err := Step(&a, b, 200, 1, 1, 5, 1, 3, ""); err != nil {
		t.Fatal(err)
	}
	near(t, a.Nav, 9997/(1.0005*1.0001))
	near(t, a.Cash, 0)
	if err := Step(&a, b, 201, 1, 1, 5, 0, 2, ""); err != nil {
		t.Fatal(err)
	}
	near(t, a.Nav, 9997/(1.0005*1.0001)*.9995*.9999-2)
	near(t, a.Nav+a.Cost+a.AIcost, 10000)
}
func TestReject(t *testing.T) {
	a := New("ma200")
	b := sample()
	if Step(&a, b, 199, 1, 0, 0, 0, 0, "") == nil || Step(&a, b, 200, math.NaN(), 0, 0, 0, 0, "") == nil || len(a.History) != 0 {
		t.Fatal("bad input")
	}
	if Step(&a, b, 200, 1, 0, 0, 0, 0, "") != nil || Step(&a, b, 200, 1, 0, 0, 0, 0, "") == nil || len(a.History) != 1 {
		t.Fatal("duplicate")
	}
}
