package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-kit/log"
	"github.com/prometheus/client_golang/prometheus"
)

func TestCollectorDescribeWithTimeout(t *testing.T) {
	logger := log.NewNopLogger()
	c := newCollector("/var/run/tgtd", logger)

	descCh := make(chan *prometheus.Desc, 100)
	done := make(chan struct{})

	go func() {
		c.Describe(descCh)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
	}
	close(descCh)

	var descs []*prometheus.Desc
	for d := range descCh {
		descs = append(descs, d)
	}

	expected := []string{
		"tgtd_read_submitted_bytes",
		"tgtd_read_submitted_commands",
		"tgtd_read_completed_bytes",
		"tgtd_read_completed_commands",
		"tgtd_write_submitted_bytes",
		"tgtd_write_submitted_commands",
		"tgtd_write_completed_bytes",
		"tgtd_write_completed_commands",
		"tgtd_errors",
	}

	if len(descs) != len(expected) {
		t.Fatalf("expected %d descriptors, got %d", len(expected), len(descs))
	}

	for _, name := range expected {
		found := false
		for _, d := range descs {
			if d.String() != "" && contains(d.String(), name) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected metric %q not found", name)
		}
	}
}

func TestCollectorCollectEmpty(t *testing.T) {
	t.Skip("Collector integration test - requires TGTD socket")
}

func TestFindSockets(t *testing.T) {
	t.Skip("socket creation requires root")
}

func TestFindSocketsSkipsDefault(t *testing.T) {
	tmpDir := t.TempDir()
	logger := log.NewNopLogger()

	names := []string{"socket.0", "socket.1", "socket.2"}
	for _, name := range names {
		socketFile := filepath.Join(tmpDir, name)
		if err := os.WriteFile(socketFile, []byte{}, 0666); err != nil {
			continue
		}
		os.Chmod(socketFile, fs.ModeSocket)
	}

	sockets, err := findSockets(tmpDir, logger)
	if err != nil {
		t.Fatalf("findSockets failed: %v", err)
	}

	found := false
	for _, s := range sockets {
		if s == "socket.0" {
			found = true
			break
		}
	}
	if found {
		t.Error("socket.0 should be skipped")
	}
}

func TestBuildMetricDefs(t *testing.T) {
	defs := buildMetricDefs()

	if len(defs) != 9 {
		t.Errorf("expected 9 metric definitions, got %d", len(defs))
	}

	expected := []string{
		"read_submitted_bytes",
		"read_submitted_commands",
		"read_completed_bytes",
		"read_completed_commands",
		"write_submitted_bytes",
		"write_submitted_commands",
		"write_completed_bytes",
		"write_completed_commands",
		"errors",
	}

	for i, name := range expected {
		if defs[i].name != name {
			t.Errorf("metric %d: expected %q, got %q", i, name, defs[i].name)
		}
		if defs[i].getter == nil {
			t.Errorf("metric %d: getter is nil", i)
		}
	}
}

func TestParseStats(t *testing.T) {
	fields := []string{"1", "2", "3", "100", "10", "50", "5", "200", "20", "80", "8", "0"}

	stats, err := parseStats(fields, "test-socket")
	if err != nil {
		t.Fatalf("parseStats failed: %v", err)
	}

	if stats.TID != "1" {
		t.Errorf("TID: expected 1, got %s", stats.TID)
	}
	if stats.LUN != "2" {
		t.Errorf("LUN: expected 2, got %s", stats.LUN)
	}
	if stats.SID != "3" {
		t.Errorf("SID: expected 3, got %s", stats.SID)
	}
	if stats.ReadSubmittedBytes != 100 {
		t.Errorf("ReadSubmittedBytes: expected 100, got %f", stats.ReadSubmittedBytes)
	}
	if stats.Errors != 0 {
		t.Errorf("Errors: expected 0, got %f", stats.Errors)
	}
}

func contains(s, substr string) bool {
	return strings.Contains(s, substr)
}