# <img src="cmd/web/static/nugget.png" alt="" height="40" align="texttop"> Nuggets

<p align="center"><img src="https://bru.s3.irazz.lol/cdn/projects/nuggets/nuggets-overview.png" alt="Nuggets dashboard"></p>

Nuggets is a lightweight backup manager powered by kopia. Its architecture is inspired by Beszel.

It's composed of a **hub** (PocketBase + web dashboard) holds repositories and backup plans and a **worker** runs on each machine you back up, picks up its plans from the hub, and runs kopia. Workers do not require a port to be opened.

## Run

1. Start the hub with [`compose.yaml`](compose.yaml) and open `http://localhost:8090`.
2. Add an instance in the dashboard; and it will show the `HUB_URL` and `TOKEN` for that worker.
3. Put them in the worker's env and start it.

Worker env:

| Variable         |                                             |
| ---------------- | ------------------------------------------- |
| `HUB_URL`        | Hub address                                 |
| `TOKEN`          | Instance token from the dashboard           |
| `ALLOW_COMMANDS` | `true` lets plans run before/after commands |
| `RESTORE_DIR`    | Where dashboard restores are written        |

The worker sees the host at `/host` (read-only), so plan paths look like `/host/etc`.

## Develop

Needs [mise](https://mise.jdx.dev): `mise run dev`, `mise run dev:worker`, `mise run build`, `mise run test:e2e`.

## License

See [LICENSE](LICENSE).
