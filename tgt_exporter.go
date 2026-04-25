package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-kit/log"
	"github.com/go-kit/log/level"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/prometheus/common/promlog"
	"github.com/prometheus/common/promlog/flag"
	"github.com/prometheus/exporter-toolkit/web"
	webflag "github.com/prometheus/exporter-toolkit/web/kingpinflag"
	"gopkg.in/alecthomas/kingpin.v2"
)

const (
	namespace   = "tgtd"
	numFields   = 12
	socketDir   = "/var/run/tgtd"
	tgtadmPath  = "/usr/sbin/tgtadm"
	queryTimeout = 30 * time.Second
)

// Custom errors for better error handling
var (
	ErrSocketDirNotFound  = errors.New("socket directory not found")
	ErrTgtadmNotFound     = errors.New("tgtadm binary not found")
	ErrSocketNotFound     = errors.New("no TGTD sockets found")
	ErrStatsFetchFailed   = errors.New("failed to fetch stats from tgtadm")
)

// Stats represents TGTD target statistics
type Stats struct {
	TID     string `json:"tid"`
	LUN     string `json:"lun"`
	SID     string `json:"sid"`
	ImageID string `json:"image_id"`

	ReadSubmittedBytes  float64 `json:"read_submitted_bytes"`
	ReadSubmittedCmd    float64 `json:"read_submitted_commands"`
	ReadCompletedBytes  float64 `json:"read_completed_bytes"`
	ReadCompletedCmd    float64 `json:"read_completed_commands"`

	WriteSubmittedBytes  float64 `json:"write_submitted_bytes"`
	WriteSubmittedCmd    float64 `json:"write_submitted_commands"`
	WriteCompletedBytes  float64 `json:"write_completed_bytes"`
	WriteCompletedCmd    float64 `json:"write_completed_commands"`

	Errors float64 `json:"errors"`
}

// field indices for parsing tgtadm output
type field int

const (
	fieldTID field = iota
	fieldLUN
	fieldSID
	fieldReadSubmittedBytes
	fieldReadSubmittedCmd
	fieldReadCompletedBytes
	fieldReadCompletedCmd
	fieldWriteSubmittedBytes
	fieldWriteSubmittedCmd
	fieldWriteCompletedBytes
	fieldWriteCompletedCmd
	fieldErrors
)

// collector implements prometheus.Collector
type collector struct {
	metrics []metricInfo
	logger  log.Logger
	sockDir string
}

type metricInfo struct {
	desc    *prometheus.Desc
	getValue func(Stats) float64
}

type metricDef struct {
	name string
	help string
	getter func(Stats) float64
}

// buildMetricDefs returns all metric definitions
func buildMetricDefs() []metricDef {
	return []metricDef{
		{name: "read_submitted_bytes", help: "Total bytes read from storage", getter: func(s Stats) float64 { return s.ReadSubmittedBytes }},
		{name: "read_submitted_commands", help: "Total read commands submitted", getter: func(s Stats) float64 { return s.ReadSubmittedCmd }},
		{name: "read_completed_bytes", help: "Total bytes read completed", getter: func(s Stats) float64 { return s.ReadCompletedBytes }},
		{name: "read_completed_commands", help: "Total read commands completed", getter: func(s Stats) float64 { return s.ReadCompletedCmd }},
		{name: "write_submitted_bytes", help: "Total bytes written to storage", getter: func(s Stats) float64 { return s.WriteSubmittedBytes }},
		{name: "write_submitted_commands", help: "Total write commands submitted", getter: func(s Stats) float64 { return s.WriteSubmittedCmd }},
		{name: "write_completed_bytes", help: "Total bytes written completed", getter: func(s Stats) float64 { return s.WriteCompletedBytes }},
		{name: "write_completed_commands", help: "Total write commands completed", getter: func(s Stats) float64 { return s.WriteCompletedCmd }},
		{name: "errors", help: "Total error count", getter: func(s Stats) float64 { return s.Errors }},
	}
}

// newCollector creates a new collector instance
func newCollector(sockDir string, logger log.Logger) *collector {
	logger = log.With(logger, "component", "collector")

	labels := []string{"tid", "sid", "lun", "image_id"}
	defs := buildMetricDefs()

	metrics := make([]metricInfo, len(defs))
	for i, def := range defs {
		metrics[i] = metricInfo{
			desc:     prometheus.NewDesc(prometheus.BuildFQName(namespace, "", def.name), def.help, labels, nil),
			getValue: def.getter,
		}
		level.Debug(logger).Log("msg", "registered metric", "name", def.name)
	}

	return &collector{
		metrics: metrics,
		logger:  logger,
		sockDir: sockDir,
	}
}

// Describe implements prometheus.Collector
func (c *collector) Describe(ch chan<- *prometheus.Desc) {
	for _, m := range c.metrics {
		ch <- m.desc
	}
}

// Collect implements prometheus.Collector
func (c *collector) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), queryTimeout)
	defer cancel()

	sockets, err := findSockets(c.sockDir, c.logger)
	if err != nil {
		level.Error(c.logger).Log("msg", "failed to find sockets", "err", err)
		return
	}

	if len(sockets) == 0 {
		level.Warn(c.logger).Log("msg", "no sockets found", "dir", c.sockDir)
		return
	}

	wg := new(sync.WaitGroup)
	for _, socket := range sockets {
		wg.Add(1)
		go c.collectSocket(ctx, wg, socket, ch)
	}
	wg.Wait()
}

// collectSocket gathers metrics for a single socket
func (c *collector) collectSocket(ctx context.Context, wg *sync.WaitGroup, socket string, ch chan<- prometheus.Metric) {
	defer wg.Done()

	statsList, err := fetchStats(ctx, c.sockDir, socket, c.logger)
	if err != nil {
		level.Error(c.logger).Log("msg", "failed to fetch stats", "socket", socket, "err", err)
		return
	}

	for _, stats := range statsList {
		for _, m := range c.metrics {
			ch <- prometheus.MustNewConstMetric(m.desc, prometheus.CounterValue, m.getValue(stats), stats.TID, stats.SID, stats.LUN, stats.ImageID)
		}
	}
}

// findSockets discovers TGTD socket files in the given directory
func findSockets(dir string, logger log.Logger) ([]string, error) {
	logger = log.With(logger, "function", "findSockets")

	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %v", ErrSocketDirNotFound, dir, err)
	}

	seen := make(map[string]bool)
	var sockets []string

	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			level.Debug(logger).Log("msg", "failed to get file info", "file", entry.Name(), "err", err)
			continue
		}

		// Skip default socket
		if info.Name() == "socket.0" {
			continue
		}

		// Only include socket files
		if info.Mode().Type() != fs.ModeSocket {
			continue
		}

		name := strings.TrimSuffix(info.Name(), filepath.Ext(info.Name()))

		// Skip duplicates
		if seen[name] {
			level.Debug(logger).Log("msg", "duplicate socket skipped", "name", name)
			continue
		}
		seen[name] = true

		sockets = append(sockets, name)
		level.Debug(logger).Log("msg", "found socket", "name", name)
	}

	return sockets, nil
}

// fetchStats retrieves statistics from tgtadm for a specific socket
func fetchStats(ctx context.Context, sockDir, socketName string, logger log.Logger) ([]Stats, error) {
	logger = log.With(logger, "function", "fetchStats", "socket", socketName)

	cmd := exec.CommandContext(ctx, tgtadmPath, "--mode", "system", "--op", "stat")
	cmd.Env = append(cmd.Environ(), fmt.Sprintf("TGT_IPC_SOCKET=%s/%s", sockDir, socketName))

	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("%w: %v (output: %s)", ErrStatsFetchFailed, err, string(out))
	}

	var statsList []Stats
	lines := strings.Split(string(out), "\n")

	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) != numFields {
			continue
		}

		stats, err := parseStats(fields, socketName)
		if err != nil {
			level.Debug(logger).Log("msg", "failed to parse line", "line", line, "err", err)
			continue
		}

		statsList = append(statsList, stats)
	}

	level.Debug(logger).Log("msg", "fetched stats", "count", len(statsList))
	return statsList, nil
}

// parseStats converts raw fields to Stats struct
func parseStats(fields []string, socketName string) (Stats, error) {
	parseField := func(f field) float64 {
		v, _ := strconv.ParseFloat(fields[int(f)], 64)
		return v
	}

	return Stats{
		ImageID:            socketName,
		TID:                fields[fieldTID],
		LUN:                fields[fieldLUN],
		SID:                fields[fieldSID],
		ReadSubmittedBytes: parseField(fieldReadSubmittedBytes),
		ReadSubmittedCmd:   parseField(fieldReadSubmittedCmd),
		ReadCompletedBytes: parseField(fieldReadCompletedBytes),
		ReadCompletedCmd:   parseField(fieldReadCompletedCmd),
		WriteSubmittedBytes: parseField(fieldWriteSubmittedBytes),
		WriteSubmittedCmd:   parseField(fieldWriteSubmittedCmd),
		WriteCompletedBytes: parseField(fieldWriteCompletedBytes),
		WriteCompletedCmd:   parseField(fieldWriteCompletedCmd),
		Errors:              parseField(fieldErrors),
	}, nil
}

// dependencyChecker validates required dependencies
type dependencyChecker struct {
	sockDir string
	logger  log.Logger
}

// check validates all dependencies are available
func (dc *dependencyChecker) check() error {
	if _, err := os.ReadDir(dc.sockDir); err != nil {
		return fmt.Errorf("%w: %s: %v", ErrSocketDirNotFound, dc.sockDir, err)
	}

	if _, err := os.Stat(tgtadmPath); err != nil {
		return fmt.Errorf("%w: %s: %v", ErrTgtadmNotFound, tgtadmPath, err)
	}

	return nil
}

func main() {
	var (
		webConfig   = webflag.AddFlags(kingpin.CommandLine, ":9101")
		metricsPath = kingpin.Flag("web.telemetry-path", "Path for metrics endpoint").Default("/metrics").String()
		sockDir     = kingpin.Flag("tgtd.sockdir-path", "TGTD socket directory").Default(socketDir).String()
	)

	promlogConfig := &promlog.Config{}
	flag.AddFlags(kingpin.CommandLine, promlogConfig)
	kingpin.HelpFlag.Short('h')
	kingpin.Parse()

	logger := promlog.New(promlogConfig)
	logger = log.With(logger, "app", "tgt-exporter", "version", "1.0.0")

	// Check dependencies
	dc := dependencyChecker{sockDir: *sockDir, logger: logger}
	if err := dc.check(); err != nil {
		level.Error(logger).Log("msg", "dependency check failed", "err", err)
		os.Exit(1)
	}

	level.Info(logger).Log("msg", "dependencies OK", "socket_dir", *sockDir)

	// Create collector
	c := newCollector(*sockDir, logger)
	prometheus.MustRegister(c)

	// Setup HTTP handlers
	http.Handle(*metricsPath, promhttp.Handler())
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<html><head><title>TGTD Exporter</title></head><body><h1>TGTD Exporter</h1><p><a href="` + *metricsPath + `">Metrics</a></p></body></html>`))
	})

	// Start server
	srv := &http.Server{}
	if err := web.ListenAndServe(srv, webConfig, logger); err != nil {
		level.Error(logger).Log("msg", "server failed", "err", err)
		os.Exit(1)
	}
}