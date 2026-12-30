# The memory of a Python service's `make check` (#953)

Run on 2026-12-30, on Linux with cgroup v1, 4 CPUs and 16 GiB, with no Kubernetes. uv 0.12.21, as in the runner's
image; mypy 2.4.0, numpy 2.6.0, onnxruntime 1.32.0, tokenizers 1.0.1, pyarrow 27.0.0; Python 3.12 from uv.

`processes` is the cgroup's `total_rss` and `files in memory` its `total_shmem` (tmpfs), read every 10 ms at the
highest sum. Page cache is left out, since the kernel takes it back. `limit` is `memory.limit_in_bytes` in MiB.
Not in the measurement: the runner's own process, the checkout by git, and the image's Node.

## The template alone, and with the four packages, step by step

```text
base  deps           exit=0  peak=   297Mi (processes    55 + files in memory   242)
base  fmt-check      exit=0  peak=   259Mi (processes    18 + files in memory   242)
base  lint           exit=0  peak=   250Mi (processes     8 + files in memory   242)
base  typecheck      exit=0  peak=   490Mi (processes   205 + files in memory   285)
base  test           exit=0  peak=   323Mi (processes    57 + files in memory   266)
base  package-check  exit=0  peak=   274Mi (processes     8 + files in memory   266)
all   deps           exit=0  peak=   651Mi (processes    69 + files in memory   582)
all   fmt-check      exit=0  peak=   600Mi (processes    18 + files in memory   582)
all   lint           exit=0  peak=   591Mi (processes     9 + files in memory   582)
all   typecheck      exit=0  peak=  1087Mi (processes   417 + files in memory   670)
all   test           exit=0  peak=   713Mi (processes    81 + files in memory   632)
all   package-check  exit=0  peak=   636Mi (processes     4 + files in memory   632)
```

The files of `all`, in MiB: uv's Python 108, uv's cache 479 (the environment links to it), mypy's cache 35.

## One package at a time, the type check

```text
numpy        typecheck      exit=0 peak=   801Mi (processes   414 + files in memory   387)
onnxruntime  typecheck      exit=0 peak=   879Mi (processes   418 + files in memory   461)
tokenizers   typecheck      exit=0 peak=   515Mi (processes   207 + files in memory   308)
pyarrow      typecheck      exit=0 peak=   675Mi (processes   205 + files in memory   470)
```

`onnxruntime` brings `numpy` along.

## The whole check under a limit

```text
all          limit= 1024 check          exit=2  10.3s peak=  1006Mi (processes   385 + files in memory   621)
    make: *** [Makefile:37: typecheck] Error 137
   oom events: ['oom_kill_disable', '0', 'under_oom', '0', 'oom_kill', '1'] failcnt 60
all          limit= 1100 check          exit=2  12.8s peak=  1083Mi (processes   417 + files in memory   666)
    make: *** [Makefile:37: typecheck] Error 137
   oom events: ['oom_kill_disable', '0', 'under_oom', '0', 'oom_kill', '1'] failcnt 121
all          limit= 1536 check          exit=0  15.2s peak=  1086Mi (processes   416 + files in memory   670)
   oom events: ['oom_kill_disable', '0', 'under_oom', '0', 'oom_kill', '0'] failcnt 0
all          limit= 2048 check          exit=0  20.4s peak=  1086Mi (processes   415 + files in memory   671)
   oom events: ['oom_kill_disable', '0', 'under_oom', '0', 'oom_kill', '0'] failcnt 0
base         limit= 1024 check          exit=0   9.7s peak=   491Mi (processes   207 + files in memory   284)
   oom events: ['oom_kill_disable', '0', 'under_oom', '0', 'oom_kill', '0'] failcnt 0
```

## Without mypy's cache (`MYPY_CACHE_DIR=/dev/null`)

```text
all   typecheck, no limit   exit=0  peak=   955Mi (processes   369 + files in memory   585)
all   check, limit= 1024    exit=0  peak=   956Mi (processes   370 + files in memory   585)
```

## The script

`python3 measure.py PROJECT LIMIT_MIB steps|check [NAME=value...]`, as root, with uv in `uv/v/bin` beside its folder.
The project is `go run ./hack/render -type service -out PROJECT Framework=python-fastapi Standard=python-standard`,
then `uv add` of the packages.

```python
"""measure.py PROJECT LIMIT_MiB|0 steps|check : runs like the CI pool pod: a cold
checkout on tmpfs, uv cache+python in it, a tmpfs /tmp, all in one memory cgroup."""
import os, shutil, subprocess, sys, threading, time
proj, limit, mode = sys.argv[1], int(sys.argv[2]), sys.argv[3]
extra = dict(a.split('=',1) for a in sys.argv[4:])
S=os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
name=f"t953-{os.getpid()}"; cg=f"/sys/fs/cgroup/memory/{name}"; os.mkdir(cg)
work=f"{S}/w-{os.getpid()}"; tmp=work+"-tmp"; home=work+"-home"
for d in (work,tmp,home): os.mkdir(d)
subprocess.run(["mount","-t","tmpfs","-o","size=2g","t953",work],check=True)
subprocess.run(["mount","-t","tmpfs","-o","size=1g","t953",tmp],check=True)
def w(f,v): open(f"{cg}/{f}","w").write(str(v))
def r(f): return open(f"{cg}/{f}").read()
if limit:
    w("memory.limit_in_bytes",limit<<20)
def stat():
    d=dict(l.split() for l in r("memory.stat").splitlines())
    return int(d["total_rss"])/2**20, int(d["total_shmem"])/2**20
env={**os.environ,"HOME":home,"TMPDIR":tmp,"UV_CACHE_DIR":work+"/p/.uv/cache","UV_PYTHON_INSTALL_DIR":work+"/p/.uv/python",
 "UV_PYTHON_PREFERENCE":"only-managed","PATH":S+"/uv/v/bin:/usr/local/bin:/usr/bin:/bin",**extra}
for k in ("UV_NATIVE_TLS","VIRTUAL_ENV"): env.pop(k,None)
env["UV_SYSTEM_CERTS"]="1"
peak=[0,0,0]; stop=False
def samp():
    while not stop:
        a,b=stat()
        if a+b>peak[0]: peak[:]=[a+b,a,b]
        time.sleep(0.01)
threading.Thread(target=samp,daemon=True).start()
def run(cmd):
    def pre(): open(f"{cg}/cgroup.procs","w").write(str(os.getpid()))
    return subprocess.run(["bash","-c",cmd],env=env,cwd=work,preexec_fn=pre,capture_output=True,text=True)
q=run(f"mkdir p && cd {proj} && tar c --exclude=.venv --exclude=.mypy_cache --exclude=.ruff_cache --exclude=.pytest_cache --exclude=__pycache__ . | tar x -C {work}/p")
assert q.returncode==0,q.stderr
try:
    for t in (["deps","fmt-check","lint","typecheck","test","package-check"] if mode=="steps" else ["check"]):
        peak[:]=[0,0,0]; t0=time.time()
        q=run(f"cd p && make {t}")
        time.sleep(.05); a,b=stat()
        print(f"{os.path.basename(proj):12} limit={limit or '-':>5} {t:14} exit={q.returncode} {time.time()-t0:5.1f}s peak={peak[0]:6.0f}Mi (processes {peak[1]:5.0f} + files in memory {peak[2]:5.0f})  after: files {b:5.0f}",flush=True)
        if q.returncode: print("   ","\n    ".join((q.stdout+q.stderr).splitlines()[-4:]))
    if mode=="steps":
        print(run("cd p && du -sm .uv/python .uv/cache .venv .mypy_cache 2>/dev/null; du -sm . ").stdout)
    print("   oom events:",r("memory.oom_control").split(), "failcnt",r("memory.failcnt").strip())
finally:
    stop=True; time.sleep(.05)
    subprocess.run(["umount",work]); subprocess.run(["umount",tmp])
    shutil.rmtree(home)
    for d in (work,tmp): os.rmdir(d)
    try: w("memory.force_empty",0)
    except OSError: pass
    os.rmdir(cg)
```
