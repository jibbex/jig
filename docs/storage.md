# Storage

All persistent data lives under XDG-compatible locations. The jig
repository itself never stores models, vectors, or benchmark data.

| Category | Location |
|---|---|
| Configuration | `$XDG_CONFIG_HOME/jig/config.yaml` |
| Model registry (installed) | `$XDG_CONFIG_HOME/jig/models.yaml` |
| Benchmark suites (installed) | `$XDG_CONFIG_HOME/jig/suites/` |
| Prompt templates (installed) | `$XDG_CONFIG_HOME/jig/prompts/` |
| Qdrant compose (installed) | `$XDG_CONFIG_HOME/jig/docker-compose.yaml` |
| Toolchain lockfile (installed) | `$XDG_CONFIG_HOME/jig/toolchain.lock` |
| Downloaded models | `$XDG_DATA_HOME/jig/models/<publisher>/<repo>/<file>.gguf` |
| llama.cpp build | `$XDG_DATA_HOME/jig/build/llama.cpp-sycl/` |
| Benchmark runs | `$XDG_DATA_HOME/jig/bench/runs/<run-id>/run.json` |
| Qdrant volume | `$XDG_DATA_HOME/jig/qdrant/` |
| Project registry | `$XDG_DATA_HOME/jig/projects.json` |
| Logs | `$XDG_STATE_HOME/jig/logs/` |
| Embed-server state | `$XDG_RUNTIME_DIR/jig/embed-server.json` |

The model store is configurable by overriding `XDG_DATA_HOME`; the
registry can be overridden with `JIG_MODELS_REGISTRY`, and Hugging Face
downloads honor `HF_ENDPOINT` for mirrors.

Generated local state is never placed into source-control directories.
Benchmark runs are append-only: a new run never overwrites history.
