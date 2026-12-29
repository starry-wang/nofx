package kernel

import (
	"context"
	"nofx/provider/publicdata"
	"nofx/store"
	"strings"
	"testing"
)

func TestPublicStrategy(t *testing.T) {
	cfg := store.GetDefaultStrategyConfig("zh")
	cfg.PublicVenue = "binance"
	cfg.Indicators.EnableQuantData = true
	cfg.Indicators.EnablePriceRanking = true
	e := NewStrategyEngine(&cfg, "ignored")
	coins, err := e.GetCandidateCoins()
	if err != nil || len(coins) != 2 || coins[0].Symbol != "BTCUSDT" || coins[1].Symbol != "ETHUSDT" || e.vergexClient != nil || e.config.Indicators.EnableQuantData || e.config.Indicators.EnablePriceRanking {
		t.Fatal("invalid engine state")
	}
	s, err := e.withPublicReports(context.Background(), "prefix", func(ctx context.Context, symbol, v string) (publicdata.Report, error) {
		return publicdata.Report{Symbol: symbol, Venue: v}, nil
	})
	if err != nil || !strings.Contains(s, "BTCUSDT") || !strings.Contains(s, "ETHUSDT") {
		t.Fatal(s, err)
	}
	s, err = e.withPublicReports(context.Background(), "", func(ctx context.Context, symbol, v string) (publicdata.Report, error) {
		return publicdata.Report{}, publicdata.ErrUnavailable
	})
	if err == nil || s != "" {
		t.Fatal("should fail closed")
	}
	cfg.PublicVenue = ""
	cfg.CoinSource.SourceType = "coinpool"
	if _, e := NewStrategyEngine(&cfg).GetCandidateCoins(); e == nil || !strings.Contains(e.Error(), "CoinPool") {
		t.Fatal(e)
	}
}
