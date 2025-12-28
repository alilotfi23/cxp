# Contributing to container-exporter

Thank you for your interest in contributing! This document outlines the process.

## Development environment

- **Go 1.22+** — [Install Go](https://go.dev/dl/)
- **Docker** — needed only for integration testing and running the exporter locally.
- **golangci-lint** (optional) — `brew install golangci-lint` or see [golangci-lint docs](https://golangci-lint.run/usage/install/).

## Getting started

```bash
# Clone the repository
git clone https://github.com/alilotfi23/container-exporter.git
cd container-exporter

# Download dependencies
make deps

# Run tests
make test

# Build locally
make build
```

## Making changes

1. **Fork** the repository and create a feature branch from `main`.
2. **Write code** — follow the existing style (run `gofmt`, match naming conventions).
3. **Add tests** for new behaviour. Tests live alongside source files as `*_test.go`.
4. **Run the full suite:**

   ```bash
   make test
   ```

5. **Lint:**

   ```bash
   make lint
   ```

6. **Commit** using [Conventional Commits](https://www.conventionalcommits.org/):

   ```
   <type>(<scope>): <description>

   [optional body]
   ```

   Types: `feat`, `fix`, `docs`, `test`, `refactor`, `chore`, `ci`.

   Example: `feat(metrics): add network byte counter per interface`

7. **Push** to your fork and open a Pull Request against `main`.

## Pull request checklist

- [ ] All existing tests pass (`make test`).
- [ ] New functionality is covered by tests.
- [ ] Linting passes with no new warnings (`make lint`).
- [ ] Commit messages follow [Conventional Commits](https://www.conventionalcommits.org/).
- [ ] CHANGELOG.md is updated for user-facing changes (see below).

## Updating the CHANGELOG

Add an entry under the `## [Unreleased]` section at the top of `CHANGELOG.md`:

```markdown
## [Unreleased]

### Added
- Your new feature description (#PR number).
```

Use the categories **Added**, **Changed**, **Fixed**, **Removed** as defined by [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## Versioning

This project uses [Semantic Versioning](https://semver.org/). Version bumps are handled automatically by the CI pipeline based on Conventional Commit messages:

| Commit type          | Version bump |
|----------------------|-------------|
| `feat:`              | **minor**   |
| `fix:`               | **patch**   |
| `BREAKING CHANGE:`   | **major**   |
| Other types          | none (no release) |

## Project structure

```
.
├── cmd/cxp/            # Application entrypoint
├── internal/
│   ├── config/         # Environment-based configuration
│   ├── dockerstats/    # Pure stats calculation & parsing
│   ├── metrics/        # Prometheus metric definitions & collect loop
│   └── server/         # HTTP route wiring
├── .github/workflows/  # CI pipelines
├── Dockerfile          # Multi-stage distroless build
├── docker-compose.yml  # Development setup
└── prometheus.yml      # Scrape config
```

## Reporting issues

When filing a bug, please include:

- Go version (`go version`).
- Docker version (`docker version`).
- Exporter version or commit hash.
- Relevant log output.
- Steps to reproduce.
