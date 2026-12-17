# Cherriva Marketplace

Cherriva is a marketplace platform with a Go backend and React applications for customers, back-office operators, and sellers.

## What is in this repository

- **Go API** in `apps/api`
- **React and TypeScript applications** in `apps/storefront-web`, `apps/backoffice-web`, and `apps/seller-portal-web`
- **Shared contracts and packages** in `packages`
- **PostgreSQL persistence** and **Redis-backed caching**
- **Database migrations** in `db/migrations`
- **Container and deployment configuration** in `deploy`

## Engineering practices

The repository includes automated checks for the Go API and web applications. Continuous integration runs Go tests with the race detector, `go vet`, TypeScript checks, frontend tests, production builds, container smoke tests, and contract checks.

## Repository layout

```text
apps/
  api/                    Go backend
  backoffice-web/         Back-office application
  seller-portal-web/      Seller application
  storefront-web/         Customer storefront
packages/                 Shared contracts and libraries
db/migrations/            Database migrations
deploy/                   Container and deployment configuration
.github/workflows/        CI and deployment workflows
```

## Local development

### Prerequisites

- Go 1.23 or later
- Node.js 20 or later
- npm
- PostgreSQL
- Redis for cache-enabled development

### API checks

```sh
cd apps/api
go test -race ./...
go vet ./...
```

### Web checks

Each web application has its own `npm ci`, lint, test, and build commands. The complete CI workflow in `.github/workflows/ci.yml` is the authoritative reference for the supported checks.

The repository also contains a Windows-oriented local launcher and a longer [local-development guide](docs/local-development.md) for contributors who need the full multi-service setup. The broader [documentation map](docs/README.md) links to architecture, product, delivery, and deployment references.

## Project status

The platform is under active development. Product behavior, APIs, and deployment workflows continue to evolve as new marketplace capabilities are delivered.
