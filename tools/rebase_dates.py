#!/usr/bin/env python3
"""Rebase the dvdrental dump onto the store clock.

The PostgreSQL dump in data/ runs 2005-05-24 .. 2006-02-14, and its payments were shifted to 2007 by the
PG port. This tool rewrites the dump so its history ends on 2026-12-08:

  * every timestamp (rental_date, return_date, payment_date, create_date, last_update) moves by
    +1086 weeks (7,602 days), which keeps weekdays;
  * a shifted stamp later than the end of the history (the 2013 port stamps on actor, customer and film,
    staff's 2006-05 stamp) is clamped to END, so no row is updated in the future;
  * payment_date becomes its rental's (shifted) rental_date plus the payment's original time of day, so
    finance and operations agree and payment_date >= rental_date;
  * the columns the contract adds to the dump get their default (inventory.retired = f).

It is deterministic and idempotent: the pristine dump is kept in data-original/ (outside data/, so it is
not loaded) and data/ is always rebuilt from it. data/.rebased marks a rebased directory; without
data-original/ a marked data/ is refused. Every file keeps its COPY trailer (a \\. line, blank lines).

Usage: rebase_dates.py [--project dvdrental]
"""

import argparse
import datetime as dt
import hashlib
import os
import re
import shutil
import sys

SHIFT = dt.timedelta(days=7602)  # 1086 weeks
END = dt.datetime(2026, 12, 9, 0, 0, 0)  # the day after the last rental: no stamp is later
MARKER = ".rebased"
DUMP = [
    "actor", "address", "category", "city", "country", "customer", "film", "film_actor", "film_category",
    "inventory", "language", "payment", "rental", "staff", "store",
]
STAMPS = {"last_update", "rental_date", "return_date", "payment_date", "create_date"}
# columns the contract adds to the dump (Section 7), with the value every original row gets
ADDED = {"inventory": [("retired", "f")]}
STAMP_RE = re.compile(r"^(\d{4})-(\d{2})-(\d{2})(?: (\d{2}):(\d{2}):(\d{2})(\.\d+)?)?$")


def read_dump(path):
    """Header, rows (lists of fields) and the trailer lines of a COPY dump."""
    with open(path, encoding="utf-8", newline="") as f:
        lines = f.read().split("\n")
    header = lines[0].split("\t")
    rows, i = [], 1
    while i < len(lines) and lines[i] != "\\.":
        if lines[i] != "":
            rows.append(lines[i].split("\t"))
        i += 1
    if i == len(lines):
        raise SystemExit(f"{path}: no \\. trailer")
    return header, rows, lines[i:]


def write_dump(path, header, rows, trailer):
    with open(path, "w", encoding="utf-8", newline="") as f:
        f.write("\t".join(header) + "\n")
        for r in rows:
            f.write("\t".join(r) + "\n")
        f.write("\n".join(trailer))


def parse(value):
    m = STAMP_RE.match(value)
    if not m:
        raise ValueError(f"not a timestamp: {value!r}")
    y, mo, d, h, mi, s, frac = m.groups()
    if h is None:
        return dt.datetime(int(y), int(mo), int(d)), None, ""
    return dt.datetime(int(y), int(mo), int(d), int(h), int(mi), int(s)), True, frac or ""


def fmt(t, timed, frac):
    if timed is None:
        return t.strftime("%Y-%m-%d")
    return t.strftime("%Y-%m-%d %H:%M:%S") + frac


def shift(value):
    if value == "\\N":
        return value
    t, timed, frac = parse(value)
    t = t + SHIFT
    if t > END:
        t, frac = END, ""
    return fmt(t, timed, frac)


def digest(directory):
    h = hashlib.sha256()
    for name in DUMP:
        with open(os.path.join(directory, name + ".tsv"), "rb") as f:
            h.update(f.read())
    return h.hexdigest()


def main():
    ap = argparse.ArgumentParser()
    here = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    ap.add_argument("--project", default=here)
    args = ap.parse_args()
    data = os.path.join(args.project, "data")
    original = os.path.join(args.project, "data-original")

    if not os.path.isdir(original):
        if os.path.exists(os.path.join(data, MARKER)):
            raise SystemExit(f"{data} is rebased and {original} is missing; restore the pristine dump first")
        os.makedirs(original)
        for name in DUMP + ["toc"]:
            shutil.copy2(os.path.join(data, name + ".tsv"), os.path.join(original, name + ".tsv"))
        print(f"kept the pristine dump in {original}")

    # rentals first: payments take their day from them
    tables = {name: read_dump(os.path.join(original, name + ".tsv")) for name in DUMP}
    header, rentals, _ = tables["rental"]
    rid, rdate = header.index("rental_id"), header.index("rental_date")
    rented = {r[rid]: parse(r[rdate])[0] + SHIFT for r in rentals}

    for name in DUMP:
        header, rows, trailer = tables[name]
        cols = [i for i, c in enumerate(header) if c in STAMPS]
        if name == "payment":
            pay_rental, pay_date = header.index("rental_id"), header.index("payment_date")
        out = []
        for r in rows:
            r = list(r)
            for i in cols:
                if name == "payment" and i == pay_date:
                    t, _, frac = parse(r[i])
                    day = rented[r[pay_rental]]
                    paid = day + dt.timedelta(hours=t.hour, minutes=t.minute, seconds=t.second)
                    r[i] = fmt(paid, True, frac)
                else:
                    r[i] = shift(r[i])
            out.append(r)
        for column, value in ADDED.get(name, []):
            if column not in header:
                header = header + [column]
                out = [r + [value] for r in out]
        write_dump(os.path.join(data, name + ".tsv"), header, out, trailer)

    with open(os.path.join(data, MARKER), "w") as f:
        f.write(f"shift_days={SHIFT.days}\nend={END.isoformat()}\nsource_sha256={digest(original)}\n")
    print(f"rebased {len(DUMP)} tables by {SHIFT.days} days into {data}")


if __name__ == "__main__":
    sys.exit(main())
