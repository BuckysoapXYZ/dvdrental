# DVD rental

Sakila+, a DVD rental company: a customer app, the counter, the store manager, merchandising and analytics.

This repository is one domain of [buckysoap](https://buckysoap.xyz): a contract, its templates and its seed
data. There is no application code here; the build service turns the contract into a signed, launchable application.

- **Built with:** [grace](https://github.com/BuckysoapXYZ/grace), the domain's only external reference

## Screenshots

The launched app with its seed data (the classic dvdrental database):

| | |
|---|---|
| ![Sakila+ home](docs/screenshots/home.png) | ![Counter](docs/screenshots/counter.png) |
| **Sakila+**: the customer app and the staff pages | **Counter**: today's rentals and the overdue customers to collect from |
| ![Catalogue](docs/screenshots/catalogue.png) | ![Exec](docs/screenshots/exec.png) |
| **Catalogue**: rentals per copy, the Pareto curve and revenue by rating | **Exec**: per-store KPIs and revenue charts |

## Try it on your computer (about 10 minutes, Mac or Linux)

1. Install **Docker Desktop** from https://www.docker.com/products/docker-desktop/ and open it once.
   It runs the app and its database for you; you don't need to learn it.
2. Open **Terminal** and paste:

       curl -fsSL https://raw.githubusercontent.com/BuckysoapXYZ/grace/v1/try.sh | bash -s dvdrental

3. Open http://localhost:8080

To stop it, paste `~/grace/grace launch --down dvdrental`. Your data is kept for next time.

On a phone in your own [Tailscale](https://tailscale.com) network: run `tailscale serve --bg 8080` on the computer, then <!-- export-scan: allow -->
open `https://<computer>.<tailnet>.ts.net` on the phone (a real HTTPS address, so the app also works offline). <!-- export-scan: allow (the reader's own network) -->

## Launch it

You need Docker and [grace](https://github.com/BuckysoapXYZ/grace) (bash, curl, tar, python3, ssh-keygen):

```sh
git clone https://github.com/BuckysoapXYZ/grace
export PATH="$PWD/grace:$PATH"
grace launch ghcr.io/buckysoapxyz/dvdrental:main        # or :vX.Y.Z, or a pull request's :pr-<n>
```

grace checks the release signature (against grace's `keys/release.allowed_signers`) and every file hash before
it starts anything, then runs the domain with its own database and prints the URL (`http://127.0.0.1:8080/`).
`grace launch --down dvdrental` stops it. Releases are also on this repository's Releases page:
`grace launch https://github.com/BuckysoapXYZ/dvdrental/releases/latest`.

## What is here

| Path | What it is |
|---|---|
| `contract/spec.go` | the domain model: records, fields, relationships and every calculation as a checked expression |
| `contract/workflow.go` | the page graph, page values and moves (when present) |
| `ui/` | the HTML templates: the domain's look (`ui/shared/*.xyz`) |
| `data/` | seed data as TSV, loaded into a fresh database |
| `archetype.lock` | the shared frame files this domain uses (restamped by `grace reforge`) |
| `.github/workflows/ci.yml` | calls grace's build workflow: check, lint, build, release |

## Change it

1. Fork this repository and clone your fork next to a clone of grace (`grace/` and `dvdrental/` side by side).
2. `grace check --offline dvdrental` and `grace lint dvdrental` need no token.
3. To build, ask for a token at https://buckysoap.xyz/feedback and add it to your fork as the Actions secret
   `BUCKYSOAP_TOKEN`. A pull request inside your fork then gets an image and a comment with
   `grace launch ghcr.io/<you>/dvdrental:pr-<n>`.
4. Open the pull request here. Pull requests from forks run the offline check and an anonymous lint only; no
   secret is exposed to them.

See grace's [CONTRIBUTING.md](https://github.com/BuckysoapXYZ/grace/blob/main/CONTRIBUTING.md).

## License

Apache-2.0, see [LICENSE](LICENSE). "buckysoap" and "grace" are trademarks; see grace's
[TRADEMARKS.md](https://github.com/BuckysoapXYZ/grace/blob/main/TRADEMARKS.md).
