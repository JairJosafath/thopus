# The caches of the Standards' checks (#967)

Run on 2026-12-30 as in [runner-memory-953.md](runner-memory-953.md): Linux with cgroup v1, a cold checkout and `/tmp`
on tmpfs, one memory cgroup, no Kubernetes. Two differences: uv 0.11.32, and up to three checks ran at once, each in
a cgroup of its own. `processes` is the cgroup's `total_rss`, `files in memory` its `total_shmem`.

## python-standard

The step with the highest peak is the type check. The four packages are numpy, onnxruntime, tokenizers and pyarrow.

```text
the template alone         typecheck  exit=0   3.9s peak=   495Mi (processes   206 + files in memory   289)
  MYPY_CACHE_DIR=/dev/null typecheck  exit=0   3.3s peak=   441Mi (processes   192 + files in memory   249)
with the four packages     typecheck  exit=0   6.8s peak=  1090Mi (processes   416 + files in memory   674)
  MYPY_CACHE_DIR=/dev/null typecheck  exit=0   7.1s peak=   959Mi (processes   370 + files in memory   590)
```

mypy's cache is 12 MiB for the template alone and 35 MiB with the packages. ruff's is 40 KiB and pytest's 16 KiB, so
both stay.

## aws-standard, a Python function (`aws-lambda-py`)

```text
                         with mypy's cache                             MYPY_CACHE_DIR=/dev/null
typecheck                1379Mi (processes 703 + files in memory 676)  1375Mi (processes 699 + files in memory 676)
test, the highest peak   2624Mi (processes 1888 + files in memory 736) 2684Mi (processes 1956 + files in memory 728)
```

The cache is 10 MiB. Without it the type check's peak is the same, and the whole check's peak is in the tests, where
runs differ by more than the cache. No gain, so its workflow stays as it is.

## The other Standards

| Standard | Cache its check writes | Where | Change |
| --- | --- | --- | --- |
| `ts-standard` | none by ESLint, Prettier or TypeScript: no `--cache`, no `incremental` | - | none |
| `ts-standard`, `aws-standard` | npm's downloads, 31 and 97 MiB | `/tmp`, in memory | none: `npm ci` always writes them |
| `aws-standard` | uv's downloads, 201 MiB for a Python function | `/tmp`, in memory | none: the environment and cfn-lint come from them |
| `go-standard`, `go-operator-standard` | Go's build cache and golangci-lint's | the project's Go cache volume | none: later jobs read them, and it is not in memory |
| `godot-standard` | Godot and its import cache | the checkout | none: the later steps read them |
| `factory-self` | this repository's own check | the same Go cache | none |

`ts-standard` was measured with `react-vite`: after its whole check the checkout holds no `.eslintcache` and no
`*.tsbuildinfo`, and `node_modules/.vite` is 4 KiB. The Go and Godot rows were read in the templates and in
`internal/controller/ci_runner_pod.go`, not measured.
