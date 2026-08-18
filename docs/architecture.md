# Architecture

jig separates four concerns that interact but are not the same thing:

- **local infrastructure** — llama.cpp, models, SYCL, benchmarks
- **consumer-project knowledge** — source, specs, architecture, decisions
- **AI-agent workflow** — planning, human approval, TDD, verification, review
- **experimental benchmark data** — empirical measurements, never overwritten

## Components

```
cmd/jig                     entry point, cobra wiring only
internal/cli                command wiring; no business logic
internal/config             config.yaml resolution (strict decoding)
internal/config/xdgpath     the single source of truth for filesystem paths
internal/doctor             tri-state diagnostics
internal/llamacpp           llama.cpp submodule build + build manifest
internal/toolchain          oneAPI lockfile + environment capture
internal/model              model registry, import, pull, verify
internal/service            Qdrant (compose) and embed-server lifecycle
internal/bench              benchmark suites, runners, run records, compare
internal/qdrant             Qdrant REST client (no SDK)
internal/embed              llama-server embedding client
internal/index              chunk, embed, upsert, retrieve, context pack
internal/project            consumer-project registry + .jig/ scaffold
internal/prompt             workflow prompt templates + renderer
prompts/                    reusable workflow prompts (no prompt text in Go)
benchmarks/suites/          benchmark definitions (data, not code)
docker/compose.yaml         local Qdrant
third_party/llama.cpp       pinned submodule
```

## The workflow

```
Human: "Implement feature X."
  jig index pack myproj "feature X"   → retrieve specs/decisions + provenance
  → hand the context pack to an agent
Agent produces a plan                 → HUMAN APPROVES
Agent writes tests + implements       (TDD loop)
  jig <deterministic gates>           → build, vet, gofmt, test, model verify
  optional independent second-agent review (prompts/review.md)
Human receives only remaining decisions
```

## Control mechanisms

Deterministic gates do not share the generating model's failure mode:

- compiler / type checker (`go build`, `go vet`)
- tests (`go test`)
- formatting (`gofmt` via `make check`)
- model hash verification (`jig model verify`)
- SYCL / GPU assertion (`llamacpp.AssertSYCL`)
- build provenance and stale-binary detection (`internal/buildinfo`)
- benchmark reproducibility (system fingerprint + append-only JSONL)
- RAG provenance (every retrieved chunk carries path, doc type, commit)

Independent AI review is deliberately a *separate* prompt (`prompts/review.md`)
so an implementation agent is not the final authority on its own work.
