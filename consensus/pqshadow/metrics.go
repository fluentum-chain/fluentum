package pqshadow

import (
	"sync"
	"sync/atomic"

	"github.com/prometheus/client_golang/prometheus"
)

// Stats is a point-in-time snapshot of shadow verifier counters.
type Stats struct {
	BlocksChecked           uint64
	BlocksPassed            uint64
	BlocksFailed            uint64
	SignaturesPassed        uint64
	SignaturesFailed        uint64
	NonHybridPubKeys        uint64
	MismatchAlerts          uint64
	LastCheckedHeight       int64
	ConsecutivePassedBlocks int64
}

// Metrics tracks shadow pure-PQ verification results via both atomic counters
// (for in-process inspection and tests) and optional Prometheus collectors.
type Metrics struct {
	blocksChecked           atomic.Uint64
	blocksPassed            atomic.Uint64
	blocksFailed            atomic.Uint64
	signaturesPassed        atomic.Uint64
	signaturesFailed        atomic.Uint64
	nonHybridPubKeys        atomic.Uint64
	mismatchAlerts          atomic.Uint64
	lastCheckedHeight       atomic.Int64
	consecutivePassedBlocks atomic.Int64

	promBlocksChecked     prometheus.Counter
	promBlocksPassed      prometheus.Counter
	promBlocksFailed      prometheus.Counter
	promSignaturesPassed  prometheus.Counter
	promSignaturesFailed  prometheus.Counter
	promNonHybridPubKeys  prometheus.Counter
	promMismatchAlerts    prometheus.Counter
	promLastCheckedHeight prometheus.Gauge
	promConsecutivePassed prometheus.Gauge
}

// NewMetrics returns a standalone Metrics instance with atomic counters only
// (no Prometheus registration). Useful for unit tests.
func NewMetrics() *Metrics {
	return &Metrics{}
}

// NewPrometheusMetrics creates a Metrics instance registered with reg.
// If reg is nil, prometheus.DefaultRegisterer is used.
func NewPrometheusMetrics(reg prometheus.Registerer) *Metrics {
	if reg == nil {
		reg = prometheus.DefaultRegisterer
	}
	m := &Metrics{
		promBlocksChecked: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: "fluentum",
			Subsystem: "pq_shadow",
			Name:      "blocks_checked_total",
			Help:      "Total committed blocks inspected by the ML-DSA-65 shadow commit verifier.",
		}),
		promBlocksPassed: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: "fluentum",
			Subsystem: "pq_shadow",
			Name:      "blocks_passed_total",
			Help:      "Total committed blocks whose commit signatures passed pure ML-DSA-65 shadow verification.",
		}),
		promBlocksFailed: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: "fluentum",
			Subsystem: "pq_shadow",
			Name:      "blocks_failed_total",
			Help:      "Total committed blocks that failed pure ML-DSA-65 shadow verification (logged only; never halts consensus).",
		}),
		promSignaturesPassed: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: "fluentum",
			Subsystem: "pq_shadow",
			Name:      "signatures_passed_total",
			Help:      "Total individual hybrid commit signatures whose ML-DSA-65 half verified.",
		}),
		promSignaturesFailed: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: "fluentum",
			Subsystem: "pq_shadow",
			Name:      "signatures_failed_total",
			Help:      "Total individual hybrid commit signatures whose ML-DSA-65 half failed verification.",
		}),
		promNonHybridPubKeys: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: "fluentum",
			Subsystem: "pq_shadow",
			Name:      "non_hybrid_pubkeys_total",
			Help:      "Total commit signers with a missing or non-hybrid validator public key.",
		}),
		promMismatchAlerts: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: "fluentum",
			Subsystem: "pq_shadow",
			Name:      "mismatch_alerts_total",
			Help:      "Total shadow verification mismatch alerts emitted.",
		}),
		promLastCheckedHeight: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "fluentum",
			Subsystem: "pq_shadow",
			Name:      "last_checked_height",
			Help:      "Last block commit height inspected by the ML-DSA-65 shadow verifier.",
		}),
		promConsecutivePassed: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "fluentum",
			Subsystem: "pq_shadow",
			Name:      "consecutive_passed_blocks",
			Help:      "Consecutive blocks passing the ML-DSA-65 shadow verification gate without mismatch.",
		}),
	}
	collectors := []prometheus.Collector{
		m.promBlocksChecked,
		m.promBlocksPassed,
		m.promBlocksFailed,
		m.promSignaturesPassed,
		m.promSignaturesFailed,
		m.promNonHybridPubKeys,
		m.promMismatchAlerts,
		m.promLastCheckedHeight,
		m.promConsecutivePassed,
	}
	for _, c := range collectors {
		if err := reg.Register(c); err != nil {
			if already, ok := err.(prometheus.AlreadyRegisteredError); ok {
				_ = already
			}
		}
	}
	return m
}

var (
	defaultMetricsOnce sync.Once
	defaultMetrics     *Metrics
)

// DefaultMetrics returns the process-wide Prometheus-backed Metrics singleton.
func DefaultMetrics() *Metrics {
	defaultMetricsOnce.Do(func() {
		defaultMetrics = NewPrometheusMetrics(prometheus.DefaultRegisterer)
	})
	return defaultMetrics
}

func (m *Metrics) record(res Result) {
	if m == nil {
		return
	}
	m.blocksChecked.Add(1)
	if m.promBlocksChecked != nil {
		m.promBlocksChecked.Inc()
	}

	if res.Passed {
		m.blocksPassed.Add(1)
		streak := m.consecutivePassedBlocks.Add(1)
		if m.promBlocksPassed != nil {
			m.promBlocksPassed.Inc()
		}
		if m.promConsecutivePassed != nil {
			m.promConsecutivePassed.Set(float64(streak))
		}
	} else {
		m.blocksFailed.Add(1)
		m.consecutivePassedBlocks.Store(0)
		if m.promBlocksFailed != nil {
			m.promBlocksFailed.Inc()
		}
		if m.promConsecutivePassed != nil {
			m.promConsecutivePassed.Set(0)
		}
	}

	if res.SigsPassed > 0 {
		m.signaturesPassed.Add(uint64(res.SigsPassed))
		if m.promSignaturesPassed != nil {
			m.promSignaturesPassed.Add(float64(res.SigsPassed))
		}
	}
	if res.SigsFailed > 0 {
		m.signaturesFailed.Add(uint64(res.SigsFailed))
		if m.promSignaturesFailed != nil {
			m.promSignaturesFailed.Add(float64(res.SigsFailed))
		}
	}
	if res.NonHybridPubKeys > 0 {
		m.nonHybridPubKeys.Add(uint64(res.NonHybridPubKeys))
		if m.promNonHybridPubKeys != nil {
			m.promNonHybridPubKeys.Add(float64(res.NonHybridPubKeys))
		}
	}
	if len(res.Mismatches) > 0 {
		m.mismatchAlerts.Add(uint64(len(res.Mismatches)))
		if m.promMismatchAlerts != nil {
			m.promMismatchAlerts.Add(float64(len(res.Mismatches)))
		}
	}
	m.lastCheckedHeight.Store(res.Height)
	if m.promLastCheckedHeight != nil {
		m.promLastCheckedHeight.Set(float64(res.Height))
	}
}

// Snapshot returns a consistent copy of the atomic counters.
func (m *Metrics) Snapshot() Stats {
	if m == nil {
		return Stats{}
	}
	return Stats{
		BlocksChecked:           m.blocksChecked.Load(),
		BlocksPassed:            m.blocksPassed.Load(),
		BlocksFailed:            m.blocksFailed.Load(),
		SignaturesPassed:        m.signaturesPassed.Load(),
		SignaturesFailed:        m.signaturesFailed.Load(),
		NonHybridPubKeys:        m.nonHybridPubKeys.Load(),
		MismatchAlerts:          m.mismatchAlerts.Load(),
		LastCheckedHeight:       m.lastCheckedHeight.Load(),
		ConsecutivePassedBlocks: m.consecutivePassedBlocks.Load(),
	}
}
