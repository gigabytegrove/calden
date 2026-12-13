#!/usr/bin/env python3
"""Host-admin migration for the legacy Dokploy Raw Calden Compose deployment."""
import datetime
import fcntl
import getpass
import json
import os
from pathlib import Path
import subprocess
import sys
import time
import urllib.request
import urllib.parse

PROJECT = "testing-projects-calden-7uwn40"
APP = PROJECT + "-calden-1"
DB = PROJECT + "-db-1"
IMAGE = "ghcr.io/gigabytegrove/calden:2.0.5"
ROOT = Path("/root/builds/calden")
BASE = "http://127.0.0.1:8567/api/"

def require(condition, message):
    if not condition:
        raise RuntimeError(message)

def run(*args, capture=False, input_data=None, stdout=None, check=True):
    return subprocess.run(args, input=input_data, stdout=subprocess.PIPE if capture else stdout,
                          stderr=subprocess.PIPE if capture else None, check=check)

def out(*args):
    return run(*args, capture=True).stdout.decode().strip()

def inspect(name):
    return json.loads(out("docker", "inspect", name))[0]

def api(key, endpoint, data=None):
    body = None if data is None else json.dumps(data).encode()
    req = urllib.request.Request(BASE + endpoint, data=body,
        headers={"x-api-key": key, "Content-Type": "application/json", "Accept": "application/json"},
        method="GET" if data is None else "POST")
    with urllib.request.urlopen(req, timeout=30) as response:
        payload = response.read()
    return json.loads(payload) if payload else None

def save(path, data):
    path.write_text(json.dumps(data, indent=2) + "\n")
    path.chmod(0o600)

def envmap(container):
    return dict(x.split("=", 1) for x in container["Config"]["Env"])

def mount(container, target):
    matches = [x for x in container["Mounts"] if x["Destination"] == target]
    require(len(matches) == 1 and matches[0]["Type"] == "volume", "Expected named volume for " + target)
    return matches[0]["Name"]

def compose(project_dir, file, *args, capture=False):
    return run("docker", "compose", "--project-directory", str(project_dir),
               "-p", PROJECT, "-f", str(file), *args, capture=capture)

def wait_health(name, version, seconds=240):
    deadline = time.monotonic() + seconds
    while time.monotonic() < deadline:
        result = run("docker", "exec", name, "wget", "-qO-",
                     "http://127.0.0.1:8787/api/health", capture=True, check=False)
        if result.returncode == 0:
            try:
                data = json.loads(result.stdout)
                if data.get("ok") is True and data.get("version") == version:
                    return
            except (ValueError, TypeError):
                pass
        time.sleep(2)
    raise RuntimeError("Calden did not report healthy version " + version)

def copy_volume(source, destination, label):
    run("docker", "volume", "create", "--label", "calden.migration=" + label, destination)
    run("docker", "run", "--rm", "--network", "none", "--entrypoint", "/bin/bash",
        "--mount", "type=volume,source=" + source + ",target=/source,readonly",
        "--mount", "type=volume,source=" + destination + ",target=/target",
        IMAGE, "-o", "pipefail", "-ec", "tar -C /source -cf - . | tar -C /target -xpf -")

def main():
    os.umask(0o077)
    require(os.geteuid() == 0 and out("hostname", "-s") == "dockeradm", "Run as root on dockeradm.")
    ROOT.mkdir(parents=True, exist_ok=True)
    lock = (ROOT / "single-container.lock").open("a")
    fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
    stamp = datetime.datetime.now(datetime.timezone.utc).strftime("%Y%m%d-%H%M%S") + "-" + str(os.getpid())
    work = ROOT / "migration" / stamp
    work.mkdir(parents=True)
    print("Recovery directory:", work, flush=True)
    key = getpass.getpass("Dokploy API key (Settings > Profile > API/CLI Keys): ")
    require(bool(key.strip()), "Missing Dokploy API key.")
    projects = api(key, "project.all")
    matches = [c for p in projects for e in p.get("environments", [])
               for c in e.get("compose", []) if c.get("appName") == PROJECT]
    require(len(matches) == 1, "Could not uniquely identify the Dokploy Compose application.")
    compose_id = matches[0]["composeId"]
    record = api(key, "compose.one?" + urllib.parse.urlencode({"composeId": compose_id}))
    require(record.get("appName") == PROJECT and record.get("sourceType") == "raw"
            and record.get("composeType") == "docker-compose",
            "Expected the existing Dokploy Raw Docker Compose deployment.")
    require(isinstance(record.get("composeFile"), str) and record["composeFile"].strip(),
            "Missing original Dokploy Compose definition.")
    require(record.get("composeStatus") != "running", "Dokploy is currently deploying this application.")
    save(work / "dokploy-original.json", record)
    app, db = inspect(APP), inspect(DB)
    for item, service in ((app, "calden"), (db, "db")):
        labels = item["Config"]["Labels"]
        require(labels.get("com.docker.compose.project") == PROJECT and
                labels.get("com.docker.compose.service") == service and item["State"]["Running"],
                "Unexpected live container identity.")
    labels = app["Config"]["Labels"]
    directory = Path(labels["com.docker.compose.project.working_dir"])
    files = labels["com.docker.compose.project.config_files"].split(",")
    require(directory.is_dir() and all(Path(f).is_file() for f in files), "Compose source unavailable.")
    base = ["docker", "compose", "--project-directory", str(directory), "-p", PROJECT]
    for f in files:
        base += ["-f", f]
    original = json.loads(out(*base, "config", "--format", "json"))
    require(set(original["services"]) in ({"calden", "db"}, {"calden", "db", "secrets"}),
            "Unexpected services; refusing to alter unrelated services.")
    save(work / "original-compose.json", original)
    aenv, denv = envmap(app), envmap(db)
    require(not aenv.get("CALDEN_DATABASE_URL"), "Explicit database URL requires a custom migration.")
    require(aenv.get("CALDEN_DB_PASSWORD_FILE") == "/run/calden-secrets/db-password",
            "Unexpected database credential layout.")
    require(aenv.get("CALDEN_DB_HOST") == "db" and aenv.get("CALDEN_DB_PORT", "5432") == "5432",
            "Unexpected legacy database connection.")
    require(aenv.get("CALDEN_DATA_DIR", "/data") == "/data", "Unexpected application data directory.")
    user, name = denv["POSTGRES_USER"], denv["POSTGRES_DB"]
    require(aenv.get("CALDEN_DB_USER", "calden") == user and aenv.get("CALDEN_DB_NAME", "calden") == name,
            "Application and database identities differ.")
    run("docker", "exec", DB, "sh", "-ec", 'test "$(cat "$PGDATA/PG_VERSION")" = 17')
    run("docker", "exec", APP, "sh", "-ec",
        "test -s /run/calden-secrets/db-password && test ! -e /data/.calden-restore-pending.tar.gz")
    source_volumes = {"/data": mount(app, "/data"), "/run/calden-secrets": mount(app, "/run/calden-secrets"),
                      "/var/lib/postgresql/data": mount(db, "/var/lib/postgresql/data")}
    require(len(set(source_volumes.values())) == 3, "Unexpected overlapping volume layout.")
    require(mount(db, "/run/calden-secrets") == source_volumes["/run/calden-secrets"],
            "Application and database do not share the original credential volume.")
    old_version = json.loads(out("docker", "exec", APP, "wget", "-qO-",
                                 "http://127.0.0.1:8787/api/health"))["version"]
    require(old_version == "2.0.4", "Expected live Calden 2.0.4.")
    # Pull before downtime, and verify the actual image binary rather than its tag alone.
    run("docker", "pull", IMAGE)
    require("Version: 2.0.5" in out("docker", "run", "--rm", "--network", "none",
                                  "--entrypoint", "/app/calden", IMAGE, "version"), "Wrong image version.")
    # Preserve the old image by immutable local aliases for rollback.
    for service, item in (("calden", app), ("db", db)):
        alias = "calden-rollback/" + service + ":" + stamp
        run("docker", "tag", item["Image"], alias)
        original["services"][service]["image"] = alias
        original["services"][service].pop("build", None)
    save(work / "rollback-compose.json", original)
    candidate = json.loads(json.dumps(original))
    service = candidate["services"]["calden"]
    candidate["services"] = {"calden": service}
    service["image"] = IMAGE
    for field in ("build", "depends_on", "entrypoint", "command", "user"):
        service.pop(field, None)
    service["stop_grace_period"] = "60s"
    env = service.setdefault("environment", {})
    require(isinstance(env, dict), "Expected normalized environment mapping.")
    for k in ("CALDEN_DATABASE_URL", "CALDEN_DB_PASSWORD", "CALDEN_DB_PASSWORD_FILE",
              "CALDEN_DB_HOST", "CALDEN_DB_PORT", "CALDEN_DB_SSLMODE"):
        env.pop(k, None)
    env.update(CALDEN_DB_NAME=name, CALDEN_DB_USER=user, CALDEN_DATA_DIR="/data",
               CALDEN_DB_HOST="127.0.0.1", CALDEN_DB_PORT="5432",
               CALDEN_DB_PASSWORD_FILE="/run/calden-secrets/db-password", CALDEN_DB_SSLMODE="disable")
    targets = {"/data": "data", "/run/calden-secrets": "secrets", "/var/lib/postgresql/data": "db"}
    require(all(isinstance(v, dict) for v in service.get("volumes", [])), "Unexpected Compose volume format.")
    service["volumes"] = [v for v in service.get("volumes", []) if v["target"] not in targets]
    candidate.setdefault("volumes", {})
    new_volumes = {}
    for target, short in targets.items():
        volume_key = "calden-internal-" + short
        volume_name = PROJECT + "-single-" + stamp + "-" + short
        require(not run("docker", "volume", "inspect", volume_name, capture=True, check=False).returncode == 0,
                "Migration destination volume already exists.")
        new_volumes[target] = volume_name
        candidate["volumes"][volume_key] = {"name": volume_name, "external": True}
        service["volumes"].append({"type": "volume", "source": volume_key, "target": target})
    used = {v.get("source") for v in service["volumes"] if v.get("type") == "volume"}
    candidate["volumes"] = {k: v for k, v in candidate["volumes"].items() if k in used}
    save(work / "single-compose.json", candidate)
    # Prevent an accidental simultaneous Dokploy deployment during the cutover.
    old_auto = record.get("autoDeploy")
    changed_record = False
    stopped = False
    exposed = False
    try:
        api(key, "compose.update", {"composeId": compose_id, "autoDeploy": False})
        changed_record = True
        print("Stopping Calden for a consistent migration snapshot.", flush=True)
        stopped = True
        run("docker", "stop", "-t", "60", APP)
        with (work / "calden.dump").open("wb") as dump:
            run("docker", "exec", DB, "sh", "-ec",
                'export PGPASSWORD="$(cat "$POSTGRES_PASSWORD_FILE")"; exec pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" -Fc',
                stdout=dump)
        require((work / "calden.dump").stat().st_size > 0, "Empty database dump.")
        with (work / "calden.dump").open("rb") as dump:
            subprocess.run(["docker", "exec", "-i", DB, "pg_restore", "--list"], stdin=dump,
                           stdout=subprocess.DEVNULL, check=True)
        run("docker", "stop", "-t", "60", DB)
        require(inspect(DB)["State"]["ExitCode"] == 0, "PostgreSQL did not shut down cleanly.")
        for target, source in source_volumes.items():
            copy_volume(source, new_volumes[target], stamp)
        # Rehearse the exact offline cluster and application data without external traffic.
        probe = PROJECT + "-migration-probe-" + stamp
        try:
            cmd = ["docker", "run", "-d", "--name", probe, "--network", "none",
                   "--stop-timeout", "60", "-e", "CALDEN_DB_USER=" + user,
                   "-e", "CALDEN_DB_NAME=" + name]
            for target, volume in new_volumes.items():
                cmd += ["-v", volume + ":" + target]
            run(*cmd, IMAGE)
            wait_health(probe, "2.0.5")
            run("docker", "stop", "-t", "60", probe)
            require(inspect(probe)["State"]["ExitCode"] == 0, "Isolated migration shutdown failed.")
        finally:
            run("docker", "rm", "-fv", probe, check=False)
        # Discard only the rehearsal copies, then recopy the original stopped volumes.
        # This prevents any isolated background job activity from entering production.
        for target, source in source_volumes.items():
            run("docker", "volume", "rm", new_volumes[target])
            copy_volume(source, new_volumes[target], stamp)
        compose(directory, work / "single-compose.json", "config", "--quiet")
        # Save the new topology at the actual deployment manager, not merely on disk.
        api(key, "compose.update", {"composeId": compose_id,
                                    "composeFile": (work / "single-compose.json").read_text(),
                                    "sourceType": "raw", "autoDeploy": False})
        updated = api(key, "compose.one?" + urllib.parse.urlencode({"composeId": compose_id}))
        require(updated.get("composeFile") == (work / "single-compose.json").read_text(),
                "Dokploy did not persist the replacement Compose definition.")
        exposed = True
        compose(directory, work / "single-compose.json", "up", "-d", "--no-build", "--pull", "never",
                "--no-deps", "calden")
        wait_health(APP, "2.0.5")
        running = inspect(APP)
        for target, volume in new_volumes.items():
            require(mount(running, target) == volume, "Replacement volume mismatch: " + target)
        require(running["Image"] == out("docker", "image", "inspect", "-f", "{{.Id}}", IMAGE),
                "Replacement image identity mismatch.")
        # Once the public service can accept writes, do not roll back to a stale database.
        require(out("docker", "exec", APP, "sh", "-ec",
            'export PGPASSWORD="$(cat /run/calden-secrets/db-password)"; exec psql -X -w -h 127.0.0.1 -U "$CALDEN_DB_USER" -d "$CALDEN_DB_NAME" -Atqc "SHOW listen_addresses"')
            == "127.0.0.1", "Internal database is not loopback-only.")
        # Old containers are already stopped; do not remove old volumes or images.
        run("docker", "rm", DB)
        secret_name = PROJECT + "-secrets-1"
        existing = run("docker", "inspect", secret_name, capture=True, check=False)
        if existing.returncode == 0:
            secret = json.loads(existing.stdout)[0]
            sl = secret["Config"]["Labels"]
            if sl.get("com.docker.compose.project") == PROJECT and sl.get("com.docker.compose.service") == "secrets" and not secret["State"]["Running"]:
                run("docker", "rm", secret_name)
        api(key, "compose.update", {"composeId": compose_id, "autoDeploy": old_auto})
        names = out("docker", "ps", "--filter", "label=com.docker.compose.project=" + PROJECT, "--format", "{{.Names}}").splitlines()
        require(names == [APP], "Unexpected running containers in Calden project.")
        print("PASS: Calden 2.0.5, one running container, PostgreSQL internal.")
        print("Original volumes and recovery files retained:", work)
    except BaseException:
        if not exposed:
            print("Migration failed before acceptance; restoring original deployment.", file=sys.stderr)
            if changed_record:
                try:
                    api(key, "compose.update", {"composeId": compose_id, "composeFile": record["composeFile"],
                                               "sourceType": "raw", "autoDeploy": old_auto})
                except Exception:
                    print("WARNING: Dokploy definition restore failed; use saved record.", file=sys.stderr)
            if stopped:
                try:
                    run("docker", "stop", "-t", "60", APP, check=False)
                    compose(directory, work / "rollback-compose.json", "up", "-d", "--no-build", "--pull", "never")
                    wait_health(APP, old_version)
                    print("Original Calden health verified.", file=sys.stderr)
                except Exception:
                    print("CRITICAL: Automatic rollback did not complete. Recovery files: " + str(work), file=sys.stderr)
        else:
            print("The replacement may have accepted live writes; both data sets are preserved. Do not revert to stale data automatically.", file=sys.stderr)
        raise

if __name__ == "__main__":
    try:
        main()
    except (Exception, KeyboardInterrupt) as error:
        # Avoid printing subprocess arguments or API response bodies that could contain secrets.
        print("Migration did not complete:", type(error).__name__,
              str(error) if isinstance(error, RuntimeError) else "", file=sys.stderr)
        sys.exit(1)
