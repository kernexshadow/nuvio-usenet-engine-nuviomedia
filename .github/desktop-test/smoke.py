"""Starts the sidecar the way a desktop app would and checks its lifecycle.

usage: smoke.py <command...>  (the command may start with `arch -x86_64`)
"""
import json
import secrets
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request


def health(port, token):
    request = urllib.request.Request(f"http://127.0.0.1:{port}/health")
    if token:
        request.add_header("Authorization", "Bearer " + token)
    try:
        return urllib.request.urlopen(request, timeout=5).status
    except urllib.error.HTTPError as error:
        return error.code


def main():
    command = sys.argv[1:]
    token = secrets.token_hex(24)
    cache = tempfile.mkdtemp()
    started = time.monotonic()
    process = subprocess.Popen(command, stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    bootstrap = {"token": token, "certificates": [], "memoryMiB": 128, "nzbCacheDir": cache}
    process.stdin.write(json.dumps(bootstrap).encode() + b"\n")
    process.stdin.flush()
    line = process.stdout.readline()
    if not line:
        print("FAIL: no readiness record;", process.stderr.read().decode().strip())
        return 1
    ready = json.loads(line)
    print(f"ready {ready} after {(time.monotonic() - started) * 1000:.0f} ms")
    failures = []
    if ready.get("protocol") != 1:
        failures.append("protocol")
    with_token, without_token = health(ready["port"], token), health(ready["port"], None)
    print(f"/health with token {with_token}, without token {without_token}")
    if with_token != 200 or without_token != 401:
        failures.append("health")
    process.stdin.close()
    closed = time.monotonic()
    code = process.wait(timeout=10)
    print(f"exit {code} {(time.monotonic() - closed) * 1000:.0f} ms after stdin closed")
    if code != 0:
        failures.append("exit")
    stderr = process.stderr.read().decode().strip()
    if stderr:
        print("stderr:", stderr[:500])
    print("PASS" if not failures else "FAIL: " + ", ".join(failures))
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
