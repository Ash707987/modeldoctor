# ModelDoctor

Benchmark local LLM settings and rank measured decode speed with Ollama or llama-bench.

[![Build and test](https://github.com/Ash707987/modeldoctor/actions/workflows/build.yml/badge.svg)](https://github.com/Ash707987/modeldoctor/actions/workflows/build.yml)

## Quick start

Requires Go 1.22 or later for source installation. [Prebuilt binaries](https://github.com/Ash707987/modeldoctor/releases) are produced on version tags.

```sh
go install github.com/Ash707987/modeldoctor@latest
modeldoctor -model llama3.2:1b -threads 2,4,6 -contexts 2048,4096
```

## Reproduce the CPU experiment

Download the [TinyStories fixture](https://huggingface.co/ggml-org/models/blob/main/tinyllamas/stories15M-q4_0.gguf) and install [llama.cpp](https://github.com/ggml-org/llama.cpp). Rename the model to stories.gguf.

```sh
modeldoctor -llama-bench llama-bench -model stories.gguf -contexts 128 -threads 1,2,4,6 -tokens 32 -runs 3 > report.json
```

| Threads | Median decode tokens/s |
|---:|---:|
| 1 | 775.98 |
| 2 | 1,336.11 |
| 4 | 1,561.23 |
| 6 | 1,722.58 |

[Raw measurements](sample-results.json) from Windows x64, Ryzen 5 7530U and llama.cpp b13265. Tiny synthetic decode workload. The fastest of four configurations was 2.22 times the single-thread throughput. Results do not predict speed on a larger model.

## Reading the numbers

Default mode needs a running local Ollama instance and an already installed model. The client posts to 127.0.0.1 on port 11434 and uses eval_count and eval_duration. Pass -port to change the port. The benchmark does not download models itself. Choose local models to avoid cloud usage.

The CPU backend invokes a trusted llama-bench executable with zero GPU layers and prefix depth equal to context minus generated tokens. Wall time includes process startup. LoadMS is available for Ollama only. Context values are requested settings. Backends can round or override them. Each configuration gets one excluded warmup and an odd number of timed runs. Incomplete groups cannot win. The recommendation maximizes median decode throughput, not quality, prefill latency or memory efficiency. JSON goes to stdout and summaries to stderr.

## Install a release

Download the executable for your operating system and architecture together with SHA256SUMS.txt from the same release. Compare the file digest with its entry before running. Linux and macOS users can run `shasum -a 256 FILE`, then `chmod +x FILE`. On Windows, use `Get-FileHash FILE -Algorithm SHA256` in PowerShell. Rename the verified executable to `modeldoctor` (keep .exe on Windows) and put it on your PATH.

## Development

Run `go test ./...` from the repository root. Open [docs/index.html](docs/index.html) locally for a visual quick start.
