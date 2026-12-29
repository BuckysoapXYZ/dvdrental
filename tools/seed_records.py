#!/usr/bin/env python3
"""Seed the rental company's own records from the rebased dump.

Writes data/watchlist.tsv, film_review.tsv, hold.tsv, fee_adjustment.tsv and store_policy.tsv. It is
deterministic (no randomness: every choice is a hash of ids) and reads only data/, so run it after
tools/rebase_dates.py; re-running rewrites the same files.

  * film_review: about 1,500 reviews of films the customer returned. Stars follow the customer's
    repeat-category affinity: the share of their rentals in the film's category, against the 1/16 a
    customer without a favourite would have, nudged by a hash so ratings are not all alike.
  * watchlist: films from each of the first 40 customers' favourite category they have not rented.
  * hold: a dozen holds on films with copies out at the store (every copy out first), in each status.
  * fee_adjustment: waivers (negative) on late returns and one goodwill credit.
  * store_policy: the Sakila rules per store ($1/day late fee, lost after twice the rental period,
    $20 balance, 5 open rentals).
"""

import collections
import datetime as dt
import hashlib
import os
import sys

HERE = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
DATA = os.path.join(HERE, "data")
END = dt.datetime(2026, 12, 8, 23, 0, 0)
FMT = "%Y-%m-%d %H:%M:%S"


def load(name):
    with open(os.path.join(DATA, name + ".tsv"), encoding="utf-8", newline="") as f:
        lines = f.read().split("\n")
    header = lines[0].split("\t")
    end = lines.index("\\.") if "\\." in lines else len(lines)
    return [dict(zip(header, l.split("\t"))) for l in lines[1:end] if l]


def write(name, header, rows):
    with open(os.path.join(DATA, name + ".tsv"), "w", encoding="utf-8", newline="") as f:
        f.write("\t".join(header) + "\n")
        for r in rows:
            f.write("\t".join(str(v) for v in r) + "\n")
        f.write("\\.\n\n\n")
    print(f"{name}: {len(rows)} rows")


def h(*parts):
    """A stable integer from ids."""
    return int(hashlib.sha256("/".join(map(str, parts)).encode()).hexdigest()[:8], 16)


def stamp(v):
    return dt.datetime.strptime(v[:19], FMT)


def main():
    if not os.path.exists(os.path.join(DATA, ".rebased")):
        raise SystemExit("data/ is not rebased: run tools/rebase_dates.py first")
    films = {r["film_id"]: r for r in load("film")}
    copy = {r["inventory_id"]: r for r in load("inventory")}
    film_cat = {r["film_id"]: r["category_id"] for r in load("film_category")}
    rentals = load("rental")

    by_cust = collections.defaultdict(list)
    for r in rentals:
        by_cust[r["customer_id"]].append(r)
    cat_share = {}
    for c, rs in by_cust.items():
        n = collections.Counter(film_cat[copy[r["inventory_id"]]["film_id"]] for r in rs)
        cat_share[c] = {k: v / len(rs) for k, v in n.items()}

    # film_review
    reviews, seen = [], set()
    texts = {
        1: "Not for me. I gave up halfway.",
        2: "A few good moments, but it dragged.",
        3: "Solid rental for a quiet evening.",
        4: "Really enjoyed it; would rent again.",
        5: "An instant favourite. Everyone should see this.",
    }
    for r in sorted(rentals, key=lambda r: int(r["rental_id"])):
        if r["return_date"] == "\\N" or h("review", r["rental_id"]) % 100 >= 10:
            continue
        film = copy[r["inventory_id"]]["film_id"]
        key = (r["customer_id"], film)
        if key in seen:
            continue
        seen.add(key)
        share = cat_share[r["customer_id"]][film_cat[film]]
        affinity = share * 16  # 1.0 = no favourite
        nudge = h("stars", *key) % 3 - 1  # -1, 0, +1
        stars = max(1, min(5, round(1.5 + 1.2 * affinity) + nudge))
        written = min(stamp(r["return_date"]) + dt.timedelta(hours=6 + h("at", *key) % 40), END)
        reviews.append([len(reviews) + 1, r["customer_id"], film, stars, texts[stars], written.strftime(FMT), written.strftime(FMT)])
    write("film_review", ["film_review_id", "customer_id", "film_id", "stars", "body", "created_at", "last_update"], reviews)

    # watchlist
    rented = {c: {copy[r["inventory_id"]]["film_id"] for r in rs} for c, rs in by_cust.items()}
    stocked = {r["film_id"] for r in copy.values()}
    watch = []
    for c in map(str, range(1, 41)):
        fav = max(cat_share[c], key=lambda k: (cat_share[c][k], k))
        options = sorted((f for f in films if film_cat[f] == fav and f not in rented[c] and f in stocked),
                         key=lambda f: h("watch", c, f))
        for i, f in enumerate(options[:3]):
            added = END - dt.timedelta(days=h("added", c, f) % 60, hours=h("hour", c, f) % 12)
            active = "f" if i == 2 and int(c) % 4 == 0 else "t"
            watch.append([len(watch) + 1, c, f, added.strftime(FMT), active, added.strftime(FMT)])
    write("watchlist", ["watchlist_id", "customer_id", "film_id", "added_at", "active", "last_update"], watch)

    # hold: films with copies out at a store, the ones with every copy out first
    copies = collections.defaultdict(set)
    for i, r in copy.items():
        copies[(r["film_id"], r["store_id"])].add(i)
    out = {r["inventory_id"] for r in rentals if r["return_date"] == "\\N"}
    all_out = sorted((k for k, ids in copies.items() if ids & out),
                     key=lambda k: (not copies[k] <= out, h("pick", *k)))
    holds = []
    statuses = ["waiting", "waiting", "waiting", "ready", "collected", "cancelled"]
    customers = {r["customer_id"]: r for r in load("customer")}
    for (film, store) in all_out[:12]:
        candidates = sorted((c for c, r in customers.items() if r["store_id"] == store and film not in rented.get(c, ())),
                            key=lambda c: h("hold", film, c))
        status = statuses[len(holds) % len(statuses)]
        placed = END - dt.timedelta(days=h("placed", film) % 5, hours=h("ph", film) % 9)
        holds.append([len(holds) + 1, candidates[0], film, store, status, placed.strftime(FMT), placed.strftime(FMT)])
    write("hold", ["hold_id", "customer_id", "film_id", "store_id", "status", "placed_at", "last_update"], holds)

    # fee_adjustment: waive part of the late fee on a few late returns
    late = []
    for r in rentals:
        if r["return_date"] == "\\N":
            continue
        f = films[copy[r["inventory_id"]]["film_id"]]
        days = (stamp(r["return_date"]) - stamp(r["rental_date"])).days - int(f["rental_duration"])
        if days >= 2:
            late.append((h("waive", r["rental_id"]), r, days))
    fees = []
    for _, r, days in sorted(late)[:8]:
        when = min(stamp(r["return_date"]) + dt.timedelta(minutes=10), END)
        fees.append([len(fees) + 1, r["rental_id"], r["staff_id"], f"{-float(days):.2f}", f"waived {days} late days: first offence",
                     when.strftime(FMT), when.strftime(FMT)])
    goodwill = rentals[-1]
    fees.append([len(fees) + 1, goodwill["rental_id"], goodwill["staff_id"], "-2.99", "goodwill: scratched disc",
                 stamp(goodwill["rental_date"]).strftime(FMT), stamp(goodwill["rental_date"]).strftime(FMT)])
    write("fee_adjustment", ["fee_adjustment_id", "rental_id", "staff_id", "amount", "reason", "created_at", "last_update"], fees)

    policy_at = "2026-03-01 09:00:00"
    write("store_policy", ["store_policy_id", "store_id", "late_fee_per_day", "lost_after_extra_days", "max_balance", "max_open_rentals", "last_update"],
          [[1, 1, "1.00", 0, "20.00", 5, policy_at], [2, 2, "1.00", 0, "20.00", 5, policy_at]])


if __name__ == "__main__":
    sys.exit(main())
