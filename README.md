# app1

An app from the foundry template. `scripts/new-app.sh` in the platform repo
copied this directory and replaced `app1`; the rest is yours.

## First steps

1. Set `image.repository` in `deploy/api/values.yaml` to the app's ECR
   repository.
2. Create the app with the platform: ECR repositories and the OIDC push role
   (`terraform/registry`), the database and roles (`scripts/onboard-app.sh`),
   and the Argo registry entry + AppProject.
3. Set `AWS_PUSH_ROLE_ARN` and `ECR_REGISTRY` as repository variables.
4. Push to `main`. The workflow tests, renders against the chart release,
   publishes by SHA, and opens the dev digest PR.

## Local

```
make
```

That lists the targets; each one below is `make <target>`.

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
make conformance
```

`conformance` needs Helm and fetches the foundry chart at the version in
`deploy/api/values.yaml`. In the platform repo, run it as
`make conformance APP=demo`; in an instantiated app the name is filled in. It renders the same values Argo will, so a platform
contract change fails here before a deploy.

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
| `deploy/api/` | app values only: `platform`, `image`, `app` |

The image is distroless and nonroot. `/healthz`, `/readyz` and `/metrics` come
from `foundry/go/httpkit`; the migration Job comes from the chart.

This template has no SPA, so the platform registry entry for it sets
`web: false`. An app with a UI adds `deploy/web/` and the web chart source is
the same pattern.
