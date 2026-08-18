# Building llama.cpp with SYCL

The target machine is an Intel Core Ultra 7 258V with Intel Arc integrated
graphics on Pop!_OS 24.04, using the Intel oneAPI toolchain.

## Prerequisites

- `cmake`, `ninja` (the executable is `ninja`, not `Ninja`)
- Intel oneAPI (provisioned and pinned by `jig toolchain install`)

The oneAPI environment must be captured for every build:

```sh
source /opt/intel/oneapi/setvars.sh
```

## Build

```sh
git submodule update --init          # once
jig llama build                      # configure + build with SYCL
jig llama info                       # show the build manifest and SYCL status
```

The build uses the CMake generator `Ninja` (that label is correct) and the
executable `ninja` via `-DCMAKE_MAKE_PROGRAM=ninja`, with `-DGGML_SYCL=ON`
and `icx`/`icpx` compilers under the captured oneAPI environment.

`jig llama build` asserts that `libggml-sycl.so` is actually linked, so a
SYCL build that silently fell back to CPU is reported, not ignored.

## Verify devices

```sh
jig benchmark system                  # fingerprint: CPU, GPU, SYCL devices, oneAPI
jig doctor                            # tri-state diagnostics across all planes
```

`sycl-ls` should list the Intel Arc device. `jig benchmark run system`
records the fingerprint for benchmark provenance.
