import contextlib
import io
import json
import os
import sys
from collections import OrderedDict
from beancount import loader
from beancount.query.shell import BQLShell

# One active book per process. Watch included files and directories
# (including newly created files matching include globs).
def fingerprint(path, includes):
    files = set(includes) | {path}
    for directory, dirs, names in os.walk(os.path.dirname(path)):
        dirs[:] = [d for d in dirs if d != ".git"]
        files.add(directory)
        files.update(os.path.join(directory, n) for n in names
                     if n.endswith((".bean", ".beancount")))
    return {p: (st.st_mtime_ns, st.st_size, st.st_ino)
            for p in files for st in [os.stat(p)]}

book = stamp = None
includes = []
cache = OrderedDict()
size = 0

def execute(path, sql):
    global book, stamp, includes, size
    path = os.path.abspath(path)
    if book != path or stamp != fingerprint(path, includes):
        book = None
        cache.clear()
        size = 0
        before = fingerprint(path, [])
        loaded = loader.load_file(path)
        if before != fingerprint(path, []):
            raise RuntimeError("book changed")
        includes = loaded[2]["include"]
        stamp = fingerprint(path, includes)
        execute.loaded = loaded
        book = path
    if sql in cache:
        cache.move_to_end(sql)
        return cache[sql]
    output = io.StringIO()
    shell = BQLShell(False, lambda: execute.loaded, output, "csv")
    shell.on_Reload()
    shell.onecmd(sql)
    value = output.getvalue()
    if len(value) <= 2000000:
        while len(cache) >= 64 or size + len(value) > 8000000:
            size -= len(cache.popitem(last=False)[1])
        cache[sql] = value
        size += len(value)
    return value

for line in sys.stdin:
    try:
        with contextlib.redirect_stdout(sys.stderr):
            result = execute(*json.loads(line))
        print(json.dumps(result, ensure_ascii=False), flush=True)
    except Exception:
        print("null", flush=True)
