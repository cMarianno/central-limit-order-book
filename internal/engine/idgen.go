package engine

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/cMarianno/clob/internal/domain"
)

// IDGen mints order/trade identifiers; implementations must be concurrency-safe.
type IDGen interface {
	NewOrderID() domain.OrderID
	NewTradeID() domain.TradeID
}

// SequentialIDGen yields "<prefix>-<n>" IDs for tests.
type SequentialIDGen struct {
	orderPrefix string
	tradePrefix string
	orderN      atomic.Uint64
	tradeN      atomic.Uint64
}

func NewSequentialIDGen(orderPrefix, tradePrefix string) *SequentialIDGen {
	if orderPrefix == "" {
		orderPrefix = "order"
	}
	if tradePrefix == "" {
		tradePrefix = "trade"
	}
	return &SequentialIDGen{
		orderPrefix: orderPrefix,
		tradePrefix: tradePrefix,
	}
}

func (g *SequentialIDGen) NewOrderID() domain.OrderID {
	n := g.orderN.Add(1)
	prefix := g.orderPrefix
	if prefix == "" {
		prefix = "order"
	}
	return domain.OrderID(fmt.Sprintf("%s-%d", prefix, n))
}

func (g *SequentialIDGen) NewTradeID() domain.TradeID {
	n := g.tradeN.Add(1)
	prefix := g.tradePrefix
	if prefix == "" {
		prefix = "trade"
	}
	return domain.TradeID(fmt.Sprintf("%s-%d", prefix, n))
}

// RandomIDGen yields 128-bit hex identifiers from crypto/rand.
type RandomIDGen struct {
	mu          sync.Mutex
	orderPrefix string
	tradePrefix string
}

func NewRandomIDGen(orderPrefix, tradePrefix string) *RandomIDGen {
	if orderPrefix == "" {
		orderPrefix = "ord"
	}
	if tradePrefix == "" {
		tradePrefix = "trd"
	}
	return &RandomIDGen{
		orderPrefix: orderPrefix,
		tradePrefix: tradePrefix,
	}
}

func (g *RandomIDGen) NewOrderID() domain.OrderID {
	return domain.OrderID(g.hexString(g.orderPrefix))
}

func (g *RandomIDGen) NewTradeID() domain.TradeID {
	return domain.TradeID(g.hexString(g.tradePrefix))
}

func (g *RandomIDGen) hexString(prefix string) string {
	var buf [16]byte
	g.mu.Lock()
	_, err := rand.Read(buf[:])
	g.mu.Unlock()
	if err != nil {
		// crypto/rand shouldn't fail on a healthy host; loud fallback
		return prefix + "-randfail"
	}
	return prefix + "-" + hex.EncodeToString(buf[:])
}
