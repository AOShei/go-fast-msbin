#!/usr/bin/env python3
"""Compare go-fast-msbin with the tools of the baseline, on the same files.

  ../bench-env/.venv-ooxml/bin/python bench/compare.py            # measure, then write
  ../bench-env/.venv-ooxml/bin/python bench/compare.py --large    # the large files again, then write
  ../bench-env/.venv-ooxml/bin/python bench/compare.py --write    # write again from comparison.json

The tools of bench/baseline.py (xlrd and calamine over every .xls of the
corpus, LibreOffice over a sample of each format, all of them on the large
generated files) are measured again, the same way, so that every number
here is of the same day and machine; bench/baseline.json, the record made
before this library read any file, is left as it is. This library is
measured as its command, `gofastmsbin -quiet -format text`, built here from
the working tree:

- the corpus, each format in one process of the command over all its
  files, the time that of the whole process (all files, read or failed);
  a file failed when the command reports an error for it;
- the large files, a process each, the best of three, with the peak
  resident size of the process.

Held-out files of the corpus are run like the others. Only counts are kept:
no name of a held-out file, and nothing a tool says about one, is written.

Writes bench/comparison.json (the numbers) and bench/comparison.md.
"""
import json
import os
import subprocess
import sys
import time

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(HERE)
sys.path.insert(0, HERE)
import baseline as base  # noqa: E402

BINARY = os.path.join(HERE, "out", "gofastmsbin")
RESULTS = os.path.join(HERE, "comparison.json")
OURS = "go-fast-msbin"


def build():
    os.makedirs(os.path.dirname(BINARY), exist_ok=True)
    subprocess.run(["go", "build", "-o", BINARY, "./cmd/gofastmsbin"], cwd=ROOT, check=True,
                   env={**os.environ, "GOWORK": "off"})


def ours_corpus():
    """Each format's files in one process of the command."""
    out = {}
    entries = base.manifest()
    for fmt in ("doc", "xls", "ppt"):
        paths = [os.path.join(base.TESTDATA, e["path"]) for e in entries if e["format"] == fmt]
        start = time.perf_counter()
        proc = subprocess.run([BINARY, "-quiet", "-format", "text", *paths], stdout=subprocess.DEVNULL,
                              stderr=subprocess.PIPE, timeout=1800)
        took = time.perf_counter() - start
        # An error is reported as "path: message"; with -quiet nothing else
        # is written to standard error for a file.
        failed = {p for p in paths for line in proc.stderr.decode("utf-8", "replace").splitlines()
                  if line.startswith(p + ": ")}
        out[fmt] = {"files": len(paths), "read": len(paths) - len(failed), "failed": len(failed),
                    "seconds, all files": round(took, 2),
                    "megabytes": round(sum(os.path.getsize(p) for p in paths) / 1e6, 1)}
        print(OURS, fmt, out[fmt], flush=True)
    return out


def ours_large():
    out = {}
    for name in ("large.xls", "large.doc", "large.ppt"):
        path = os.path.join(base.GENERATED, name)
        if not os.path.exists(path):
            continue
        best = None
        for _ in range(3):
            took, peak, status = base.run_contained([BINARY, "-quiet", "-format", "text", path], 900)
            if status == "ok" and (best is None or took < best[0]):
                best = (took, peak)
        out[name] = {"seconds": round(best[0], 2), "peak MB": round(best[1] / 1e6)} if best else {"status": "failed"}
        print(OURS, name, out[name], flush=True)
    return out


def measure(only_large=False):
    build()
    # The baseline's steps, saved here rather than in baseline.json. The
    # large files first: a program is started by fork (it is given a limit
    # before it runs), and the peak the kernel reports for it counts this
    # process's memory at the fork, which the corpus steps make large.
    base.RESULTS = RESULTS
    base.large()
    base.save("ours large", ours_large())
    if only_large:
        return
    base.corpus()
    base.save("ours corpus", ours_corpus())
    r = base.load()
    r["date"] = time.strftime("%Y-%m-%d")
    with open(RESULTS, "w", encoding="utf-8") as f:
        json.dump(r, f, indent=1, sort_keys=True)
        f.write("\n")


def write():
    with open(RESULTS, encoding="utf-8") as f:
        r = json.load(f)
    c, ours = r["corpus"], r["ours corpus"]
    lines = ["# Comparison", "",
             f"go-fast-msbin beside the tools of the baseline ([`baseline.md`](baseline.md)), all measured on {r['date']}",
             "on one machine (a Ryzen 9 9900X, 24 threads). Written by `bench/compare.py` from",
             "`bench/comparison.json`; the method is in the script.", "",
             "## The large files", "", "| File | Tool | Time | Peak memory |", "|---|---|---|---|"]
    for name in sorted(set(r["large"]) | set(r["ours large"])):
        rows = dict(r["large"].get(name, {}))
        rows[OURS] = r["ours large"].get(name, {"status": "not run"})
        for tool, v in sorted(rows.items(), key=lambda kv: kv[1].get("seconds", 1e9)):
            if "seconds" not in v:
                lines.append(f"| `{name}` | {tool} | {v.get('status', 'failed')} | |")
                continue
            what = tool + (f", to {v['converted to']}" if "converted to" in v else "") + (", text" if tool == OURS else "")
            state = "" if v.get("status", "ok") == "ok" else f" ({v['status']})"
            lines.append(f"| `{name}` | {what} | {v['seconds']:.2f} s{state} | {v['peak MB']:,} MB |")
    lines += ["", "Each run is a process of its own, the time that of the whole process from start to exit, the best",
              "of three for the Python tools and go-fast-msbin. LibreOffice's memory is that of its largest process.", "",
              "## The corpus", "",
              f"{sum(c['files'].values()):,} files: " + ", ".join(f"{n:,} `.{f}`" for f, n in sorted(c["files"].items())) + ".", "",
              "| Tool | Files | Read | Failed | Time |", "|---|---|---|---|---|"]
    for tool in base.TOOLS:
        v = c[tool]
        lines.append(f"| {tool} | {v['files']:,} `.xls` | {v['read']:,} | {v['failed']:,} | {v['seconds for the files read']:.1f} s, the files read, in one process |")
    for fmt in ("xls", "doc", "ppt"):
        v = ours[fmt]
        lines.append(f"| {OURS} | {v['files']:,} `.{fmt}` | {v['read']:,} | {v['failed']:,} | {v['seconds, all files']:.1f} s, all files, the whole process |")
    lines += ["", "A file counts as failed when the tool raises an error, or the command reports one, whatever the",
              "reason: among the files are damaged, encrypted and hostile ones, and ones that are not of their",
              "format at all.", "",
              f"LibreOffice, on {base.SAMPLE} files of each format drawn at random, a process for each file:", "",
              "| Format | Converted to | Converted | Failed | Over 60 s | Median time a file |", "|---|---|---|---|---|---|"]
    for fmt in base.LO_TARGET:
        v = c["libreoffice " + fmt]
        lines.append(f"| `.{fmt}` | {v['converted to']} | {v.get('ok', 0)} | {v.get('failed', 0)} | {v.get('timeout', 0)} | {v['median seconds a file']} s |")
    lines.append("")
    with open(os.path.join(HERE, "comparison.md"), "w", encoding="utf-8") as f:
        f.write("\n".join(lines))
    print("\n".join(lines))


if __name__ == "__main__":
    if "--write" not in sys.argv:
        measure(only_large="--large" in sys.argv)
    write()
