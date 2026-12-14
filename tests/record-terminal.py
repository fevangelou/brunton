#!/usr/bin/env python3
"""Record a real terminal session as timed output, for render-terminal.mjs.

    tests/record-terminal.py out.json COLSxROWS scenario.txt -- command [args]

Scenario lines:  wait SECONDS | type TEXT | key NAME | until TEXT
"until" waits for TEXT to appear in output that arrives after the last key.
"""
import fcntl, json, os, pty, re, select, struct, sys, termios, time

out, size, scenario = sys.argv[1:4]
command = sys.argv[sys.argv.index("--") + 1:]
cols, rows = map(int, size.split("x"))
KEYS = {"enter": "\r", "esc": "\x1b", "up": "\x1b[A", "down": "\x1b[B", "tab": "\t", "ctrl-c": "\x03", "ctrl-d": "\x04"}
pid, fd = pty.fork()
if pid == 0:
    os.environ.update(TERM="xterm-256color", COLORTERM="truecolor")
    os.execvp(command[0], command)
fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", rows, cols, 0, 0))
start, events, recent, alive = time.time(), [], "", True


def pump(seconds, stop=None):
    """Collect output for a while, or until the text `stop` shows up."""
    global recent, alive
    if stop and stop in recent:
        return True
    end = time.time() + seconds
    while alive and time.time() < end:
        if not select.select([fd], [], [], 0.02)[0]:
            continue
        try:
            data = os.read(fd, 65536)
        except OSError:
            data = b""
        if not data:
            alive = False
            return False
        # answer what programs ask at startup, in the order a terminal would
        if b"\x1b]11;?" in data:
            os.write(fd, b"\x1b]11;rgb:0000/0000/0000\x1b\\")
        if b"\x1b[6n" in data:
            os.write(fd, b"\x1b[1;1R")
        text = data.decode("utf-8", "replace")
        events.append([round(time.time() - start, 3), text])
        recent += re.sub(r"\x1b\[[0-9;?]*[a-zA-Z]", "", text)
        if stop and stop in recent:
            return True
    return stop is None


for line in open(scenario):
    verb, _, arg = line.rstrip("\n").partition(" ")
    if verb == "wait":
        pump(float(arg))
    elif verb == "type":
        for ch in arg:
            os.write(fd, ch.encode())
            pump(0.055)
    elif verb == "key":
        recent = ""
        os.write(fd, KEYS.get(arg, arg).encode())
        pump(0.15)
    elif verb == "until":
        if not pump(180, arg):
            sys.exit(f"never saw {arg!r}; last output: {recent[-400:]!r}")
pump(0.3)
os.kill(pid, 9)
json.dump({"cols": cols, "rows": rows, "events": events}, open(out, "w"))
print(f"{out}: {len(events)} events, {events[-1][0]:.1f}s")
