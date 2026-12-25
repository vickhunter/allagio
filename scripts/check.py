#!/usr/bin/env python3
"""Run the steps of .github/workflows on this machine, for the commit at HEAD."""

import argparse
import concurrent.futures
import functools
import os
import re
import shutil
import signal
import subprocess
import sys
import tempfile
import time
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parent.parent
WORKFLOWS = ROOT / ".github" / "workflows"
POSTGRES_PORT = "5432"
STEP_TIMEOUT_SECONDS = 45 * 60
PROVIDED_BY = {
    "Install ffmpeg": "ffmpeg",
    "PostgreSQL client": "psql",
}
BROWSER_DOWNLOAD = "npx playwright install --with-deps chromium"
LIVE_SITE_FLAG = "ALLAGIO_CHECK_LIVE_OFFERS"


def output(*command, cwd=ROOT):
    return subprocess.run(command, cwd=cwd, check=True, capture_output=True, text=True).stdout.strip()


@functools.cache
def playwright_version():
    return output("playwright", "--version").split()[-1]


def matches(path, pattern):
    parts = re.split(r"(\*\*|\*)", pattern)
    wildcards = {"**": ".*", "*": "[^/]*"}
    return re.fullmatch("".join(wildcards.get(part, re.escape(part)) for part in parts), path) is not None


def load_jobs():
    jobs = []
    for file in sorted(WORKFLOWS.glob("*.yml")):
        workflow = yaml.safe_load(file.read_text())
        triggers = workflow[True]
        paths = (triggers.get("pull_request") or {}).get("paths", ["**"])
        for key, job in workflow["jobs"].items():
            jobs.append({**job, "id": f"{file.stem}/{key}", "paths": paths})
    return jobs


def affected(jobs, changed):
    return [job for job in jobs if any(matches(path, pattern) for path in changed for pattern in job["paths"])]


class Job:
    def __init__(self, spec, commit, logs, skip_live):
        self.spec = spec
        self.commit = commit
        self.skip_live = skip_live
        self.log_path = logs / f"{spec['id'].replace('/', '-')}.log"
        self.home = Path(tempfile.mkdtemp(prefix="allagio-check-"))
        self.tree = self.home / "tree"
        self.scratch = self.home / "tmp"
        self.database = None
        self.port = POSTGRES_PORT
        self.not_checked = []

    def run(self):
        started = time.monotonic()
        failed = None
        with self.log_path.open("w") as log:
            try:
                self.prepare()
                failed = next((name for name, passed in self.steps(log) if not passed), None)
            except (subprocess.CalledProcessError, TimeoutError, ValueError) as error:
                detail = getattr(error, "stderr", None) or error
                print(f"could not run: {detail}", file=log)
                failed = "setup"
            finally:
                self.clean_up()
        return self, failed, time.monotonic() - started

    def prepare(self):
        self.scratch.mkdir()
        output("git", "worktree", "add", "--detach", str(self.tree), self.commit)
        service = self.spec.get("services", {}).get("postgres")
        if service:
            self.start_postgres(service)

    def start_postgres(self, service):
        settings = [part for name, value in service["env"].items() for part in ("-e", f"{name}={value}")]
        self.database = output("docker", "run", "-d", "--rm", "-p", f"127.0.0.1::{POSTGRES_PORT}", *settings, service["image"])
        self.port = output("docker", "port", self.database, POSTGRES_PORT).rsplit(":", 1)[1]
        ready = ("docker", "exec", self.database, "pg_isready", "-h", "127.0.0.1", "-U", service["env"]["POSTGRES_USER"])
        for _ in range(60):
            if subprocess.run(ready, capture_output=True).returncode == 0:
                return
            time.sleep(1)
        raise TimeoutError("PostgreSQL did not start")

    def steps(self, log):
        defaults = self.spec.get("defaults", {}).get("run", {})
        for step in self.spec["steps"]:
            if "run" not in step:
                continue
            name = step.get("name", step["run"].splitlines()[0])
            tool = PROVIDED_BY.get(name)
            if tool and shutil.which(tool):
                print(f"\n=== {name}: {tool} is already installed", file=log, flush=True)
                continue
            directory = self.tree / step.get("working-directory", defaults.get("working-directory", "."))
            started = time.monotonic()
            print(f"\n=== {name}", file=log, flush=True)
            passed = self.execute(self.local(step["run"]), directory, self.environment(name, step), log)
            print(f"=== {'passed' if passed else 'FAILED'} in {time.monotonic() - started:.0f}s", file=log, flush=True)
            yield name, passed

    def environment(self, name, step):
        values = {**self.spec.get("env", {}), **step.get("env", {})}
        if self.skip_live and values.pop(LIVE_SITE_FLAG, None):
            self.not_checked.append(f"{name}: the live site")
        services = {"PGHOST": "127.0.0.1", "PGPORT": self.port} if self.database else {}
        local = {key: self.local(str(value)) for key, value in values.items()}
        return {**os.environ, "CI": "true", **services, **local}

    def local(self, text):
        text = text.replace("${{ github.workspace }}", str(self.tree)).replace("/tmp/", f"{self.scratch}/")
        text = text.replace("docker build ", f"docker build {os.environ.get('DOCKER_BUILD_OPTIONS', '')} ")
        if shutil.which("playwright"):
            text = text.replace(BROWSER_DOWNLOAD, f"npm install --no-save @playwright/test@{playwright_version()}")
        if "${{" in text:
            raise ValueError(f"unknown expression in: {text}")
        return re.sub(rf"\b{POSTGRES_PORT}\b", self.port, text)

    @staticmethod
    def execute(script, directory, environment, log):
        process = subprocess.Popen(
            ["bash", "-e", "-c", script], cwd=directory, env=environment,
            stdin=subprocess.DEVNULL, stdout=log, stderr=subprocess.STDOUT, start_new_session=True,
        )
        try:
            return process.wait(STEP_TIMEOUT_SECONDS) == 0
        except subprocess.TimeoutExpired:
            print("timed out", file=log)
            return False
        finally:
            try:
                os.killpg(process.pid, signal.SIGKILL)
            except ProcessLookupError:
                pass

    def clean_up(self):
        if self.database:
            subprocess.run(["docker", "rm", "-f", "-v", self.database], capture_output=True)
        subprocess.run(["git", "worktree", "remove", "--force", str(self.tree)], cwd=ROOT, capture_output=True)
        shutil.rmtree(self.home, ignore_errors=True)


def parse_arguments():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("jobs", nargs="*", help="run only these, for example handbook or orp-protocol/conformance")
    parser.add_argument("--all", action="store_true", help="run every job, not only those that the change affects")
    parser.add_argument("--base", default="origin/main", help="what the change is compared with (default: origin/main)")
    parser.add_argument("--parallel", type=int, default=2, help="jobs at the same time (default: 2)")
    parser.add_argument("--skip-live", action="store_true", help="leave out checks that need allagio.dev")
    parser.add_argument("--list", action="store_true", help="show the jobs that would run")
    return parser.parse_args()


def choose(jobs, arguments):
    if arguments.jobs:
        chosen = [job for job in jobs if {job["id"], job["id"].split("/")[0]} & set(arguments.jobs)]
        known = {name for job in jobs for name in (job["id"], job["id"].split("/")[0])}
        unknown = set(arguments.jobs) - known
        if unknown:
            sys.exit(f"unknown job: {', '.join(sorted(unknown))}")
        return chosen
    if arguments.all:
        return jobs
    return affected(jobs, output("git", "diff", "--name-only", f"{arguments.base}...HEAD").splitlines())


def main():
    arguments = parse_arguments()
    jobs = choose(load_jobs(), arguments)
    if arguments.list:
        print("\n".join(job["id"] for job in jobs))
        return 0
    if output("git", "status", "--porcelain"):
        print("Uncommitted changes are not checked.")
    if output("git", "rev-list", f"HEAD..{arguments.base}"):
        print(f"HEAD does not contain {arguments.base}. Merge it first to check what will land.")
    commit = output("git", "rev-parse", "HEAD")
    logs = Path(tempfile.mkdtemp(prefix="allagio-check-logs-"))
    print(f"Checking {commit[:7]} with {len(jobs)} jobs. Logs: {logs}", flush=True)
    failures = 0
    with concurrent.futures.ThreadPoolExecutor(arguments.parallel) as pool:
        running = [pool.submit(Job(job, commit, logs, arguments.skip_live).run) for job in jobs]
        for done in concurrent.futures.as_completed(running):
            job, failed, seconds = done.result()
            failures += failed is not None
            print(f"{'FAILED' if failed else 'passed'}  {job.spec['id']}  {seconds:.0f}s" + (f"  at: {failed}" if failed else ""), flush=True)
            for item in job.not_checked:
                print(f"        not checked: {item}", flush=True)
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
