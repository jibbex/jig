# jig

jig is local developer infrastructure for AI-assisted software
development. It serves coding agents; it does not act as one.

jig produces:

- **context packs** — provenance-carrying bundles of retrieved specs,
  decisions, and source relevant to one task.
- **verdicts** — machine-checked results from deterministic gates.

jig never calls a cloud model API, holds no API keys, and has no egress to
model providers. Claude Code and Qwen Code call jig, not the reverse.

## Commands

| Command | Purpose |
|---|---|
| `jig doctor` | Tri-state diagnostics across host, services, and knowledge |
| `jig toolchain` | Manage the pinned oneAPI lockfile |
| `jig llama` | Build/update the llama.cpp submodule with SYCL |
| `jig model` | Manage the model registry and store |
| `jig service` | Start/stop Qdrant and the embedding server |
| `jig benchmark` | Run and compare benchmarks |
| `jig index` | Index and retrieve project knowledge |
| `jig project` | Prepare consumer projects |
| `jig prompt` | Render reusable workflow prompts |

All commands honor `--json` for agent consumption.

## Quick start

```sh
make build                 # compile bin/jig
jig doctor                 # check the environment
jig llama build            # build llama.cpp with SYCL (see docs/llama-sycl.md)
jig service qdrant up      # start Qdrant
jig service embed start    # start the embedding server
jig model pull <name>      # download a model from its registry source
jig benchmark run system   # capture the system fingerprint
```

See `docs/architecture.md` and `docs/storage.md` for how the pieces fit and
where data lives.
