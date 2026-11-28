# From a change to running code

The path a change takes through this platform, one command per step, all of them
the repo's own front door. Every block below was run as written.

Three repositories, three jobs:

| repo | owns | you change it when |
|---|---|---|
| `app1` (this one) | the code, the image | you have a change |
| `foundry` | the charts, terraform, the template | the platform changes |
| `foundry-argo` | the registry (digests), the envelope, the profiles | a deploy or a policy change |

Nothing here is deployed by a person and nothing is deployed by `kubectl apply`.
A deploy is a line in `foundry-argo`, and Argo does the rest.

## 1. Local, before you push

```
make
```

lists the targets — that is always the first command in this repo.

```
make lint
```

```
go vet ./...
```

```
make test
```

```
ok  	github.com/saxeum/app1/internal/domain/snippet	0.002s
ok  	github.com/saxeum/app1/internal/service	0.002s
```

```
make codegen-check
```

The SPA is a second build with its own toolchain, so it has its own targets:

```
make ui-install
```

```
make ui-lint
```

```
make ui-test
```

```
 Test Files  1 passed (1)
      Tests  6 passed (6)
```

```
make ui-build
```

```
dist/assets/index-xUqSYQih.js  264.94 kB │ gzip: 83.97 kB
```

`ui-install` is `npm ci`, so it is the one to run first in a fresh checkout —
without it the other three fail with `oxlint: command not found`, which is what
the SPA's dependencies missing looks like.

## 2. The container, locally

Postgres alone, for running the API as a host process:

```
make db-up
```

```
make db-migrate
```

```
make run
```

Postgres and the built image together, which is the shape the chart runs:

```
make stack-up
```

```
 Container app1-docs-postgres-1  Healthy
 Container app1-docs-api-1       Healthy
```

```
curl -sS -w '  <- %{http_code}\n' http://127.0.0.1:4000/healthz
```

```
ok  <- 200
```

```
make down
```

Both host ports are overridable, so a second checkout can run a stack beside the
first instead of failing with `port is already allocated`:

```
POSTGRES_PORT=15432 API_PORT=14000 make stack-up
```

The web image is built, not served:

```
make image-web
```

```
docker run --rm -p 18085:8080 app1-web
```

```
<title>Home - Snippeto</title>
/assets/index-xUqSYQih.js
```

There is no `web-up` target and no `web` service in `docker-compose.yml`, so this
is the one step in this document that is not a `make` target. It shows you the
page and nothing else: the SPA calls `/api` on its own origin, and locally there
is no proxy in front of nginx to answer that, so sign-in does not work until the
compose stack grows a proxy service.

## 3. The pull request

```
git push -u origin <branch>
gh pr create --fill
```

CI runs the same targets you just ran — `make lint`, `make test`,
`make codegen-check`, then `npm --prefix ui run lint|test|build`. Nothing is
built or published on a pull request: `publish` and `publish-web` only run on a
push to `main`.

## 4. Merge: publish

Merging to `main` builds both images and pushes them **tagged by commit sha**:

```
619071335809.dkr.ecr.ap-southeast-2.amazonaws.com/app1-api:<sha>
619071335809.dkr.ecr.ap-southeast-2.amazonaws.com/app1-web:<sha>
```

The digest of each is printed in the job summary, with the registry line to
change. That summary is the handoff — no digest is ever typed by a person.

## 5. Deploy to dev

In `foundry-argo`, set the commit whose build should run:

```yaml
# apps/app1-dev.yaml
image:
  api: <merge sha>
  web: <merge sha>
```

Merge that. The `resolve` workflow looks the tag up in ECR and commits the
digest it finds:

```yaml
image:
  api: e54c26f7b26c6611ad7410ca673f3335f051708b
digest:                                  # resolved from it, never typed
  api: sha256:…
```

Argo re-renders `app1-dev` on the ApplicationSet's poll (three minutes). The
chart renders `digest.*`, because a tag can move after review and a digest
cannot.

## 6. Promote to staging

The same edit in `apps/app1-staging.yaml`. Staging is a deliberate act: nothing
promotes itself, and dev does not forward to it.

## 7. Verify what is running

```
kubectl -n argocd get applications
```

```
app1-dev       Synced   Healthy
app1-staging   Synced   Healthy
monitoring     Synced   Healthy
root           Synced   Healthy
```

```
kubectl -n app1-dev get deploy -o jsonpath='{range .items[*]}{.metadata.name} {.spec.template.spec.containers[0].image}{"\n"}{end}'
```

```
app1-api  app1-api@sha256:b7a935a908f9…
app1-web  app1-web@sha256:b1adb5622b97…
```

Compare that against `digest.*` in `apps/app1-dev.yaml`. Equal means the cluster
is running the build of the commit someone reviewed.

The definitions have their own check, which is the app-side equivalent of
`make lint`:

```
cd ../foundry-argo && ./scripts/check-argocd.sh
```

```
argo ok
```

## What has no target yet

Written down rather than worked around, because a target nobody runs rots:

- `foundry-argo` has no `Makefile`, so the check above is a path, not a target.
- No `web-up`: the compose stack serves the API and not the SPA (§2). Adding it
  means a proxy service in `docker-compose.yml`, not just a port.
- `scripts/resolve-digests.sh` in `foundry-argo` runs locally with your own AWS
  credentials, but nothing wraps it in a target.
