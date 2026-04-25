# Contributing

Contributions are welcome! Please follow these guidelines.

## Development Setup

```bash
# Clone the repository
git clone https://github.com/yourorg/tgt-exporter.git
cd tgt-exporter

# Install dependencies
go mod download
```

## Making Changes

1. Fork the repository
2. Create a feature branch (`git checkout -b feature/my-feature`)
3. Make your changes
4. Run tests and linter:
   ```bash
   go test -v ./...
   golangci-lint run
   ```
5. Commit your changes (`git commit -am 'Add my feature'`)
6. Push to your fork (`git push origin feature/my-feature`)
7. Create a Pull Request

## Code Style

- Run `go fmt` before committing
- Follow standard Go conventions
- Add comments for exported functions
- Keep dependencies minimal

## Reporting Issues

Open an issue on GitHub with:
- Clear description of the problem
- Steps to reproduce
- Expected vs actual behavior