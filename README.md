<p align="center"><img src="ui/logo.svg" width="88" alt=""></p>
<h1 align="center">Corgi</h1>
<p align="center">A URL shortener with short legs: one owner, one binary, one file.</p>
<p align="center">
  <a href="https://github.com/jhermesn/corgi/actions/workflows/ci.yml"><img alt="ci" src="https://github.com/jhermesn/corgi/actions/workflows/ci.yml/badge.svg"></a>
  <a href="https://github.com/jhermesn/corgi/releases"><img alt="release" src="https://img.shields.io/github/v/release/jhermesn/corgi"></a>
  <a href="LICENSE"><img alt="MIT license" src="https://img.shields.io/badge/license-MIT-8f4f12"></a>
</p>

Everyone can open your links. Only you can create them. There is no database, no cache server and no JavaScript build: about 300 lines of Go that you can read before you run them.

<p align="center"><img src="docs/admin.webp" width="640" alt="Admin page: destination, ending and expiry fields, a Shorten button, and a list of links with Copy and Delete"></p>

## Features

- Custom or random endings, and optional expiry.
- A public port that only redirects, and an admin port behind the login you already have.
- The admin page installs as an app on your phone.
- Links in memory for speed, and in one JSON file that is replaced atomically. Copy it at any moment and you have a backup.
- A static, non-root image for amd64 and arm64 with signed provenance, and a Helm chart.

## Try it

```sh
docker run --rm -p 8080:8080 -p 8081:8081 -e BASE_URL=http://localhost:8080 -e AUTH=off ghcr.io/jhermesn/corgi:1.2.0
```

Open <http://localhost:8081> and create a link.

## Run it for real

You need two hostnames: the short domain for port 8080, and another one for the admin page on port 8081, behind a proxy that asks for a login and passes on a signed token (JWT). [Cloudflare Access](https://developers.cloudflare.com/cloudflare-one/applications/) works without extra settings.

### Docker

```sh
docker run -d -p 8080:8080 -p 8081:8081 -v corgi:/data \
  -e BASE_URL=https://go.example.com \
  -e AUTH_ISSUER=https://<team>.cloudflareaccess.com \
  -e AUTH_AUDIENCE=<application audience tag> \
  ghcr.io/jhermesn/corgi:1.2.0
```

### Kubernetes

```sh
helm install corgi oci://ghcr.io/jhermesn/charts/corgi --version 1.2.0 \
  --set baseURL=https://go.example.com \
  --set auth.issuer=https://<team>.cloudflareaccess.com \
  --set auth.audience=<application audience tag>
```

The chart also creates an Ingress or Gateway API routes for both hostnames: set `adminHost` and `ingress.enabled` or `httpRoute.enabled`. All options are in [values.yaml](charts/corgi/values.yaml). To look around first, install with `--set baseURL=http://localhost:8080 --set auth.enabled=false` and follow the notes it prints.

Uninstalling keeps the volume with your links.

## Settings

Only the first three are required.

| Variable | Default | Meaning |
|---|---|---|
| `BASE_URL` | | Address of the short links |
| `AUTH_ISSUER` | | Issuer (`iss`) of the login proxy's token |
| `AUTH_AUDIENCE` | | Audience (`aud`) of that token |
| `AUTH_JWKS_URL` | found from the issuer | Signing keys, for a proxy without OIDC discovery |
| `AUTH_HEADER` | `Cf-Access-Jwt-Assertion`, then `Authorization` | Header that carries the token |
| `AUTH` | | `off` drops the login, for a local test |
| `PORT`, `ADMIN_PORT` | `8080`, `8081` | Public and admin ports |
| `DATA_FILE` | `/data/links.json` | Where the links are saved |

The container runs as UID 65532, which needs write access to `/data`. Run a single replica, because the links live in its memory.

Check an image before running it: `gh attestation verify oci://ghcr.io/jhermesn/corgi:1.2.0 -R jhermesn/corgi`.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). Report vulnerabilities as described in [SECURITY.md](SECURITY.md).

## License

[MIT](LICENSE). The logo is the dog icon from [Lucide](https://lucide.dev) ([ISC](https://lucide.dev/license)).
