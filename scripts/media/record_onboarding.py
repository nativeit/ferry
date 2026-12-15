#!/usr/bin/env python3
"""Drive `ferry` first-run onboarding in a pty and write an asciicast v2 file.

Runs against a sandbox HOME (/home/demo) with fake profiles, never your own.
See docs/images/README.md.

usage: record_onboarding.py OUT.cast
"""
import json, os, pty, select, sys, time, struct, fcntl, termios

COLS, ROWS = 114, 40
OUT = sys.argv[1]
PROMPT = "\x1b[1;32mdemo@ferry\x1b[0m:\x1b[1;34m~/work\x1b[0m$ "

# (wait-for substring, answer to type)
SCRIPT = [
    ("comma separated)", ""),
    ("conflicts)", ""),
    ("Priority for brave", "50"),
    ("Priority for chrome", ""),
    ("Priority for firefox", "100"),
    ("Sync bookmarks?", ""),
    ("Full Sync", ""),
    ("Sync session cookies?", "y"),
    ("Domains to sync", "github.com, example.org"),
    ("commonly used session cookies?", ""),
    ("Compare browser settings", ""),
    ("Match extensions", ""),
    ("Maintenance window", "03:30"),
    ("background service", "y"),
]

events = []
clock = 0.0  # virtual time: real output time compressed, typing paced


def emit(data, dt=0.0):
    global clock
    clock += dt
    events.append([round(clock, 3), "o", data])


def type_text(s):
    for ch in s:
        emit(ch, 0.07)


emit(PROMPT, 0.3)
emit("", 0.6)
type_text("ferry")
emit("\r\n", 0.25)

env = dict(os.environ, HOME="/home/demo", PATH="/home/demo/bin:/usr/bin:/bin",
           TERM="xterm-256color", COLUMNS=str(COLS), LINES=str(ROWS))
for k in list(env):
    if k.startswith(("XDG_", "FERRY_")):
        del env[k]
pid, fd = pty.fork()
if pid == 0:
    os.chdir("/home/demo/work")
    os.execve("/home/demo/bin/ferry", ["ferry"], env)
fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", ROWS, COLS, 0, 0))
# The pty echoes what we type, so typed answers are recorded from the echo.

buf = ""
step = 0


def read_some(timeout):
    r, _, _ = select.select([fd], [], [], timeout)
    if not r:
        return None
    try:
        return os.read(fd, 65536).decode("utf-8", "replace")
    except OSError:
        return ""


deadline = time.time() + 60
while time.time() < deadline:
    data = read_some(0.4)
    if data == "":
        break
    if data:
        # pace multi-line output a little so it reads like a real terminal
        lines = data.split("\n")
        for i, ln in enumerate(lines):
            emit(ln + ("\n" if i < len(lines) - 1 else ""), 0.04)
        buf += data
    if step < len(SCRIPT) and SCRIPT[step][0] in buf and (buf.rstrip().endswith(":")):
        ans = SCRIPT[step][1]
        emit("", 0.9)  # reader pause
        for ch in ans:
            os.write(fd, ch.encode())
            echo = read_some(1.0) or ""
            emit(echo, 0.09)
        os.write(fd, b"\r")
        echo = read_some(1.0) or ""
        emit(echo, 0.3)
        buf = echo
        step += 1

try:
    os.kill(pid, 9)
except Exception:
    pass
os.waitpid(pid, 0)
emit(PROMPT, 0.4)
emit("", 3.5)

with open(OUT, "w") as f:
    f.write(json.dumps({"version": 2, "width": COLS, "height": ROWS,
                        "env": {"TERM": "xterm-256color", "SHELL": "/bin/bash"}}) + "\n")
    for e in events:
        f.write(json.dumps(e) + "\n")
print("steps answered:", step, "of", len(SCRIPT), "duration", round(clock, 1))
