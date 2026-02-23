package metrics

import (
	"event-service/internal/stats"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
)

var (
	HTTPRequestDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "http_request_duration_seconds",
			Help:    "HTTP request duration in seconds.",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"method", "path", "status"},
	)

	HTTPRequestsTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "http_requests_total",
			Help: "Total number of HTTP requests.",
		},
		[]string{"method", "path", "status"},
	)
)

// WorkerStatsCollector exports stats.Stats fields as Prometheus gauges.
type WorkerStatsCollector struct {
	stats         *stats.Stats
	enqueuedDesc  *prometheus.Desc
	processedDesc *prometheus.Desc
	failedDesc    *prometheus.Desc
	queueFullDesc *prometheus.Desc
}

func NewWorkerStatsCollector(s *stats.Stats) *WorkerStatsCollector {
	return &WorkerStatsCollector{
		stats:         s,
		enqueuedDesc:  prometheus.NewDesc("worker_events_enqueued_total", "Total events enqueued for processing.", nil, nil),
		processedDesc: prometheus.NewDesc("worker_events_processed_total", "Total events successfully processed.", nil, nil),
		failedDesc:    prometheus.NewDesc("worker_events_failed_total", "Total events that exhausted all retry attempts.", nil, nil),
		queueFullDesc: prometheus.NewDesc("worker_queue_full_total", "Total times enqueue was rejected because the queue was full.", nil, nil),
	}
}

func (c *WorkerStatsCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- c.enqueuedDesc
	ch <- c.processedDesc
	ch <- c.failedDesc
	ch <- c.queueFullDesc
}

func (c *WorkerStatsCollector) Collect(ch chan<- prometheus.Metric) {
	snap := c.stats.Snapshot()
	ch <- prometheus.MustNewConstMetric(c.enqueuedDesc, prometheus.CounterValue, float64(snap.EventsEnqueued))
	ch <- prometheus.MustNewConstMetric(c.processedDesc, prometheus.CounterValue, float64(snap.EventsProcessed))
	ch <- prometheus.MustNewConstMetric(c.failedDesc, prometheus.CounterValue, float64(snap.EventsFailed))
	ch <- prometheus.MustNewConstMetric(c.queueFullDesc, prometheus.CounterValue, float64(snap.QueueFullErrors))
}

// DBPoolCollector exports pgxpool connection stats as Prometheus gauges.
type DBPoolCollector struct {
	pool         *pgxpool.Pool
	totalDesc    *prometheus.Desc
	idleDesc     *prometheus.Desc
	acquiredDesc *prometheus.Desc
	maxConnsDesc *prometheus.Desc
}

func NewDBPoolCollector(pool *pgxpool.Pool) *DBPoolCollector {
	return &DBPoolCollector{
		pool:         pool,
		totalDesc:    prometheus.NewDesc("db_pool_total_conns", "Total number of connections in the pool.", nil, nil),
		idleDesc:     prometheus.NewDesc("db_pool_idle_conns", "Number of idle connections in the pool.", nil, nil),
		acquiredDesc: prometheus.NewDesc("db_pool_acquired_conns", "Number of acquired (in-use) connections.", nil, nil),
		maxConnsDesc: prometheus.NewDesc("db_pool_max_conns", "Maximum number of connections allowed in the pool.", nil, nil),
	}
}

func (c *DBPoolCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- c.totalDesc
	ch <- c.idleDesc
	ch <- c.acquiredDesc
	ch <- c.maxConnsDesc
}

func (c *DBPoolCollector) Collect(ch chan<- prometheus.Metric) {
	s := c.pool.Stat()
	ch <- prometheus.MustNewConstMetric(c.totalDesc, prometheus.GaugeValue, float64(s.TotalConns()))
	ch <- prometheus.MustNewConstMetric(c.idleDesc, prometheus.GaugeValue, float64(s.IdleConns()))
	ch <- prometheus.MustNewConstMetric(c.acquiredDesc, prometheus.GaugeValue, float64(s.AcquiredConns()))
	ch <- prometheus.MustNewConstMetric(c.maxConnsDesc, prometheus.GaugeValue, float64(s.MaxConns()))
}

// MustRegister registers all metrics with the default Prometheus registry.
func MustRegister(workerStats *stats.Stats, dbPool *pgxpool.Pool) {
	prometheus.MustRegister(
		HTTPRequestDuration,
		HTTPRequestsTotal,
		NewWorkerStatsCollector(workerStats),
		NewDBPoolCollector(dbPool),
	)
}
