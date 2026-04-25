# AGENTS.md - TGTD Exporter

**Go 1.21** | Prometheus exporter for TGTD (Linux SCSI Target)

## Build & Test
```bash
go build -o tgt_exporter .
go test -v ./...
golangci-lint run
```

## Architecture
- Single package: `main`
- Entry: `tgt_exporter.go`
- Uses `context.Context` for timeout-aware operations
- Custom errors: `ErrSocketDirNotFound`, `ErrTgtadmNotFound`, `ErrSocketNotFound`, `ErrStatsFetchFailed`
- Metrics defined in `buildMetricDefs()` - returns `[]metricDef`
- Stats parsing via `parseStats(fields, socketName)`

## Key Constraints
- Requires `tgtadm` binary (default: `/usr/sbin/tgtadm`)
- Requires TGTD socket directory (default: `/var/run/tgtd`)
- Metrics labels: `tid`, `sid`, `lun`, `image_id` (label order!)
- HTTP default port: `9101`
- Query timeout: 30 seconds

## Gotchas
- `field` type (iota enum) must cast to `int` when indexing fields slice
- `dependencyChecker` validates socket dir + tgtadm at startup
- Error wrapping: use single `%w` per `fmt.Errorf` call
- File.Info() error must be checked in directory iteration
- `findSockets` and `fetchStats` now take `context.Context`

## CI/Lint
- `.golangci.yml`: staticcheck, promlinter, gosimple enabled
- Go version in workflows matches go.mod