# TGTD Exporter

Prometheus exporter for TGTD (Linux SCSI Target) daemon metrics.

## Overview

The TGTD exporter scrapes statistics from the TGTD daemon via `tgtadm` and exposes them as Prometheus metrics. It monitors SCSI target activity including read/write operations and error counts.

## Metrics

| Metric | Type | Description |
|--------|------|-------------|
| `tgtd_read_submitted_bytes` | Counter | Read bytes submitted |
| `tgtd_read_submitted_commands` | Counter | Read commands submitted |
| `tgtd_read_completed_bytes` | Counter | Read bytes completed |
| `tgtd_read_completed_commands` | Counter | Read commands completed |
| `tgtd_write_submitted_bytes` | Counter | Write bytes submitted |
| `tgtd_write_submitted_commands` | Counter | Write commands submitted |
| `tgtd_write_completed_bytes` | Counter | Write bytes completed |
| `tgtd_write_completed_commands` | Counter | Write commands completed |
| `tgtd_errors` | Counter | Error count |

All metrics include labels: `tid`, `sid`, `lun`, `image_id`

## Requirements

- TGTD daemon installed
- `tgtadm` binary at `/usr/sbin/tgtadm`
- TGTD socket directory (default: `/var/run/tgtd`)

## Installation

```bash
# Clone and build
git clone https://github.com/yourorg/tgt-exporter.git
cd tgt-exporter
go build -o tgt_exporter .
```

## Usage

```bash
./tgt_exporter --tgtd.sockdir-path=/var/run/tgtd --web.listen-address=":9101"
```

### Flags

| Flag | Default | Description |
|------|---------|-------------|
| `--web.listen-address` | `:9101` | Address to listen on |
| `--web.telemetry-path` | `/metrics` | Path for metrics endpoint |
| `--tgtd.sockdir-path` | `/var/run/tgtd` | TGTD socket directory |

### Docker

```bash
docker build -t tgt-exporter .
docker run -d \
  --network host \
  -p 9101:9101 \
  tgt-exporter --tgtd.sockdir-path=/var/run/tgtd
```

## Prometheus Configuration

```yaml
scrape_configs:
  - job_name: 'tgtd'
    static_configs:
      - targets: ['localhost:9101']
```

## Development

```bash
# Run tests
go test -v ./...

# Run linter
golangci-lint run

# Build
go build -o tgt_exporter .
```

## License

[GNU Affero General Public License v3](LICENSE)