#!/usr/bin/env -S uv run --script
# /// script
# requires-python = ">=3.11"
# dependencies = ["anthropic>=1.0"]
# ///
"""
Serve the sysdef viewer prototypes.

Static files from this folder (pages, model.json, derived/), plus POST /api/ask
for the "Ask the tree" prototype (see ask.py). Detachable, like the plan viewer.

Usage:
  uv run serve.py               — foreground, on a free port the OS picks
  uv run serve.py --detach      — start in the background, print the URL, return
  uv run serve.py --status      — is a background server running, and where
  uv run serve.py --stop        — stop the background server
  uv run serve.py --port 4711   — explicit port

Detached state lives in .serve/ (gitignored): sysdef-viewers.json + .log.
"""

import argparse
import json
import os
import signal
import subprocess
import sys
import time
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))

SCRATCH = HERE / ".serve"  # gitignored: the running server's address and log
STATE_FILE = SCRATCH / "sysdef-viewers.json"
LOG_FILE = SCRATCH / "sysdef-viewers.log"


class Handler(SimpleHTTPRequestHandler):
    def end_headers(self):
        # Prototypes change constantly; never serve a stale page or model.
        self.send_header("Cache-Control", "no-store")
        super().end_headers()

    def do_GET(self):  # noqa: N802 (http.server API)
        if self.path == "/favicon.ico":  # browsers ask for it; answer quietly instead of a 404
            self.send_response(204)
            self.end_headers()
            return
        super().do_GET()

    def do_POST(self):  # noqa: N802 (http.server API)
        if self.path != "/api/ask":
            self.send_error(404)
            return
        import importlib

        import ask  # lazy: only the Ask prototype needs the LLM client
        import llm

        # Reload when the files changed, so edits to the prototype take effect without a restart.
        stamp = max((HERE / n).stat().st_mtime for n in ("ask.py", "llm.py"))
        if stamp > getattr(Handler, "_ask_stamp", 0):
            if getattr(Handler, "_ask_stamp", 0):
                importlib.reload(llm)
                importlib.reload(ask)
            Handler._ask_stamp = stamp

        body = json.loads(self.rfile.read(int(self.headers.get("Content-Length", "0"))) or b"{}")
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.end_headers()
        try:
            for event in ask.answer(body.get("question", "")):
                self.wfile.write(f"data: {json.dumps(event)}\n\n".encode())
                self.wfile.flush()
        except BrokenPipeError:
            pass
        except Exception as exc:  # surface the failure to the page instead of a silent hang
            self.wfile.write(f"data: {json.dumps({'type': 'error', 'message': str(exc)})}\n\n".encode())

    def log_message(self, format, *args):  # noqa: A002
        pass


def slot_port() -> int | None:
    """No fixed port here: the operating system picks a free one."""
    return None


def bind(port: int | None) -> ThreadingHTTPServer:
    """Explicit port, else an OS-picked one. Never scan upward."""
    handler = partial(Handler, directory=str(HERE))
    if port is not None:
        return ThreadingHTTPServer(("127.0.0.1", port), handler)
    candidate = slot_port()
    if candidate is not None:
        try:
            return ThreadingHTTPServer(("127.0.0.1", candidate), handler)
        except OSError:
            print(f"slot port {candidate} busy — falling back to an OS-picked port")
    return ThreadingHTTPServer(("127.0.0.1", 0), handler)


def _is_ours(pid) -> bool:
    """Alive and one of ours? Never signal a pid we can't confirm (pids get recycled)."""
    if not isinstance(pid, int):
        return False
    try:
        cmd = subprocess.run(["ps", "-p", str(pid), "-o", "command="], capture_output=True, text=True, check=True).stdout
    except subprocess.CalledProcessError:
        return False
    return "viewers/serve.py" in cmd


def read_state() -> dict | None:
    try:
        state = json.loads(STATE_FILE.read_text())
    except (FileNotFoundError, json.JSONDecodeError):
        return None
    if not _is_ours(state.get("pid")):
        STATE_FILE.unlink(missing_ok=True)
        return None
    return state


def detach(port: int | None) -> None:
    existing = read_state()
    if existing:
        print(f"Already running (pid {existing['pid']})\n  → {existing['url']}")
        return
    SCRATCH.mkdir(parents=True, exist_ok=True)
    cmd = [sys.executable, str(Path(__file__).resolve())] + (["--port", str(port)] if port is not None else [])
    with open(LOG_FILE, "ab") as log:
        proc = subprocess.Popen(cmd, stdout=log, stderr=log, start_new_session=True, cwd=str(HERE))
    for _ in range(50):
        time.sleep(0.1)
        state = read_state()
        if state and state.get("pid") == proc.pid:
            print(f"Sysdef viewers running in the background (pid {proc.pid}, log: {LOG_FILE})\n  → {state['url']}")
            return
    print(f"Server did not report in within 5s — check {LOG_FILE}")
    sys.exit(1)


def stop() -> None:
    state = read_state()
    if not state:
        print("No background server running.")
        return
    os.kill(state["pid"], signal.SIGTERM)
    for _ in range(30):
        if not _is_ours(state["pid"]):
            break
        time.sleep(0.1)
    STATE_FILE.unlink(missing_ok=True)
    print(f"Stopped (pid {state['pid']}).")


def main() -> None:
    parser = argparse.ArgumentParser(description="Serve the sysdef viewer prototypes")
    parser.add_argument("--port", type=int, default=None)
    parser.add_argument("--detach", action="store_true")
    parser.add_argument("--stop", action="store_true")
    parser.add_argument("--status", action="store_true")
    args = parser.parse_args()
    if args.stop:
        return stop()
    if args.status:
        state = read_state()
        print(f"Running (pid {state['pid']}, since {state['started_at']})\n  → {state['url']}" if state else "Not running.")
        return
    if args.detach:
        return detach(args.port)

    server = bind(args.port)
    url = f"http://localhost:{server.server_address[1]}/"
    SCRATCH.mkdir(parents=True, exist_ok=True)
    STATE_FILE.write_text(json.dumps({"pid": os.getpid(), "url": url, "started_at": time.strftime("%Y-%m-%dT%H:%M:%S%z")}))
    print(f"Sysdef viewers serving {HERE}\n  → {url}", flush=True)
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        state = read_state()
        if state and state.get("pid") == os.getpid():
            STATE_FILE.unlink(missing_ok=True)


if __name__ == "__main__":
    main()
