# app1

An app from the foundry template. `scripts/new-app.sh` in the platform repo
copied this directory and replaced `app1`; the rest is yours.

This repository builds and tests the images. Everything about deploying them --
the chart tag, the digests, the environment envelope and this app's own values
-- lives in `saxeum/foundry-argo`. Argo does not read this repository at all.

## First steps

1. Create the app with the platform: ECR repositories and the OIDC push role
   (`terraform/registry`), the database and roles (`scripts/onboard-app.sh`),
   and the Argo registry entry + AppProject in `saxeum/foundry-argo`.
2. Set `AWS_PUSH_ROLE_ARN` and `ECR_REGISTRY` as repository variables.
3. Push to `main`. The workflow tests and publishes an image by SHA, and fails
   with the digest to paste into `apps/app1-dev.yaml` in `saxeum/foundry-argo`.

## Local

```
make
```

That lists the targets; each one below is `make <target>`.

The whole path — local targets, the container, the pull request, the images, the
deploy to dev and the promotion to staging — is [`docs/deploying.md`](docs/deploying.md).

### Running it locally

```
cp .env.example .env
make db-up db-migrate
make run
```

`db-up` starts Postgres in a container, `db-migrate` applies `migrations/`
from the host, and `run` serves on `:4000` reading `.env`. The database is one
superuser role in a throwaway local cluster, not the owner/app split the
platform creates in the cluster.

To check the image itself rather than the source tree:

```
make stack-up
```

That builds the Dockerfile, runs it against the same Postgres, and serves on
`:4000`; `make down` stops it and keeps the volume.

The rest:

```
make test
```

```
make build
```

```
make image
```

## Layout

| Path | |
|---|---|
| `spec/openapi.yaml` | the wire contract; `make codegen` rewrites `internal/api/openapi.gen.go` |
| `internal/api/` | the strict handler and its tests |
| `cmd/web/` | config → pool → generated contract → platform middleware → server |
| `cmd/migrate/` | the embedded migration runner; `/app-migrate` in the image |
| `docker-compose.yml` | local Postgres and the built image; not deployed |
| `migrations/` | forward-only SQL, checksummed by the runner |
| `ui/` | the SPA, built into the web image |

The image is distroless and nonroot. `/healthz`, `/readyz` and `/metrics` come
from `foundry/go/httpkit`; the migration Job comes from the chart, in
`saxeum/foundry`.
