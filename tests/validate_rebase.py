#!/usr/bin/env python3
"""Validate tools/rebase_dates.py.

Checks data/ against data-original/: every COPY trailer is intact, row counts and the Section 2 oracles
(sums and counts) are unchanged, weekdays are preserved, payment_date >= rental_date, and the history now
runs 2026-03-17 .. 2026-12-08 with 183 open rentals.
"""

import collections
import datetime as dt
import os
import sys

HERE = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
DATA = os.path.join(HERE, "data")
ORIGINAL = os.path.join(HERE, "data-original")
TABLES = [
    "actor", "address", "category", "city", "country", "customer", "film", "film_actor", "film_category",
    "inventory", "language", "payment", "rental", "staff", "store",
]


def load(directory, name):
    with open(os.path.join(directory, name + ".tsv"), encoding="utf-8", newline="") as f:
        text = f.read()
    lines = text.split("\n")
    header = lines[0].split("\t")
    end = lines.index("\\.")
    assert lines[end:] == ["\\.", "", "", ""] or lines[end:] == ["\\.", "", ""], \
        f"{directory}/{name}.tsv: trailer is {lines[end:]!r}"
    return [dict(zip(header, l.split("\t"))) for l in lines[1:end] if l]


def stamp(v):
    return dt.datetime.strptime(v[:19], "%Y-%m-%d %H:%M:%S")


def oracles(d):
    """The Section 2 oracles, computed from the TSVs of directory d."""
    t = {n: load(d, n) for n in TABLES}
    copy = {r["inventory_id"]: r for r in t["inventory"]}
    rental = {r["rental_id"]: r for r in t["rental"]}
    film_cat = {r["film_id"]: r["category_id"] for r in t["film_category"]}
    cat = {r["category_id"]: r["name"] for r in t["category"]}
    film = {r["film_id"]: r["title"] for r in t["film"]}
    cust = {r["customer_id"]: f'{r["first_name"]} {r["last_name"]}' for r in t["customer"]}
    actor = {r["actor_id"]: f'{r["first_name"]} {r["last_name"]}' for r in t["actor"]}

    by_store, by_staff, by_cat, by_cust = (collections.Counter() for _ in range(4))
    total = 0.0
    for p in t["payment"]:
        a = float(p["amount"])
        total += a
        inv = copy[rental[p["rental_id"]]["inventory_id"]]
        by_store[inv["store_id"]] += a
        by_staff[p["staff_id"]] += a
        by_cat[cat[film_cat[inv["film_id"]]]] += a
        by_cust[cust[p["customer_id"]]] += a
    # by id: two actors are both called Susan Davis
    films_per_actor = [(actor[k], n) for k, n in collections.Counter(r["actor_id"] for r in t["film_actor"]).most_common(2)]
    rented = collections.Counter(film[copy[r["inventory_id"]]["film_id"]] for r in t["rental"])
    r2 = lambda c: [(k, round(v, 2)) for k, v in c.most_common(3)]
    return {
        "rows": {n: len(t[n]) for n in TABLES},
        "total": (round(total, 2), len(t["payment"])),
        "store": sorted((k, round(v, 2)) for k, v in by_store.items()),
        "staff": sorted((k, round(v, 2)) for k, v in by_staff.items()),
        "actor": films_per_actor,
        "category": r2(by_cat),
        "customer": r2(by_cust)[:2],
        "rented": rented.most_common(3),
        "open": sum(1 for r in t["rental"] if r["return_date"] == "\\N"),
    }


def main():
    assert os.path.isdir(ORIGINAL), "data-original/ is missing: run tools/rebase_dates.py"
    assert os.path.exists(os.path.join(DATA, ".rebased")), "data/ is not rebased"
    before, after = oracles(ORIGINAL), oracles(DATA)
    assert before == after, f"oracles changed:\n{before}\n{after}"

    o = after
    assert o["total"] == (61312.04, 14596), o["total"]
    assert o["store"] == [("1", 30628.91), ("2", 30683.13)], o["store"]
    assert o["staff"] == [("1", 30252.12), ("2", 31059.92)], o["staff"]
    assert o["actor"] == [("Gina Degeneres", 42), ("Walter Torn", 41)], o["actor"]
    assert o["category"] == [("Sports", 4892.19), ("Sci-Fi", 4336.01), ("Animation", 4245.31)], o["category"]
    assert o["customer"] == [("Eleanor Hunt", 211.55), ("Karl Seal", 208.58)], o["customer"]
    assert o["rented"] == [("Bucket Brotherhood", 34), ("Rocketeer Mother", 33), ("Grit Clockwork", 32)], o["rented"]
    assert o["open"] == 183, o["open"]

    old = {r["rental_id"]: r for r in load(ORIGINAL, "rental")}
    new = {r["rental_id"]: r for r in load(DATA, "rental")}
    dates = []
    for k, r in new.items():
        a, b = stamp(old[k]["rental_date"]), stamp(r["rental_date"])
        assert a.weekday() == b.weekday() and b - a == dt.timedelta(days=7602), (k, a, b)
        dates.append(b)
        if r["return_date"] != "\\N":
            assert stamp(r["return_date"]) - stamp(old[k]["return_date"]) == dt.timedelta(days=7602), k
    assert min(dates).date() == dt.date(2026, 3, 17) and max(dates).date() == dt.date(2026, 12, 8), (min(dates), max(dates))

    for p in load(DATA, "payment"):
        assert stamp(p["payment_date"]) >= stamp(new[p["rental_id"]]["rental_date"]), p

    limit = dt.datetime(2026, 12, 9)
    for n in TABLES:
        for r in load(DATA, n):
            for c in ("last_update", "rental_date", "return_date", "payment_date"):
                if c in r and r[c] != "\\N":
                    assert stamp(r[c]) <= limit + dt.timedelta(days=1), (n, c, r[c])

    print(f"Validated the rebase: {sum(o['rows'].values())} rows in {len(TABLES)} tables, oracles unchanged "
          f"(${o['total'][0]:,.2f}), weekdays kept, history {min(dates).date()} .. {max(dates).date()}, "
          f"{o['open']} open rentals.")


if __name__ == "__main__":
    sys.exit(main())
