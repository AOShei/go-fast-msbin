# Comparison

go-fast-msbin beside the tools of the baseline ([`baseline.md`](baseline.md)), all measured on 2026-12-05
on one machine (a Ryzen 9 9900X, 24 threads). Written by `bench/compare.py` from
`bench/comparison.json`; the method is in the script.

## The large files

| File | Tool | Time | Peak memory |
|---|---|---|---|
| `large.doc` | go-fast-msbin, text | 0.08 s | 81 MB |
| `large.doc` | libreoffice, to txt:Text | 7.88 s | 813 MB |
| `large.ppt` | go-fast-msbin, text | 0.02 s | 58 MB |
| `large.ppt` | libreoffice, to pptx | 6.92 s | 1,025 MB |
| `large.xls` | go-fast-msbin, text | 0.10 s | 170 MB |
| `large.xls` | calamine | 0.22 s | 214 MB |
| `large.xls` | xlrd | 1.07 s | 161 MB |
| `large.xls` | libreoffice, to csv | 2.98 s | 815 MB |

Each run is a process of its own, the time that of the whole process from start to exit, the best
of three for the Python tools and go-fast-msbin. LibreOffice's memory is that of its largest process.

## The corpus

2,528 files: 907 `.doc`, 510 `.ppt`, 1,111 `.xls`.

| Tool | Files | Read | Failed | Time |
|---|---|---|---|---|
| xlrd | 1,111 `.xls` | 1,058 | 53 | 11.3 s, the files read, in one process |
| calamine | 1,111 `.xls` | 1,064 | 47 | 2.8 s, the files read, in one process |
| go-fast-msbin | 1,111 `.xls` | 1,076 | 35 | 1.4 s, all files, the whole process |
| go-fast-msbin | 907 `.doc` | 868 | 39 | 0.4 s, all files, the whole process |
| go-fast-msbin | 510 `.ppt` | 483 | 27 | 0.7 s, all files, the whole process |

A file counts as failed when the tool raises an error, or the command reports one, whatever the
reason: among the files are damaged, encrypted and hostile ones, and ones that are not of their
format at all.

LibreOffice, on 40 files of each format drawn at random, a process for each file:

| Format | Converted to | Converted | Failed | Over 60 s | Median time a file |
|---|---|---|---|---|---|
| `.doc` | txt:Text | 40 | 0 | 0 | 2.12 s |
| `.xls` | csv | 38 | 2 | 0 | 2.06 s |
| `.ppt` | pptx | 39 | 1 | 0 | 2.18 s |
