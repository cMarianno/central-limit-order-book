package engine

import (
	"errors"
	"testing"

	"github.com/cMarianno/clob/internal/account"
	"github.com/cMarianno/clob/internal/domain"
)

// Notation convention across the test names and comments:
//
//   Alice (acc-A) is usually the taker; Bob (acc-B) is the first maker.
//   Carol (acc-C) is the second maker when we need multiple liquidity.
//   All orders are on BTC/BRL (base=BTC, quote=BRL) and placed through
//   the PlaceOrder sync wrapper, which exercises every code path a
//   client would hit.

const (
	alice domain.AccountID = "acc-A"
	bob   domain.AccountID = "acc-B"
	carol domain.AccountID = "acc-C"
)

func TestMatch_Buy_CrossesAsk_SingleTrade(t *testing.T) {
	h := newTestHarness(t)

	// Bob has 1 BTC, offers to sell it at 500k BRL.
	h.mustCredit(bob, assetBTC, "1")
	sell := h.place(bob, domain.SideSell, "500000", "1", domain.TimeInForceGTC)
	if sell.Err != nil {
		t.Fatalf("sell place failed: %v", sell.Err)
	}
	if len(sell.Trades) != 0 {
		t.Fatalf("expected no trades on resting sell, got %d", len(sell.Trades))
	}

	// Alice has 500k BRL, buys 1 BTC at 500k.
	h.mustCredit(alice, assetBRL, "500000")
	buy := h.place(alice, domain.SideBuy, "500000", "1", domain.TimeInForceGTC)
	if buy.Err != nil {
		t.Fatalf("buy place failed: %v", buy.Err)
	}
	if got := len(buy.Trades); got != 1 {
		t.Fatalf("expected 1 trade, got %d", got)
	}
	tr := buy.Trades[0]
	assertAmount(t, "trade.Price", mustAmount(t, "500000"), tr.Price)
	assertAmount(t, "trade.Quantity", mustAmount(t, "1"), tr.Quantity)

	if buy.Status != domain.OrderStatusFilled {
		t.Errorf("expected buy Filled, got %s", buy.Status)
	}

	assertBalance(t, "alice BRL", h.balance(alice, assetBRL), "0", "0", "0")
	assertBalance(t, "alice BTC", h.balance(alice, assetBTC), "1", "1", "0")
	assertBalance(t, "bob BTC", h.balance(bob, assetBTC), "0", "0", "0")
	assertBalance(t, "bob BRL", h.balance(bob, assetBRL), "500000", "500000", "0")
}

func TestMatch_Buy_PartialFill_RestingRemainder(t *testing.T) {
	h := newTestHarness(t)

	// Bob offers 0.5 BTC at 500k.
	h.mustCredit(bob, assetBTC, "0.5")
	h.place(bob, domain.SideSell, "500000", "0.5", domain.TimeInForceGTC)

	// Alice wants 1 BTC at 500k. She matches 0.5 and rests the rest.
	h.mustCredit(alice, assetBRL, "500000")
	buy := h.place(alice, domain.SideBuy, "500000", "1", domain.TimeInForceGTC)
	if buy.Err != nil {
		t.Fatalf("buy failed: %v", buy.Err)
	}
	if len(buy.Trades) != 1 {
		t.Fatalf("expected 1 trade, got %d", len(buy.Trades))
	}
	if buy.Status != domain.OrderStatusPartiallyFilled {
		t.Errorf("expected PartiallyFilled, got %s", buy.Status)
	}
	assertAmount(t, "remaining", mustAmount(t, "0.5"), buy.Remaining)

	// Alice still has 0.5 BTC worth of BRL reserved (250000).
	assertBalance(t, "alice BRL", h.balance(alice, assetBRL), "250000", "0", "250000")
	assertBalance(t, "alice BTC", h.balance(alice, assetBTC), "0.5", "0.5", "0")
	assertBalance(t, "bob BRL", h.balance(bob, assetBRL), "250000", "250000", "0")
}

func TestMatch_Buy_MultipleMakers(t *testing.T) {
	h := newTestHarness(t)

	// Two sellers at different price levels. Alice should sweep both
	// in ascending price order (best ask first).
	h.mustCredit(bob, assetBTC, "0.5")
	h.mustCredit(carol, assetBTC, "0.5")
	h.place(bob, domain.SideSell, "500000", "0.5", domain.TimeInForceGTC)
	h.place(carol, domain.SideSell, "510000", "0.5", domain.TimeInForceGTC)

	// Alice wants 1 BTC at 520k. She pays 500k for the first 0.5 and
	// 510k for the second 0.5. Total cost: 250k + 255k = 505k.
	// She reserved 520k (her limit), so 15k should be released.
	h.mustCredit(alice, assetBRL, "520000")
	buy := h.place(alice, domain.SideBuy, "520000", "1", domain.TimeInForceGTC)
	if buy.Err != nil {
		t.Fatalf("buy failed: %v", buy.Err)
	}
	if got := len(buy.Trades); got != 2 {
		t.Fatalf("expected 2 trades, got %d", got)
	}
	// Trades sorted in execution order: first Bob (better price),
	// then Carol.
	assertAmount(t, "trade1.Price", mustAmount(t, "500000"), buy.Trades[0].Price)
	assertAmount(t, "trade2.Price", mustAmount(t, "510000"), buy.Trades[1].Price)

	if buy.Status != domain.OrderStatusFilled {
		t.Errorf("expected Filled, got %s", buy.Status)
	}
	assertBalance(t, "alice BRL", h.balance(alice, assetBRL), "15000", "15000", "0")
	assertBalance(t, "alice BTC", h.balance(alice, assetBTC), "1", "1", "0")
}

func TestMatch_Sell_CrossesBid_SingleTrade(t *testing.T) {
	h := newTestHarness(t)

	// Alice places a resting buy at 500k.
	h.mustCredit(alice, assetBRL, "500000")
	h.place(alice, domain.SideBuy, "500000", "1", domain.TimeInForceGTC)

	// Bob sells 1 BTC at 500k; it should match.
	h.mustCredit(bob, assetBTC, "1")
	sell := h.place(bob, domain.SideSell, "500000", "1", domain.TimeInForceGTC)
	if sell.Err != nil {
		t.Fatalf("sell failed: %v", sell.Err)
	}
	if len(sell.Trades) != 1 {
		t.Fatalf("expected 1 trade, got %d", len(sell.Trades))
	}
	if sell.Status != domain.OrderStatusFilled {
		t.Errorf("expected Filled, got %s", sell.Status)
	}
	assertAmount(t, "trade.Price", mustAmount(t, "500000"), sell.Trades[0].Price)

	assertBalance(t, "alice BTC", h.balance(alice, assetBTC), "1", "1", "0")
	assertBalance(t, "alice BRL", h.balance(alice, assetBRL), "0", "0", "0")
	assertBalance(t, "bob BTC", h.balance(bob, assetBTC), "0", "0", "0")
	assertBalance(t, "bob BRL", h.balance(bob, assetBRL), "500000", "500000", "0")
}

func TestMatch_Sell_MultipleMakers(t *testing.T) {
	h := newTestHarness(t)

	// Two buyers at descending prices.
	h.mustCredit(alice, assetBRL, "260000")
	h.mustCredit(carol, assetBRL, "245000")
	h.place(alice, domain.SideBuy, "520000", "0.5", domain.TimeInForceGTC)
	h.place(carol, domain.SideBuy, "490000", "0.5", domain.TimeInForceGTC)

	// Bob sells 1 BTC at 480k. He sweeps best bid first (Alice at
	// 520k) then Carol at 490k. Bob's base reserve is 1 BTC (exact).
	// No excess release on a sell taker.
	h.mustCredit(bob, assetBTC, "1")
	sell := h.place(bob, domain.SideSell, "480000", "1", domain.TimeInForceGTC)
	if sell.Err != nil {
		t.Fatalf("sell failed: %v", sell.Err)
	}
	if got := len(sell.Trades); got != 2 {
		t.Fatalf("expected 2 trades, got %d", got)
	}
	// First trade at Alice's price (higher), then Carol's.
	assertAmount(t, "trade1.Price", mustAmount(t, "520000"), sell.Trades[0].Price)
	assertAmount(t, "trade2.Price", mustAmount(t, "490000"), sell.Trades[1].Price)

	// Bob receives 260000 + 245000 = 505000 BRL.
	assertBalance(t, "bob BRL", h.balance(bob, assetBRL), "505000", "505000", "0")
	assertBalance(t, "bob BTC", h.balance(bob, assetBTC), "0", "0", "0")
	// Alice got 0.5 BTC, spent 260000 BRL (all her reserve).
	assertBalance(t, "alice BTC", h.balance(alice, assetBTC), "0.5", "0.5", "0")
	assertBalance(t, "alice BRL", h.balance(alice, assetBRL), "0", "0", "0")
	// Carol got 0.5 BTC, spent 245000 BRL.
	assertBalance(t, "carol BTC", h.balance(carol, assetBTC), "0.5", "0.5", "0")
	assertBalance(t, "carol BRL", h.balance(carol, assetBRL), "0", "0", "0")
}

func TestMatch_NoCross_RestingOrder(t *testing.T) {
	h := newTestHarness(t)

	// Alice bids at 490k, Bob asks at 510k — no cross.
	h.mustCredit(alice, assetBRL, "490000")
	h.mustCredit(bob, assetBTC, "1")
	buy := h.place(alice, domain.SideBuy, "490000", "1", domain.TimeInForceGTC)
	sell := h.place(bob, domain.SideSell, "510000", "1", domain.TimeInForceGTC)
	if len(buy.Trades) != 0 || len(sell.Trades) != 0 {
		t.Fatalf("unexpected trades")
	}
	if buy.Status != domain.OrderStatusNew {
		t.Errorf("expected New for buy, got %s", buy.Status)
	}
	if sell.Status != domain.OrderStatusNew {
		t.Errorf("expected New for sell, got %s", sell.Status)
	}

	// Snapshot should show both resting orders.
	snap, err := h.engine.BookSnapshot(h.ctx, symbolBTCBRL, 0)
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if len(snap.Bids) != 1 || len(snap.Asks) != 1 {
		t.Fatalf("expected 1 bid + 1 ask, got %d/%d", len(snap.Bids), len(snap.Asks))
	}
}

func TestMatch_PriceImprovement_Buy(t *testing.T) {
	h := newTestHarness(t)

	// Bob resting sell at 500k (the maker). Alice takes at 520k (her
	// limit). She pays 500k, so she gets 20k of price improvement
	// released back to available.
	h.mustCredit(bob, assetBTC, "1")
	h.place(bob, domain.SideSell, "500000", "1", domain.TimeInForceGTC)

	h.mustCredit(alice, assetBRL, "520000")
	buy := h.place(alice, domain.SideBuy, "520000", "1", domain.TimeInForceGTC)
	if buy.Err != nil {
		t.Fatalf("buy failed: %v", buy.Err)
	}
	if buy.Status != domain.OrderStatusFilled {
		t.Errorf("expected Filled, got %s", buy.Status)
	}
	// Alice reserved 520k; paid 500k; kept 20k as available.
	assertBalance(t, "alice BRL", h.balance(alice, assetBRL), "20000", "20000", "0")
	assertBalance(t, "alice BTC", h.balance(alice, assetBTC), "1", "1", "0")
}

func TestMatch_PriceImprovement_Sell(t *testing.T) {
	// The SELL-taker path does not release excess on the taker: a
	// SELL reserves base at exactly Quantity, and trade_qty is
	// consumed at exactly that rate. The maker BUY reserved its own
	// limit; the trade still executes at the maker's (higher)
	// price, so the maker's reservation is also spent exactly. Thus
	// no release fires on either side here — this test asserts that
	// behaviour so a future regression (erroneous release on sell
	// takers) is caught.
	h := newTestHarness(t)

	// Alice resting BID at 520k.
	h.mustCredit(alice, assetBRL, "520000")
	h.place(alice, domain.SideBuy, "520000", "1", domain.TimeInForceGTC)

	// Bob sells at 500k — cross at Alice's 520k (maker price).
	h.mustCredit(bob, assetBTC, "1")
	sell := h.place(bob, domain.SideSell, "500000", "1", domain.TimeInForceGTC)
	if sell.Err != nil {
		t.Fatalf("sell failed: %v", sell.Err)
	}
	if got := len(sell.Trades); got != 1 {
		t.Fatalf("expected 1 trade, got %d", got)
	}
	// Trade price == maker price (520k), not taker (500k).
	assertAmount(t, "trade.Price", mustAmount(t, "520000"), sell.Trades[0].Price)

	// Bob received 520k BRL for his 1 BTC.
	assertBalance(t, "bob BRL", h.balance(bob, assetBRL), "520000", "520000", "0")
	assertBalance(t, "bob BTC", h.balance(bob, assetBTC), "0", "0", "0")
	// Alice paid her full 520k reserve.
	assertBalance(t, "alice BRL", h.balance(alice, assetBRL), "0", "0", "0")
	assertBalance(t, "alice BTC", h.balance(alice, assetBTC), "1", "1", "0")
}

func TestMatch_STP_SameAccount_Skipped(t *testing.T) {
	h := newTestHarness(t)

	// Alice rests a sell at 500k, then sends a buy at 500k. STP
	// skips her own sell. Under EXPIRE_TAKER, the taker (new order)
	// is expired rather than rested — resting it would create a
	// same-account crossed book. The maker stays intact.
	h.mustCredit(alice, assetBTC, "1")
	h.mustCredit(alice, assetBRL, "500000")
	sell := h.place(alice, domain.SideSell, "500000", "1", domain.TimeInForceGTC)
	buy := h.place(alice, domain.SideBuy, "500000", "1", domain.TimeInForceGTC)
	if len(buy.Trades) != 0 {
		t.Fatalf("expected STP-skipped, got %d trades", len(buy.Trades))
	}
	if buy.Status != domain.OrderStatusCanceled {
		t.Errorf("expected Canceled (STP expire-taker), got %s", buy.Status)
	}

	// Only the maker sell rests.
	snap, _ := h.engine.BookSnapshot(h.ctx, symbolBTCBRL, 0)
	if len(snap.Bids) != 0 {
		t.Fatalf("expected no bid (taker expired), got %d", len(snap.Bids))
	}
	if len(snap.Asks) != 1 {
		t.Fatalf("expected sell maker resting, got %d", len(snap.Asks))
	}
	// Alice's BRL entirely available (taker reserve released); BTC
	// reserved for her resting sell.
	assertBalance(t, "alice BRL", h.balance(alice, assetBRL), "500000", "500000", "0")
	assertBalance(t, "alice BTC", h.balance(alice, assetBTC), "1", "0", "1")

	// Cancelling the remaining sell returns BTC to available.
	h.cancel(sell.OrderID)
	_ = buy
	assertBalance(t, "alice BTC post-cancel", h.balance(alice, assetBTC), "1", "1", "0")
}

func TestMatch_STP_MixedWithOtherMaker(t *testing.T) {
	h := newTestHarness(t)

	// Alice rests ask 0.5 at 500k. Bob's ask 0.5 at 500k goes in
	// after hers (lower FIFO priority at the same price). Then
	// Alice BUYs 1 at 500k.
	//
	// Book head at this point is Alice's own ask (time-priority).
	// STP: skip Alice's ask → match against Bob's ask (0.5 filled).
	// After: taker has 0.5 remaining; skipped Alice-ask is re-
	// inserted; because stpBlockedRest triggers, the taker's 0.5
	// remainder is canceled (EXPIRE_TAKER) rather than rested at
	// 500k which would cross Alice's re-inserted ask.
	h.mustCredit(bob, assetBTC, "0.5")
	h.mustCredit(alice, assetBTC, "0.5")
	h.mustCredit(alice, assetBRL, "500000")

	aliceAsk := h.place(alice, domain.SideSell, "500000", "0.5", domain.TimeInForceGTC)
	bobAsk := h.place(bob, domain.SideSell, "500000", "0.5", domain.TimeInForceGTC)
	_ = aliceAsk
	_ = bobAsk

	buy := h.place(alice, domain.SideBuy, "500000", "1", domain.TimeInForceGTC)
	if buy.Err != nil {
		t.Fatalf("buy failed: %v", buy.Err)
	}
	if len(buy.Trades) != 1 {
		t.Fatalf("expected 1 trade with Bob, got %d", len(buy.Trades))
	}
	if buy.Trades[0].MakerAcct != bob {
		t.Errorf("expected maker=bob, got %s", buy.Trades[0].MakerAcct)
	}
	// Taker is canceled after the partial fill because STP made the
	// remainder unrestable.
	if buy.Status != domain.OrderStatusCanceled {
		t.Errorf("expected Canceled, got %s", buy.Status)
	}

	// After match: Alice's ask still resting (re-inserted); no bids.
	snap, _ := h.engine.BookSnapshot(h.ctx, symbolBTCBRL, 0)
	if len(snap.Asks) != 1 {
		t.Fatalf("expected Alice's ask resting, got %d ask levels", len(snap.Asks))
	}
	assertAmount(t, "resting ask AggQty", mustAmount(t, "0.5"), snap.Asks[0].AggQty)
	if len(snap.Bids) != 0 {
		t.Fatalf("expected no bids (taker STP-expired), got %d", len(snap.Bids))
	}
}

func TestMatch_STP_OnlySameAccount_AllSkipped(t *testing.T) {
	h := newTestHarness(t)

	// Only Alice's own liquidity on the ask side. Alice buys at 500k
	// IOC — no matches, full cancel-and-release.
	h.mustCredit(alice, assetBTC, "1")
	h.mustCredit(alice, assetBRL, "500000")
	h.place(alice, domain.SideSell, "500000", "1", domain.TimeInForceGTC)

	buy := h.place(alice, domain.SideBuy, "500000", "1", domain.TimeInForceIOC)
	if buy.Err != nil {
		t.Fatalf("buy failed: %v", buy.Err)
	}
	if len(buy.Trades) != 0 {
		t.Fatalf("expected no trades, got %d", len(buy.Trades))
	}
	if buy.Status != domain.OrderStatusCanceled {
		t.Errorf("expected Canceled (IOC no fill), got %s", buy.Status)
	}
	assertBalance(t, "alice BRL", h.balance(alice, assetBRL), "500000", "500000", "0")
}

func TestMatch_IOC_CancelsRemainder(t *testing.T) {
	h := newTestHarness(t)

	h.mustCredit(bob, assetBTC, "0.5")
	h.place(bob, domain.SideSell, "500000", "0.5", domain.TimeInForceGTC)

	h.mustCredit(alice, assetBRL, "500000")
	buy := h.place(alice, domain.SideBuy, "500000", "1", domain.TimeInForceIOC)
	if buy.Err != nil {
		t.Fatalf("buy failed: %v", buy.Err)
	}
	if len(buy.Trades) != 1 {
		t.Fatalf("expected 1 trade, got %d", len(buy.Trades))
	}
	if buy.Status != domain.OrderStatusCanceled {
		t.Errorf("expected Canceled, got %s", buy.Status)
	}
	// Alice paid 250000 for 0.5 BTC; remainder 250000 released.
	assertBalance(t, "alice BRL", h.balance(alice, assetBRL), "250000", "250000", "0")
	assertBalance(t, "alice BTC", h.balance(alice, assetBTC), "0.5", "0.5", "0")

	// Book should have no resting Alice order.
	snap, _ := h.engine.BookSnapshot(h.ctx, symbolBTCBRL, 0)
	if len(snap.Bids) != 0 {
		t.Fatalf("expected no resting buy, got %+v", snap.Bids)
	}
}

func TestMatch_FOK_Accepted(t *testing.T) {
	h := newTestHarness(t)

	// 1 BTC across two levels — enough for FOK 1 BTC.
	h.mustCredit(bob, assetBTC, "0.5")
	h.mustCredit(carol, assetBTC, "0.5")
	h.place(bob, domain.SideSell, "500000", "0.5", domain.TimeInForceGTC)
	h.place(carol, domain.SideSell, "510000", "0.5", domain.TimeInForceGTC)

	h.mustCredit(alice, assetBRL, "520000")
	buy := h.place(alice, domain.SideBuy, "520000", "1", domain.TimeInForceFOK)
	if buy.Err != nil {
		t.Fatalf("FOK buy failed: %v", buy.Err)
	}
	if buy.Status != domain.OrderStatusFilled {
		t.Errorf("expected Filled, got %s", buy.Status)
	}
	if len(buy.Trades) != 2 {
		t.Fatalf("expected 2 trades, got %d", len(buy.Trades))
	}
}

func TestMatch_FOK_Rejected_InsufficientLiquidity(t *testing.T) {
	h := newTestHarness(t)

	// Only 0.5 BTC crossing — FOK needs 1.
	h.mustCredit(bob, assetBTC, "0.5")
	h.place(bob, domain.SideSell, "500000", "0.5", domain.TimeInForceGTC)

	h.mustCredit(alice, assetBRL, "520000")
	buy := h.place(alice, domain.SideBuy, "520000", "1", domain.TimeInForceFOK)
	if !errors.Is(buy.Err, ErrInsufficientLiquidity) {
		t.Fatalf("expected ErrInsufficientLiquidity, got %v", buy.Err)
	}
	if buy.Status != domain.OrderStatusRejected {
		t.Errorf("expected Rejected, got %s", buy.Status)
	}

	// Nothing reserved on Alice; Bob's order still resting.
	ab, err := h.engine.Balance(h.ctx, alice)
	if err != nil {
		t.Fatalf("balance: %v", err)
	}
	if br, ok := ab[assetBRL]; ok {
		// Entire 520k must still be available.
		if !br.Reserved.IsZero() {
			t.Errorf("expected 0 reserved, got %s", br.Reserved)
		}
		assertAmount(t, "alice available BRL", mustAmount(t, "520000"), br.Available)
	}

	snap, _ := h.engine.BookSnapshot(h.ctx, symbolBTCBRL, 0)
	if len(snap.Asks) != 1 {
		t.Errorf("expected Bob's ask still resting, got %d asks", len(snap.Asks))
	}
}

func TestMatch_InsufficientBalance_Reject(t *testing.T) {
	h := newTestHarness(t)
	// Alice has no BRL; placing a buy should fail at Reserve.
	h.mustCredit(alice, assetBRL, "100")
	res := h.place(alice, domain.SideBuy, "500000", "1", domain.TimeInForceGTC)
	if res.Err == nil {
		t.Fatalf("expected failure on insufficient balance")
	}
	if !errors.Is(res.Err, account.ErrInsufficientAvailable) {
		t.Errorf("expected ErrInsufficientAvailable (wrapped), got %v", res.Err)
	}
	if res.Status != domain.OrderStatusRejected {
		t.Errorf("expected Rejected, got %s", res.Status)
	}
	// Book untouched.
	snap, _ := h.engine.BookSnapshot(h.ctx, symbolBTCBRL, 0)
	if len(snap.Bids) != 0 || len(snap.Asks) != 0 {
		t.Errorf("expected empty book, got %d/%d", len(snap.Bids), len(snap.Asks))
	}
}

func TestMatch_Overflow_Notional_Reject(t *testing.T) {
	h := newTestHarness(t)
	// Representable ranges at Scale=8:
	//   money.Parse("92233720368") → raw ≈ 9.22e18 (near MaxInt64).
	// Any price*qty whose true scaled product exceeds MaxInt64
	// after the /1e8 truncation triggers ErrOverflow. We pick
	// price=1e10 and qty=1e10: raw=1e18 each, raw_product=1e36,
	// result=1e28 → overflows int64 (~9.22e18).
	//
	// We cannot Credit that much BRL (the Amount scale overflows
	// long before), so the overflow rejection fires at reservation
	// time without any credit — money.Notional is called before
	// Reserve.
	res := h.place(alice, domain.SideBuy, "10000000000", "10000000000", domain.TimeInForceGTC)
	if res.Err == nil {
		t.Fatalf("expected overflow rejection, got %+v", res)
	}
	if !errors.Is(res.Err, ErrOverflow) {
		t.Errorf("expected ErrOverflow, got %v", res.Err)
	}
}

func TestMatch_PriceTimePriority(t *testing.T) {
	h := newTestHarness(t)

	// Two sellers at the SAME price. First to post should match first.
	h.mustCredit(bob, assetBTC, "1")
	h.mustCredit(carol, assetBTC, "1")
	first := h.place(bob, domain.SideSell, "500000", "1", domain.TimeInForceGTC)
	second := h.place(carol, domain.SideSell, "500000", "1", domain.TimeInForceGTC)

	h.mustCredit(alice, assetBRL, "500000")
	buy := h.place(alice, domain.SideBuy, "500000", "1", domain.TimeInForceGTC)
	if len(buy.Trades) != 1 {
		t.Fatalf("expected 1 trade (exact taker qty), got %d", len(buy.Trades))
	}
	if buy.Trades[0].MakerOrder != first.OrderID {
		t.Errorf("expected Bob (first) matched first, got %s (Carol=%s)", buy.Trades[0].MakerOrder, second.OrderID)
	}
}
