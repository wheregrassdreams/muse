#!/usr/bin/env python3
"""Merge same-package Go files into one file.

Usage: merge-go-files.py OUT.go IN1.go IN2.go ...

The script keeps one package clause, unions the import specs, and concatenates
the bodies in argument order. It is deliberately syntactic: it does not type
check or rewrite declarations. Run gofmt and the compiler afterwards.
"""
import re
import sys


def split(path):
    src = open(path).read()
    package = re.search(r'(?m)^package\s+(\w+)\s*(?://.*)?$', src)
    if not package:
        raise SystemExit(f"{path}: no package clause")
    pkg = package.group(1)
    body = src[:package.start()] + src[package.end():]
    imports = []
    # parenthesized import block
    m = re.search(r'(?ms)^import\s*\(\n(.*?)\n\)\s*', body)
    if m:
        for line in m.group(1).splitlines():
            line = line.strip()
            if line and not line.startswith("//"):
                imports.append(line)
        body = body[:m.start()] + body[m.end():]
    else:
        m = re.search(r'(?ms)^import\s+(.+?)\s*$', body)
        if m:
            imports.append(m.group(1).strip())
            body = body[:m.start()] + body[m.end():]
    return pkg, imports, body.strip("\n")


def import_key(spec):
    m = re.search(r'"([^"]+)"', spec)
    return m.group(1) if m else spec


def main():
    if len(sys.argv) < 3:
        raise SystemExit(__doc__)
    out, inputs = sys.argv[1], sys.argv[2:]
    pkg = None
    specs = {}
    bodies = []
    for path in inputs:
        p, imports, body = split(path)
        if pkg is None:
            pkg = p
        elif p != pkg:
            raise SystemExit(f"{path}: package {p} != {pkg}")
        for spec in imports:
            specs.setdefault(import_key(spec), spec)
        if body:
            bodies.append(body)
    ordered = [specs[k] for k in sorted(specs)]
    parts = [f"package {pkg}", ""]
    if ordered:
        parts.append("import (")
        parts.extend("\t" + s for s in ordered)
        parts.append(")")
        parts.append("")
    parts.append("\n\n".join(bodies))
    open(out, "w").write("\n".join(parts).rstrip() + "\n")
    print(f"merged {len(inputs)} files -> {out}")


if __name__ == "__main__":
    main()
