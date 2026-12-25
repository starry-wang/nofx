// Package paper simulates spot accounts only; it never contacts an exchange.
package paper

import (
	"errors"
	"math"
)

type Bar struct {
	Day   string  `json:"day"`
	Open  float64 `json:"open"`
	Close float64 `json:"close"`
}

type Account struct {
	BuyOnce bool    `json:"buyOnce,omitempty"`
	Mode    string  `json:"mode"`
	Cash    float64 `json:"cash"`
	Qty     float64 `json:"qty"`
	Nav     float64 `json:"nav"`
	Peak    float64 `json:"peak"`
	DD      float64 `json:"dd"`
	Cost    float64 `json:"cost"`
	AIcost  float64 `json:"aicost"`
	Halt    bool    `json:"halt"`
	History []Point `json:"history"`
}

type Point struct {
	Day    string  `json:"day"`
	Nav    float64 `json:"nav"`
	Trade  float64 `json:"trade"`
	Cost   float64 `json:"cost"`
	Target float64 `json:"target"`
	AIcost float64 `json:"aicost"`
	Reason string  `json:"reason"`
}

func New(mode string) Account {
	return Account{Mode: mode, Cash: 10000, Nav: 10000, Peak: 10000, History: []Point{}}
}

func nonnegative(v float64) bool { return v >= 0 && !math.IsInf(v, 1) }

// Step prices one signal from b[:i] at b[i].Open. Trade is signed mid-price
// notional. Cost includes commission and slippage but excludes AIcost. The
// caller passes the actual fee for a model call (zero when no call was made).
func Step(a *Account, b []Bar, i int, cap, feeBps, slipBps, aiTarget, aiCost float64, reason string) error {
	if a == nil || i < 0 || i >= len(b) || !nonnegative(cap) || cap > 1 || !nonnegative(feeBps) || feeBps >= 10000 || !nonnegative(slipBps) || slipBps >= 10000 || !nonnegative(aiTarget) || aiTarget > 1 || !nonnegative(aiCost) {
		return errors.New("模拟参数无效")
	}
	day := b[i]
	if day.Day == "" || !nonnegative(day.Open) || day.Open == 0 || !nonnegative(day.Close) || day.Close == 0 || !nonnegative(a.Cash) || !nonnegative(a.Qty) || !nonnegative(a.Peak) || a.Peak == 0 {
		return errors.New("行情或账户无效")
	}
	if n := len(a.History); n > 0 && (i == 0 || a.History[n-1].Day != b[i-1].Day || day.Day <= b[i-1].Day) {
		return errors.New("交易日重复或不连续")
	}
	target := cap
	if a.Mode != "ai" && a.Mode != "hybrid" {
		aiCost = 0
	}
	if a.Halt && a.Mode != "hold" {
		target, reason = 0, "已触发回撤限制，开盘平仓并保持现金"
	} else {
		switch a.Mode {
		case "hold":
			reason = "固定仓位基准"
			if a.BuyOnce {
				reason = "首次按上限买入，此后不再平衡"
				if len(a.History) > 0 {
					target = a.Qty * day.Open / (a.Cash + a.Qty*day.Open)
					reason = "持有，不再平衡"
				}
			}
		case "ma200", "hybrid":
			if i < 200 {
				return errors.New("MA200 预热不足")
			}
			sum := 0.0
			for _, bar := range b[i-200 : i] {
				if !nonnegative(bar.Close) || bar.Close == 0 {
					return errors.New("历史收盘价无效")
				}
				sum += bar.Close
			}
			if b[i-1].Close <= sum/200 {
				target, reason = 0, "昨收未超过 MA200，空仓"
			} else if a.Mode == "hybrid" {
				target, reason = math.Min(cap, aiTarget), "MA200 通过 · "+reason
			} else {
				reason = "昨收超过 MA200"
			}
		case "momentum":
			if i < 64 {
				return errors.New("63 日动量预热不足")
			}
			prev, base := b[i-1].Close, b[i-64].Close
			if !nonnegative(prev) || prev == 0 || !nonnegative(base) || base == 0 {
				return errors.New("历史收盘价无效")
			}
			if prev <= base {
				target, reason = 0, "63 日动量非正，空仓"
			} else {
				reason = "63 日动量为正"
			}
		case "ai":
			target = math.Min(cap, aiTarget)
		default:
			return errors.New("未知模拟模式")
		}
	}
	// Solve stock+x = target*(gross-k*x) so costs cannot cause borrowing.
	stock := a.Qty * day.Open
	gross := stock + a.Cash - aiCost
	if !nonnegative(gross) {
		return errors.New("模型费用超过可用权益")
	}
	diff := target*gross - stock
	fee, slip := feeBps/10000, slipBps/10000
	k := (1+slip)*(1+fee) - 1
	if diff < 0 {
		k = (1-slip)*(1-fee) - 1
	}
	trade := diff / (1 + target*k)
	if (a.Mode == "hold" && a.BuyOnce && len(a.History) > 0) || (math.Abs(trade) < 1e-9 && target > 0) {
		trade = 0
	}
	cost := trade * k
	cash := a.Cash - aiCost - trade - cost
	qty := (stock + trade) / day.Open
	if cash < -1e-7 || qty < -1e-10 {
		return errors.New("费用超过账户余额")
	}
	cash, qty = math.Max(cash, 0), math.Max(qty, 0)
	if trade == 0 {
		qty = a.Qty
	}
	nav := cash + qty*day.Close
	if !nonnegative(nav) || !nonnegative(cost) || !nonnegative(a.Cost+cost) || !nonnegative(a.AIcost+aiCost) {
		return errors.New("账户计算异常")
	}
	peak := math.Max(a.Peak, nav)
	dd := nav/peak - 1
	halt := a.Mode != "hold" && (a.Halt || nav <= peak*.85)
	if halt && !a.Halt {
		reason += " · 收盘回撤达到15%，下一期开盘退出"
	}
	a.Cash, a.Qty, a.Nav, a.Peak, a.DD, a.Halt = cash, qty, nav, peak, dd, halt
	a.Cost += cost
	a.AIcost += aiCost
	a.History = append(a.History, Point{Day: day.Day, Nav: nav, Trade: trade, Cost: cost, Target: target, AIcost: aiCost, Reason: reason})
	return nil
}
