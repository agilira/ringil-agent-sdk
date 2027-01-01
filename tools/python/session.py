# session.py: runs the code it is given, one piece after another, and keeps
# what each worked out for the next. Copyright (c) 2026 AGILira - A. Giordano,
# SPDX: MPL-2.0
#
# A line of JSON in, {"code": ...}; a line of JSON out, {"text", "failed",
# "pictures", "open"}. What the code writes, its programs' too, goes in a file and from
# there in text: the pipe to the host is the session's alone.
import _thread
import ast
import base64
import gc
import io
import json
import linecache
import os
import sys
import tempfile
import threading
import time
import traceback
import types
import warnings

MOST_TEXT = int(sys.argv[1])
MOST_PICTURES = 4
MOST_WRITTEN = 200 << 20  # before the code is stopped: a disk is not filled
MOST_PIXELS = 2000  # of a picture's longer side

session = os.getpid()
home = os.getcwd()

asks = os.fdopen(os.dup(0), "r", encoding="utf-8")
answers = os.fdopen(os.dup(1), "w", encoding="utf-8", newline="\n")
nothing = os.open(os.devnull, os.O_RDONLY)
written = tempfile.TemporaryFile()

main = types.ModuleType("__main__")
main.__dict__["__builtins__"] = __builtins__
sys.modules["__main__"] = main
sys.path.append(home)  # last: a random.py of the user's takes no library's place
sys.argv = [""]
warnings.filterwarnings("ignore", message=".*non-interactive, and thus cannot be shown")
warnings.filterwarnings("ignore", message=".*multi-threaded, use of fork.*")


def streams():
    """Python's own three, new for each piece of code: one may close them, or
    put others in their place, or close what is under them."""
    os.dup2(nothing, 0)
    os.dup2(written.fileno(), 1)
    os.dup2(written.fileno(), 2)
    sys.stdin = open(0, encoding="utf-8", closefd=False)
    sys.stdout, sys.stderr = out = [
        open(n, "w", encoding="utf-8", errors="replace", newline="\n", closefd=False, buffering=1) for n in (1, 2)]
    return out


def show(value):
    """The value of a last line that is one, as it is best read."""
    if value is None:
        return
    pandas = sys.modules.get("pandas")
    if pandas and isinstance(value, (pandas.DataFrame, pandas.Series)):
        print(value.to_string(max_rows=60))
    else:
        print(repr(value))


def run(code, name):
    lines = code.splitlines(keepends=True)
    linecache.cache[name] = (len(code), None, lines, name)
    tree = ast.parse(code, name)
    last = None
    if tree.body and isinstance(tree.body[-1], ast.Expr) and not code.rstrip().endswith(";"):
        last = ast.Expression(tree.body.pop().value)
    exec(compile(tree, name, "exec"), main.__dict__)
    if last:
        show(eval(compile(last, name, "eval"), main.__dict__))


def pictures():
    """The charts left open, that nobody would see, and closed; and how many
    are left out."""
    plt = sys.modules.get("matplotlib.pyplot")
    if not plt:
        return [], 0
    out = []
    more = len(plt.get_fignums()) - MOST_PICTURES
    try:
        for n in plt.get_fignums()[:MOST_PICTURES]:
            b = io.BytesIO()
            one = plt.figure(n)
            dpi = min(100, MOST_PIXELS / max(one.get_size_inches()))
            one.savefig(b, format="png", dpi=dpi, bbox_inches="tight")
            out.append(base64.b64encode(b.getvalue()).decode())
    finally:
        plt.close("all")
    return out, max(more, 0)


def place(one):
    """Where in the session's folder the file one is, whose name may be told
    from a folder the code has left since; "" for one elsewhere, as what is kept
    aside for a while: on Windows that has a name too."""
    name = os.fsdecode(one.name)
    for base in (os.getcwd(), home):
        at = os.path.realpath(os.path.join(base, name))
        if os.path.exists(at) and os.path.samestat(os.stat(at), os.fstat(one.fileno())):
            break
    else:
        return ""
    try:
        at = os.path.relpath(at, os.path.realpath(home))
    except ValueError:  # another disk
        return ""
    return "" if at.split(os.sep)[0] == os.pardir else at


def files():
    """The files the code holds open to write in. What it wrote goes in them:
    a text is then all there, and of the others, that a library ends when it
    closes them (a workbook, an archive), the paths are answered."""
    held = [one for one in gc.get_objects() if issubclass(type(one), io.IOBase)]
    under = set()
    out = []
    for one in sorted(held, key=lambda one: not issubclass(type(one), io.TextIOWrapper)):
        try:
            if one.closed or not one.writable():
                continue
            one.flush()
            if issubclass(type(one), io.TextIOWrapper):
                under |= {id(one.buffer), id(getattr(one.buffer, "raw", None))}
            elif id(one) not in under and not isinstance(one.name, int):
                out.append(place(one))
        except Exception:
            pass  # one of the code's own making, or a full disk
    return sorted(set(out) - {""})


def unfinished():
    """files(), without those nobody can close any more."""
    out = files()
    if out:
        gc.collect()
        out = files()
    return out


def said(why):
    """What went wrong, from the code's own lines on."""
    at = why.__traceback__
    while at and at.tb_frame.f_code.co_filename == said.__code__.co_filename:
        at = at.tb_next
    return "".join(traceback.format_exception(type(why), why, at))


def watch():
    """Stops the code that writes without end, where the system has no limit."""
    while True:
        time.sleep(0.5)
        if busy and os.fstat(written.fileno()).st_size > MOST_WRITTEN:
            _thread.interrupt_main()


def cut(file, most):
    """What is in file, without its middle when it is longer than most."""
    size = file.seek(0, os.SEEK_END)
    file.seek(0)
    if size <= most:
        return file.read()
    half = most // 2
    start = file.read(half)
    file.seek(size - half)
    return start + b"\n[... %d bytes left out ...]\n" % (size - 2 * half) + file.read(half)


def flush(out):
    for one in out:
        try:
            one.flush()
        except (ValueError, OSError):
            pass  # the code closed it, or filled it


def text(out, failed):
    """What was written since the last time, and what failed."""
    flush(out)
    failed = cut(io.BytesIO(failed.encode("utf-8", "replace")), MOST_TEXT // 2)
    told = cut(written, MOST_TEXT - len(failed))
    for _ in range(2):
        written.seek(0)
        written.truncate()
        flush(out)  # what had no room left: it is not of the next answer
    return (told + failed).decode("utf-8", "replace")


busy = False
threading.Thread(target=watch, daemon=True).start()
base_threads = threading.active_count()
count = 0
for line in asks:
    req = json.loads(line)
    req_id = req.get("id", "")
    code = req["code"]
    count += code != ""  # the host's first, to see that Python is on
    os.chdir(home)
    failed, seen, out = "", [], streams()
    busy = True
    try:
        run(code, f"<code {count}>")
    except SystemExit as why:
        failed = f"The code ended itself: {why.code!r}\n" if why.code else ""
    except BaseException as why:
        failed = said(why)
    busy = False
    if os.getpid() != session:
        os._exit(0)  # a copy of the session that the code made: it answers nobody
    try:
        seen, more = pictures()
        if more:
            os.write(1, b"[%d more charts are not shown: at most %d at a time]\n" % (more, MOST_PICTURES))
    except Exception as why:
        failed += f"The chart cannot be drawn: {why}\n"
    leaked = threading.active_count() > base_threads
    answers.write(json.dumps({"id": req_id, "text": text(out, failed), "failed": failed != "", "pictures": seen, "open": unfinished(), "leaked": leaked}) + "\n")
    answers.flush()
