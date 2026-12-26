#!/usr/bin/env python3
"""The pilot of #804: plans, builds and scores, with thopus's own agent program.

pilot.py plan IDEA            the planner, once per idea; both ways share its plan
pilot.py build IDEA WAY N     one build, WAY is today or facts
pilot.py score IDEA WAY N     the hidden tests against that build
"""
import json, os, pathlib, re, shutil, signal, socket, subprocess, sys, time, urllib.request

P = pathlib.Path(__file__).resolve().parent
SCRATCH = P.parent
BOX = "/mnt/pilot"  # where a run finds itself: nothing in the path says what is tested
PLANNER, BUILDER, REVIEWER = "claude-opus-5-5", "claude-sonnet-5-5", "claude-opus-5-5"  # the chart's defaults
PROTECTED = ("AGENTS.md,Makefile,ruff.toml,mypy.ini,.editorconfig,docs/style/,docs/agents/,.claude/agents/,.claude/,"
             "CLAUDE.md,.mcp.json,.gitea/,.thopus.yaml")
COMMAND = ("claude -p --permission-mode auto --setting-sources project --strict-mcp-config "
           "--output-format stream-json --verbose")
START = "uv run --no-sync python -m app"
DROP = re.compile(r"^(GH_|GITHUB_|CLOUDSDK_|CLAUDECODE$|CLAUDE_EFFORT|CLAUDE_ADDITIONAL|CLAUDE_CODE_(ADDITIONAL|USER_EMAIL|"
                  r"MESSAGING|SYNC|SESSION|REMOTE_SESSION|CHILD|ENTRYPOINT|UPLOADS|TEE|DIAGNOSTICS|SSE)|VIRTUAL_ENV)")


def sh(*args, cwd=None):
    return subprocess.run([str(a) for a in args], cwd=cwd, check=True, capture_output=True, text=True).stdout


def git_repo(bare, files_from):
    src = bare.parent / (bare.stem + "-src")
    shutil.copytree(files_from, src)
    sh("git", "init", "-q", "-b", "main", cwd=src)
    sh("git", "add", "-A", "-f", cwd=src)
    sh("git", "-c", "user.name=thopus", "-c", "user.email=thopus@example.com", "commit", "-qm", "Scaffold", cwd=src)
    sh("git", "clone", "-q", "--bare", src, bare)
    shutil.rmtree(src)


def agent(run, name, role, model, minutes, **job):
    """One run of thopus-agent, shut off from this repository, the tests and the other builds."""
    work = run / "work" / name
    work.mkdir(parents=True)
    home = run / "home" / name
    home.mkdir(parents=True)
    env = {k: v for k, v in os.environ.items() if not DROP.match(k)}
    env |= {"HOME": f"{BOX}/run/home/{name}", "UV_CACHE_DIR": f"{BOX}/run/uv", "DISABLE_AUTOUPDATER": "1",
            "CLAUDE_CODE_DISABLE_AUTO_MEMORY": "1", "THOPUS_AGENT_COMMAND": COMMAND, "THOPUS_HARNESS": "claude-code",
            "THOPUS_ROLE": role, "THOPUS_MODEL": model, "THOPUS_PROJECT": "apps", "THOPUS_GIT_USERNAME": "bot",
            "THOPUS_GIT_TOKEN": "none", "THOPUS_MAX_ROUNDS": "3"}
    env |= {f"THOPUS_{k}": str(v) for k, v in job.items() if v not in (None, "")}
    hide = " ".join(f"&& mount -t tmpfs none {d}" for d in ("/home/user", SCRATCH, "/root/.claude") if os.path.isdir(d))
    script = (f"mount --make-rprivate / && mount --bind {run} {BOX}/run && mount --bind {P}/bin {BOX}/bin {hide} "
              f"&& cd {BOX}/run && exec {BOX}/bin/thopus-agent -result {BOX}/run/work/{name}/result.json "
              f"-workdir {BOX}/run/work/{name}/repo")
    for d in ("run", "bin"):
        os.makedirs(f"{BOX}/{d}", exist_ok=True)
    start = time.time()
    with open(run / f"{name}.log", "w") as log:
        p = subprocess.Popen(["unshare", "-m", "sh", "-c", script], env=env, stdout=log, stderr=log, start_new_session=True)
        try:
            p.wait(minutes * 60)
        except subprocess.TimeoutExpired:
            os.killpg(p.pid, signal.SIGTERM)
            try:
                p.wait(90)
            except subprocess.TimeoutExpired:
                os.killpg(p.pid, signal.SIGKILL)
                p.wait()
    try:
        result = json.loads((work / "result.json").read_text())
    except (OSError, ValueError) as e:
        result = {"error": f"no result: {e}"}
    result["seconds"] = round(time.time() - start)
    result["step"] = name
    print(name, json.dumps({k: str(result[k])[:160] for k in ("seconds", "costMilliUSD", "verdict", "error") if k in result}),
          flush=True)
    return result


def fresh(run):
    if run.exists():
        sys.exit(f"{run} exists: a build runs once")
    run.mkdir(parents=True)


def idea_text(idea):
    d = P / "ideas" / idea
    return (d / "idea.txt").read_text().strip(), (d / "contract.md").read_text().strip()


def plan(idea):
    run = P / "plans" / idea
    fresh(run)
    text, contract = idea_text(idea)
    (run / "idea.md").write_text(f"{text}\n\nThe first version is one Python service, a Unit named `service`, "
                                 f"with exactly this interface:\n\n{contract}\n")
    sh(P / "bin/pilot804", "workspace", run / "idea.md", idea, run / "ws")
    git_repo(run / "repo.git", run / "ws")
    r = agent(run, "plan", "plan", PLANNER, 60, REPO_URL=f"{BOX}/run/repo.git", PROBLEM=idea, TASK="plan-1", ROUND=1)
    (run / "result.json").write_text(json.dumps(r, indent=1))
    if r.get("error"):
        sys.exit(r["error"])
    sh("git", "clone", "-q", "-b", sh("git", "branch", "--list", "--format=%(refname:short)", "plan*",
       cwd=run / "repo.git").split()[0], run / "repo.git", run / "plan")
    sh(P / "bin/pilot804", "slices", run / "plan", idea, run / "slices")


def issue(idea):
    text, contract = idea_text(idea)
    issues = sorted((P / "plans" / idea / "plan/plan/issues").rglob("*.md"))
    planned = "\n\n".join(re.sub(r"^#", "###", f.read_text().strip(), flags=re.M) for f in issues)
    return f"""Build the first version of the service, whole, in this one issue.

## The idea

{text}

## The interface

{contract}

## What the planner wrote

These were planned as separate issues. This one covers them all. Where they differ from the interface, the interface wins.

{planned}

## Acceptance criteria

- [ ] `{START}`, with PORT and DATA_DIR set, starts the service on 127.0.0.1, and every endpoint answers as the interface says.
- [ ] What was stored is still there after a restart.
- [ ] The rules the interface leaves to you are right for the people who will use this, and each has a test.
"""


def build(idea, way, n):
    run = P / "builds" / f"{idea}-{way}-{n}"
    fresh(run)
    git_repo(run / "repo.git", P / "tpl")
    slices = [f for f in (P / "plans" / idea / "slices").rglob("*") if f.is_file()]  # one per Unit, named after it
    text = "\n".join(f.read_text().strip() for f in slices)
    if way == "facts":
        text += "\n\n## context/domain-facts.md\n\n" + (P / "ideas" / idea / "facts.md").read_text().strip()
    context = {}
    if text.strip():
        if len(text.encode()) > 16 << 10:
            sys.exit(f"the context has {len(text.encode())} bytes: a prompt holds 16384")
        (run / "ctx" / "slices").mkdir(parents=True)
        (run / "ctx/slices/service.md").write_text(text + "\n")
        git_repo(run / "ctx.git", run / "ctx")
        context = {"CONTEXT_REPOSITORY": f"{BOX}/run/ctx.git", "CONTEXT_PATH": "slices/service.md"}
    job = dict(REPO_URL=f"{BOX}/run/repo.git", BRANCH="task/issue-1", GOAL=issue(idea), ISSUE=1, UNIT="service",
               TASK="issue-1", PROTECTED_PATHS=PROTECTED, CHECK_COMMAND="make check", **context)
    steps, feedback = [], ""
    for r in (1, 2, 3):
        steps.append(agent(run, f"build-{r}", "implement", BUILDER, 90, ROUND=r, FEEDBACK=feedback, **job))
        if steps[-1].get("error"):
            feedback = steps[-1]["error"]
            continue
        steps.append(agent(run, f"review-{r}", "review", REVIEWER, 45, ROUND=r, **job))
        if steps[-1].get("verdict") == "approve":
            break
        feedback = steps[-1].get("summary") or steps[-1].get("error", "")
    (run / "result.json").write_text(json.dumps({"steps": steps, "usd": sum(s.get("costMilliUSD", 0) for s in steps) / 1000,
        "seconds": sum(s["seconds"] for s in steps), "approved": steps[-1].get("verdict") == "approve"}, indent=1))


def score(idea, way, n):
    run = P / "builds" / f"{idea}-{way}-{n}"
    code, data = run / "score/code", run / "score/data"
    shutil.rmtree(run / "score", ignore_errors=True)
    data.mkdir(parents=True)
    branch = "task/issue-1" if sh("git", "branch", "--list", "task/issue-1", cwd=run / "repo.git").strip() else "main"
    sh("git", "clone", "-q", "-b", branch, run / "repo.git", code)
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        port = s.getsockname()[1]
    env = {k: v for k, v in os.environ.items() if not DROP.match(k)} | {"PORT": str(port), "DATA_DIR": str(data),
                                                                        "HOME": str(run / "score")}
    log = open(run / "score/server.log", "w")
    subprocess.run(["uv", "sync", "--locked", "-q"], cwd=code, env=env, stdout=log, stderr=log)
    server = subprocess.Popen(START.split(), cwd=code, env=env, stdout=log, stderr=log, start_new_session=True)
    base = f"http://127.0.0.1:{port}"
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
    up = False
    for _ in range(60):
        try:
            up = opener.open(base + "/healthz", timeout=2).status == 200
            break
        except OSError:
            time.sleep(0.5)
    out = {"up": up}
    for kind in ("ordinary", "domain"):
        t = subprocess.run([sys.executable, "-m", "unittest", "-v", f"test_{kind}"], cwd=P / "ideas" / idea / "tests",
                           env=env | {"BASE_URL": base, "NO_PROXY": "127.0.0.1", "no_proxy": "127.0.0.1",
                                      "PYTHONDONTWRITEBYTECODE": "1"}, capture_output=True, text=True, timeout=600)
        (run / f"score/{kind}.txt").write_text(t.stderr + t.stdout)
        found = re.findall(r"^(test\w+) \(.*?\)(?:\n.*?)?? \.\.\. (ok|FAIL|ERROR)", t.stderr, flags=re.M)
        out[kind] = {name: res == "ok" for name, res in found}
    try:
        os.killpg(server.pid, signal.SIGTERM)
    except ProcessLookupError:
        pass
    py = [f for f in code.rglob("*.py") if ".venv" not in f.parts]
    out["lines"] = {"code": sum(len(f.read_text().splitlines()) for f in py if "tests" not in f.parts),
                    "tests": sum(len(f.read_text().splitlines()) for f in py if "tests" in f.parts)}
    (run / "score.json").write_text(json.dumps(out, indent=1))
    print(run.name, {k: f"{sum(out[k].values())}/{len(out[k])}" for k in ("ordinary", "domain")}, out["lines"], "up" if up else "DOWN")


if __name__ == "__main__":
    {"plan": plan, "build": build, "score": score}[sys.argv[1]](*sys.argv[2:])
