package engine

import "log/slog"

type Option func(*Engine)

func WithClock(c Clock) Option {
	return func(e *Engine) {
		if c != nil {
			e.clock = c
		}
	}
}

func WithIDGen(g IDGen) Option {
	return func(e *Engine) {
		if g != nil {
			e.idgen = g
		}
	}
}

func WithCommandBuffer(n int) Option {
	return func(e *Engine) {
		if n < 1 {
			n = 1
		}
		e.commandBuffer = n
	}
}

func WithEventBuffer(n int) Option {
	return func(e *Engine) {
		if n < 1 {
			n = 1
		}
		e.eventBuffer = n
	}
}

func WithLogger(l *slog.Logger) Option {
	return func(e *Engine) {
		if l != nil {
			e.logger = l
		}
	}
}
