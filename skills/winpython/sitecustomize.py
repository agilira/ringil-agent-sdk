# sitecustomize.py: Python's own ways the Windows sandbox refuses, by ones it
# allows. Copyright (c) 2026 AGILira - A. Giordano, SPDX: MPL-2.0
#
# Loaded by Python itself as it starts (site), a script's children too (not
# those started with -I or without PYTHONPATH):
#   - NUL cannot be opened: an empty file of its own, gone when closed (it
#     does take space until then; io.FileIO is left as it is);
#   - a folder made for its owner alone (tempfile's, 0o700) would shut out
#     the sandbox itself: made with the permissions of the one it is in,
#     which is the run's own;
#   - a pipe has a name only under LOCAL\ (multiprocessing, asyncio).
# What it cannot help: Python says "Failed to find real location of" itself
# on stderr before this loads. The host drops it (python.go), a script that
# reads a child Python's stderr finds it.
import _winapi
import builtins
import io
import itertools
import os

_mkdir, _os_open, _open = os.mkdir, os.open, builtins.open
_count = itertools.count()
# where NUL's files go: the first Python's TEMP, whatever the script makes of it
_temp = os.environ.setdefault("RINGIL_TEMP", os.path.abspath(os.environ.get("TEMP", os.curdir)))


def mkdir(path, mode=0o777, *, dir_fd=None):
    return _mkdir(path, 0o777 if mode == 0o700 else mode, dir_fd=dir_fd)


def _null(path):
    try:
        name = os.fsdecode(path)
    except TypeError:
        return False  # an open file's number
    return name.replace("/", "\\").lower() in ("nul", "nul:", "\\\\.\\nul", "\\\\?\\nul")


def _empty():
    name = os.path.join(_temp, f"nul-{os.getpid()}-{next(_count)}")
    return _os_open(name, os.O_RDWR | os.O_CREAT | os.O_EXCL | os.O_TEMPORARY | os.O_BINARY)


def os_open(path, flags, mode=0o777, *, dir_fd=None):
    return _empty() if _null(path) else _os_open(path, flags, mode, dir_fd=dir_fd)


class _Open:
    """open, an object as the one it replaces: a class may hold it."""

    def __call__(self, file, mode="r", buffering=-1, encoding=None, errors=None,
                 newline=None, closefd=True, opener=None):
        if _null(file):
            opener = lambda *_: _empty()
        return _open(file, mode, buffering, encoding, errors, newline, closefd, opener)


def _local(call):
    root = "\\\\.\\pipe\\"

    def named(name, *args, **kwargs):
        if isinstance(name, str):
            norm = name.replace("/", "\\")
            if norm.lower().startswith(root) and not norm.lower().startswith(root + "local\\"):
                name = root + "LOCAL\\" + norm[len(root):]
        return call(name, *args, **kwargs)

    return named


os.mkdir, os.open = mkdir, os_open
builtins.open = io.open = _Open()
for _name in ("CreateNamedPipe", "CreateFile", "WaitNamedPipe"):
    setattr(_winapi, _name, _local(getattr(_winapi, _name)))
