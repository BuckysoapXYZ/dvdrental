#!/usr/bin/env python3
"""Validate the deployed dvdrental app.

Run against a fresh deploy (the build resets the DB from the TSVs):

    python3 dvdrental/tests/validate_dvdrental.py [phase ...]

DVD_BASE_URL defaults to http://localhost. Without arguments every phase that exists runs, in order.
Tests that write data undo what they wrote, or run last.
"""

import html
import json
import os
import re
import sys
from urllib.error import HTTPError
from urllib.request import Request, urlopen

BASE_URL = os.environ.get("DVD_BASE_URL", "http://localhost").rstrip("/")


def get(path, timeout=120):
    with urlopen(f"{BASE_URL}{path}", timeout=timeout) as response:
        assert response.status == 200, f"{path}: expected HTTP 200, got {response.status}"
        return response.read().decode("utf-8")


def get_json(path):
    return json.loads(get(path))


class Row(dict):
    """API rows omit zero, false and empty fields, so a missing key reads as its zero value."""

    def __missing__(self, key):
        return 0


def rows(kind, page_size=1000):
    items, offset = [], 0
    while True:
        payload = get_json(f"/api/type/{kind}?limit={page_size}&offset={offset}")
        assert isinstance(payload.get("items"), list), f"{kind} API did not return an items list"
        items.extend(Row(item) for item in payload["items"])
        if len(payload["items"]) < page_size:
            return items
        offset += page_size


def mutate(entity, action, payload, expected=(200,)):
    """POST /api/mutation; answers (status, body). The keys are <type snake>.<action>."""
    body = json.dumps({"entity": entity, "action": action, "payload": payload}).encode()
    request = Request(f"{BASE_URL}/api/mutation", data=body, headers={"Content-Type": "application/json"}, method="POST")
    try:
        with urlopen(request, timeout=60) as response:
            status, text = response.status, response.read().decode()
    except HTTPError as err:
        status, text = err.code, err.read().decode()
    assert status in expected, f"{entity}.{action} {payload}: HTTP {status}, expected {expected}: {text}"
    return status, text


def facts(page):
    """data-fact="key">value< pairs of a page."""
    return {k: html.unescape(v.strip()) for k, v in re.findall(r'data-fact="([^"]+)"[^>]*>([^<]*)<', page)}


def board(page, name):
    """The (label, value) rows of a data-board table."""
    cells = re.findall(r'<tr data-board="' + re.escape(name) + r'"><td>([^<]*)</td><td class="text-end">([^<]*)</td></tr>', page)
    return [(html.unescape(a), html.unescape(b)) for a, b in cells]


def phase1():
    """Data and contract foundation: warm-up, row counts, the Section 2 oracles and the rules."""
    warm = urlopen(f"{BASE_URL}/api/warm", timeout=600)
    assert warm.status == 200, f"/api/warm answered {warm.status}"

    counts = {"film": 1000, "inventory": 4581, "rental": 16044, "payment": 14596, "customer": 599,
              "film_review": 1621, "watchlist": 120, "hold": 12, "fee_adjustment": 9, "store_policy": 2}
    for kind, n in counts.items():
        got = len(rows(kind))
        assert got == n, f"/api/type/{kind}: {got} rows, expected {n}"
    copies = rows("inventory")
    assert not any(c["retired"] for c in copies), "a seeded copy is retired"

    page = get("/dvd/admin")
    f = facts(page)
    expected = {
        "copies": "4581",
        "open_rentals": "183",
        "in_stock": str(4581 - 183),
        "revenue": "$61312.04",
        "payments": "14596",
        "unpaid": "1452",
        "reviews": "1621",
    }
    for key, value in expected.items():
        assert f.get(key) == value, f"/dvd/admin fact {key} = {f.get(key)!r}, expected {value!r}"
    assert int(f["overdue"]) > 0, f"no overdue rentals: {f}"
    assert 0 < int(f["lost"]) <= int(f["overdue"]), f"lost rentals: {f}"
    assert f["rewards_month"] == "202606", f"rewards month (the last complete month with payments): {f}"
    assert f["customers_active"] == "584", f"active customers: {f}"
    assert int(f["rewards"]) > 0, f"rewards report is empty: {f}"

    assert board(page, "stores") == [("Store 1 (Mike Hillyer)", "$30628.91"), ("Store 2 (Jon Stephens)", "$30683.13")], board(page, "stores")
    assert board(page, "staff") == [("Mike Hillyer", "$30252.12"), ("Jon Stephens", "$31059.92")], board(page, "staff")
    assert board(page, "categories") == [("Sports", "$4892.19"), ("Sci-Fi", "$4336.01"), ("Animation", "$4245.31")], board(page, "categories")
    assert board(page, "actors") == [("Gina Degeneres", "42 films"), ("Walter Torn", "41 films")], board(page, "actors")
    assert board(page, "customers") == [("Eleanor Hunt", "$211.55"), ("Karl Seal", "$208.58")], board(page, "customers")
    rented = board(page, "rented")  # third place is a tie at 32: Grit Clockwork and Forward Temple
    assert rented[:2] == [("Bucket Brotherhood", "34 rentals"), ("Rocketeer Mother", "33 rentals")], rented
    assert rented[2] in [("Grit Clockwork", "32 rentals"), ("Forward Temple", "32 rentals")], rented
    print(f"Phase 1: counts, oracles and rules hold ({f['open_rentals']} open, {f['in_stock']} on the shelf, "
          f"{f['overdue']} overdue, {f['lost']} lost, revenue {f['revenue']}).")


def is_open(rental):
    """A rental is open while its return date is empty: the API answers NULL as absent or as the zero time."""
    return not rental["return_date"] or str(rental["return_date"]).startswith("0001-01-01")


def stock(film_id):
    """film_in_stock per store from the API rows: copies of the film not retired and without an open rental."""
    copies = [c for c in rows("inventory") if c["film_id"] == film_id]
    out = {r["inventory_id"] for r in rows("rental") if is_open(r)}
    shelf = {1: 0, 2: 0}
    for c in copies:
        if not c["retired"] and c["inventory_id"] not in out:
            shelf[c["store_id"]] += 1
    return shelf


SHELVES = ["continue", "because", "genres", "top10", "new", "gems", "starring"]


def phase2():
    """The customer app: profiles, shelves, availability, search and paging, and the customer's moves."""
    who = get("/dvd/who")
    profiles = list(dict.fromkeys(int(x) for x in re.findall(r'data-profile="(\d+)"', who)))
    assert len(profiles) == 12, f"/dvd/who shows {len(profiles)} demo profiles: {profiles}"
    assert "no sign-in" in who, "the demo profiles are not labelled as such"
    found = get("/dvd/who?q=hunt")
    assert re.search(r'data-match="\d+"', found), "searching customers for 'hunt' found nobody"

    for c in profiles:
        page = get(f"/dvd/browse?customer_id={c}")
        shelves = re.findall(r'data-shelf="([^"]+)">(.*?)</div>\s*</section>', page, re.S)
        keys = [k for k, _ in shelves]
        for k in SHELVES:
            assert k in keys, f"customer {c}: shelf {k} missing (have {keys})"
        assert sum(1 for k in keys if k.startswith("cat-")) == 16, f"customer {c}: {keys}"
        for k, body in shelves:
            assert 'data-film="' in body, f"customer {c}: shelf {k} is empty"
    print(f"Phase 2: every shelf is non-empty for the {len(profiles)} demo profiles.")

    for film in (1, 2, 189, 333, 1000):
        page = get(f"/dvd/film/{film}?customer_id={profiles[0]}")
        shown = {int(s): int(n) for s, n in re.findall(r'data-avail="(\d+)" data-on-shelf="\s*(\d+)\s*"', page)}
        assert shown == stock(film), f"film {film}: availability {shown}, film_in_stock {stock(film)}"
    print("Phase 2: film availability matches film_in_stock.")

    alien = get(f"/dvd/search?q=alien&customer_id={profiles[0]}")
    titles = [t for t in re.findall(r'class="poster" data-film="\d+"[^>]*aria-label="([^"(]+) \(', alien)]
    expected = sorted(f["title"] for f in rows("film") if "alien" in f["title"].lower())
    assert expected and all(t.strip() in [x.strip() for x in titles] for t in expected), f"alien: {titles}, expected {expected}"
    p1 = re.findall(r'class="poster" data-film="(\d+)"', get("/dvd/search?q=drama&page_num=1"))
    p2 = re.findall(r'class="poster" data-film="(\d+)"', get("/dvd/search?q=drama&page_num=2"))
    assert len(p1) == 24 and p2 and set(p1).isdisjoint(p2), f"drama pages: {len(p1)} and {len(p2)} films"
    assert re.findall(r'class="poster"', get("/dvd/search?q=")) == [], "an empty query matched films"
    print(f"Phase 2: search finds {expected} for 'alien', and page 2 of 'drama' differs from page 1.")

    # moves (each test undoes its write)
    c = profiles[0]
    listed = {w["film_id"] for w in rows("watchlist") if w["customer_id"] == c and w["active"]}
    film = next(f for f in range(1, 1001) if f not in listed)
    mutate("watchlist", "watch", {"FilmID": film, "CustomerID": c})
    status, text = mutate("watchlist", "watch", {"FilmID": film, "CustomerID": c}, expected=(409,))
    assert "already on your list" in text, text
    entry = max(w["watchlist_id"] for w in rows("watchlist") if w["customer_id"] == c and w["film_id"] == film and w["active"])
    mutate("watchlist", "unwatch", {"FilmID": film, "CustomerID": c, "watchlist_id": entry})
    mutate("watchlist", "unwatch", {"FilmID": film, "CustomerID": c, "watchlist_id": entry}, expected=(409,))
    print("Phase 2: a duplicate watchlist entry is refused with 409; removing it twice is refused too.")

    rentals = rows("rental")
    copy_film = {i["inventory_id"]: i["film_id"] for i in rows("inventory")}
    rented = {copy_film[r["inventory_id"]] for r in rentals if r["customer_id"] == c}
    unrented = next(f for f in range(1, 1001) if f not in rented)
    status, text = mutate("film_review", "review", {"FilmID": unrented, "CustomerID": c, "stars": "4", "body": "x"}, expected=(403, 409))
    assert "before reviewing" in text, text
    mutate("film_review", "review", {"FilmID": next(iter(rented)), "CustomerID": c, "stars": "9", "body": "x"}, expected=(400,))
    print("Phase 2: a review without a prior rental is refused (403); 9 stars is refused (400).")

    hold = next(h for h in rows("hold") if h["status"] == "waiting")
    cust_store = {x["customer_id"]: x["store_id"] for x in rows("customer")}
    status, text = mutate("hold", "hold", {"FilmID": hold["film_id"], "CustomerID": hold["customer_id"], "store_id": str(cust_store[hold["customer_id"]])}, expected=(409,))
    shelf = stock(1)
    store = next(s for s in (1, 2) if shelf[s] > 0)
    someone = next(x["customer_id"] for x in rows("customer") if x["store_id"] == store)
    status, text = mutate("hold", "hold", {"FilmID": 1, "CustomerID": someone, "store_id": str(store)}, expected=(409,))
    assert "on the shelf" in text, text
    print("Phase 2: a hold on a film that is on the shelf, or a second hold, is refused (409).")


def counter_state(store, customer, query=""):
    """(balance, open rentals, lost?) of a customer as the counter shows them."""
    page = get(f"/dvd/counter/{store}/customer/{customer}{query}")
    balance = float(re.search(r'data-balance="([-0-9.e+]+)"', page).group(1))
    open_now = int(re.search(r'data-open="(\d+)"', page).group(1))
    return balance, open_now, 'class="st st-lost"' in page, page


def phase3():
    """Counter and store: the scripted checkout, return and payment flow, and the refusals. It writes a rental, a
    payment and a hold status; run it last or redeploy before phase 1 again."""
    store, clerk, other_clerk = 1, 1, 2
    page = get(f"/dvd/counter?store_id={store}")
    for key in ("out_today", "in_today", "cash_today", "open", "overdue"):
        assert f'data-fact="{key}"' in page, f"counter fact {key} missing"
    assert re.search(r'data-serve="\d+"', page), "the counter's collect list is empty"
    found = get(f"/dvd/counter?store_id={store}&q=smith&page_num=1")
    assert re.search(r'data-serve="\d+"', found), "the counter found nobody for 'smith'"
    status, _ = 0, None
    try:
        get("/dvd/counter?store_id=9")
    except HTTPError as err:
        status = err.code
    assert status == 404, f"/dvd/counter?store_id=9 answered {status}"
    for s in (1, 2):
        sp = get(f"/dvd/store/{s}")
        for key in ("copies", "on_shelf", "out", "overdue", "lost", "holds", "revenue_7", "revenue_30", "late_rate"):
            assert f'data-kpi="{key}"' in sp, f"store {s}: KPI {key} missing"
        assert int(re.search(r'data-kpi="overdue">(\d+)<', sp).group(1)) > 0, f"store {s}: no overdue rentals"
    print("Phase 3: the counter, its customer search and both store pages render; a bad store is 404.")

    customers = [x for x in rows("customer") if x["store_id"] == store and x["active"]]
    customer = None
    for x in customers[:80]:
        balance, open_now, lost, _ = counter_state(store, x["customer_id"])
        if balance < 15 and open_now < 4 and not lost:
            customer = x["customer_id"]
            break
    assert customer, "no store-1 customer is free to rent"
    copies = rows("inventory")
    out = {r["inventory_id"] for r in rows("rental") if is_open(r)}
    copy = next(c for c in copies if c["store_id"] == store and not c["retired"] and c["inventory_id"] not in out)
    film, inv = copy["film_id"], copy["inventory_id"]
    before = stock(film)[store]

    mutate("rental", "check_out", {"InventoryID": inv, "CustomerID": customer, "StaffID": clerk})
    assert stock(film)[store] == before - 1, f"film {film}: in stock {stock(film)[store]}, expected {before - 1}"
    status, text = mutate("rental", "check_out", {"InventoryID": inv, "CustomerID": customer, "StaffID": clerk}, expected=(409,))
    assert "already out" in text, text
    far = next(c for c in copies if c["store_id"] != store and not c["retired"] and c["inventory_id"] not in out)
    status, text = mutate("rental", "check_out", {"InventoryID": far["inventory_id"], "CustomerID": customer, "StaffID": clerk}, expected=(409,))
    assert "not this counter" in text, text
    rental = max(r["rental_id"] for r in rows("rental") if r["inventory_id"] == inv and r["customer_id"] == customer)
    receipt = get(f"/dvd/counter/{store}/customer/{customer}?inventory_id={inv}")
    assert f'data-receipt="{rental}"' in receipt, "the checkout's receipt is not shown"
    print(f"Phase 3: copy {inv} checked out (film {film} on the shelf {before} -> {before - 1}); a second checkout "
          f"and another store's copy are refused (409); the receipt shows rental {rental}.")

    mutate("rental", "return", {"RentalID": rental})
    assert stock(film)[store] == before, f"film {film}: in stock {stock(film)[store]} after the return, expected {before}"
    status, text = mutate("rental", "return", {"RentalID": rental}, expected=(409,))
    assert "already returned" in text, text
    print("Phase 3: the return puts the copy back on the shelf; returning it again is refused (409).")

    balance, _, _, _ = counter_state(store, customer)
    assert balance > 0, f"customer {customer} owes nothing after a rental: {balance}"
    pay = round(min(1.0, balance), 2)
    mutate("payment", "take", {"CustomerID": customer, "StaffID": clerk, "RentalID": rental, "Amount": f"{pay:.2f}"})
    after, _, _, _ = counter_state(store, customer)
    assert abs((balance - pay) - after) < 0.005, f"balance {balance} - {pay} = {after}?"
    status, text = mutate("payment", "take", {"CustomerID": customer, "StaffID": clerk, "RentalID": rental, "Amount": f"{after + 5:.2f}"}, expected=(409,))
    assert "more than" in text, text
    mutate("payment", "take", {"CustomerID": customer, "StaffID": clerk, "RentalID": rental, "Amount": "0"}, expected=(400,))
    print(f"Phase 3: a payment of ${pay:.2f} drops the balance {balance:.2f} -> {after:.2f}; overpaying is refused "
          f"(409) and $0 too (400).")

    mutate("fee_adjustment", "waive", {"RentalID": rental, "StaffID": clerk, "Amount": "1.00", "Reason": " "}, expected=(400,))
    status, text = mutate("fee_adjustment", "waive", {"RentalID": rental, "StaffID": clerk, "Amount": "1.00", "Reason": "goodwill"}, expected=(409,))
    assert "late fee" in text, text
    status, text = mutate("payment", "charge_lost", {"CustomerID": customer, "StaffID": clerk, "RentalID": rental, "Amount": "1"}, expected=(409,))
    assert "not lost" in text, text
    print("Phase 3: a waiver without a reason (400) or above the late fee (409), and a lost charge on a returned "
          "rental (409), are refused.")

    holds = [h for h in rows("hold") if h["status"] == "waiting"]
    pulled = None
    for h in holds:
        if stock(h["film_id"])[h["store_id"]] > 0:
            mutate("hold", "fulfil", {"HoldID": h["hold_id"], "StoreID": h["store_id"]})
            mutate("hold", "fulfil", {"HoldID": h["hold_id"], "StoreID": h["store_id"]}, expected=(409,))
            pulled = h["hold_id"]
        else:
            mutate("hold", "fulfil", {"HoldID": h["hold_id"], "StoreID": h["store_id"]}, expected=(409,))
    print(f"Phase 3: holds are pulled only with a copy on the shelf (pulled {pulled}); pulling twice is refused.")


def catalog(film=0, store=1):
    page = get(f"/dvd/catalog?film_id={film}&store_id={store}&inventory_id=0")
    depth = {int(s): int(n) for s, n in re.findall(r'data-depth="(\d+)"><div class="v">(\d+) copies', page)}
    return facts(page), depth, page


def phase4():
    """Merchandising: the catalogue's figures, and the add, transfer and retire moves with their refusals. It
    writes inventory; run it last or redeploy before phase 1 again."""
    f, _, page = catalog()
    assert f["never_stocked"] == "42", f"never stocked: {f}"
    assert len(re.findall(r'data-unstocked="\d+"', page)) == 42, "the never-stocked list is not 42 titles"
    assert f["titles"] == "1000" and f["stocked"] == "958", f
    assert page.count('class="card h-100 dvd-chart') >= 8, "the catalogue charts are missing"
    assert "data-empty" not in page, "a catalogue chart is empty"
    share = float(f["pareto"].rstrip("%"))
    assert 20 < share < 100, f"Pareto share {share}"
    print(f"Phase 4: 42 titles never stocked, 958 stocked, the top 20% of titles earn {share}% of revenue; "
          f"{f['copies']} copies in circulation.")

    copies = rows("inventory")
    out = {r["inventory_id"] for r in rows("rental") if is_open(r)}
    gone = next(c for c in copies if c["inventory_id"] in out)
    status, text = mutate("inventory", "transfer", {"InventoryID": gone["inventory_id"], "StoreID": 3 - gone["store_id"], "FilmID": gone["film_id"]}, expected=(409,))
    assert "is out" in text, text
    status, text = mutate("inventory", "retire", {"InventoryID": gone["inventory_id"], "StoreID": gone["store_id"], "FilmID": gone["film_id"]}, expected=(409,))
    assert "is out" in text, text
    print(f"Phase 4: transferring or retiring copy {gone['inventory_id']}, which is out, is refused (409).")

    shelf = next(c for c in copies if c["inventory_id"] not in out and not c["retired"])
    film, store, inv = shelf["film_id"], shelf["store_id"], shelf["inventory_id"]
    before_f, before_depth, _ = catalog(film, store)
    before_stock = stock(film)
    mutate("inventory", "retire", {"InventoryID": inv, "StoreID": store, "FilmID": film})
    after_f, after_depth, _ = catalog(film, store)
    assert stock(film)[store] == before_stock[store] - 1, f"film {film}: stock {stock(film)} after retiring, was {before_stock}"
    assert after_depth[store] == before_depth[store] - 1, f"film {film}: depth {after_depth}, was {before_depth}"
    assert int(after_f["copies"]) == int(before_f["copies"]) - 1, (before_f["copies"], after_f["copies"])
    assert int(after_f["retired"]) == int(before_f["retired"]) + 1, (before_f["retired"], after_f["retired"])
    status, text = mutate("inventory", "retire", {"InventoryID": inv, "StoreID": store, "FilmID": film}, expected=(409,))
    assert "already retired" in text, text
    print(f"Phase 4: retiring copy {inv} takes it off the shelf ({before_stock[store]} -> {stock(film)[store]}) and out "
          f"of utilisation (copies {before_f['copies']} -> {after_f['copies']}); retiring it again is refused.")

    move = next(c for c in copies if c["inventory_id"] not in out and not c["retired"] and c["inventory_id"] != inv)
    film, home = move["film_id"], move["store_id"]
    before = stock(film)
    mutate("inventory", "transfer", {"InventoryID": move["inventory_id"], "StoreID": 3 - home, "FilmID": film})
    after = stock(film)
    assert after[home] == before[home] - 1 and after[3 - home] == before[3 - home] + 1, (before, after)
    mutate("inventory", "transfer", {"InventoryID": move["inventory_id"], "StoreID": 3 - home, "FilmID": film}, expected=(409,))
    mutate("inventory", "add_copy", {"FilmID": film, "StoreID": home, "InventoryID": 0})
    assert stock(film)[home] == before[home], (before, stock(film))
    mutate("inventory", "add_copy", {"FilmID": 99999, "StoreID": home, "InventoryID": 0}, expected=(404,))
    print(f"Phase 4: copy {move['inventory_id']} moved from store {home} to {3 - home} ({before} -> {after}); a "
          f"copy added back at store {home}; an unknown film is refused (404).")


def attr_rows(page, key, *names):
    """{key value: {name: value}} for the rows carrying data-<key>="..." and the attributes names."""
    out = {}
    for tag in re.findall(r'<tr data-' + key + r'="[^"]*"[^>]*>', page):
        k = html.unescape(re.search(r'data-' + key + r'="([^"]*)"', tag).group(1))
        out[k] = {n: html.unescape(re.search(r'data-' + n + r'="([^"]*)"', tag).group(1)) for n in names}
    return out


def phase5():
    """Analytics and marketing: the oracles through the insights panels, segments, cohorts, the customer list and
    the 360 view (read-only, so it runs before phases 3 and 4 write), then registration and deactivation."""
    page = get("/dvd/insights")
    cats = attr_rows(page, "cat", "total")
    for name, total in (("Sports", "$4892.19"), ("Sci-Fi", "$4336.01"), ("Animation", "$4245.31")):
        assert cats.get(name, {}).get("total") == total, f"category {name}: {cats.get(name)}, expected {total}"
    stores = attr_rows(page, "store", "total")
    assert stores == {"1": {"total": "$30628.91"}, "2": {"total": "$30683.13"}}, stores
    assert page.count("dvd-chart") >= 20, "insights charts missing"
    assert "data-empty" not in page, "an insights chart is empty"
    segs = {k: int(v["size"]) for k, v in attr_rows(page, "seg", "size").items()}
    renters = len({r["customer_id"] for r in rows("rental")})
    assert sum(segs.values()) == renters, f"segments {segs} add up to {sum(segs.values())}, {renters} customers rented"
    cohorts = attr_rows(page, "cohort", "month0", "size")
    assert cohorts and all(c["month0"] == "100%" for c in cohorts.values()), cohorts
    assert sum(int(c["size"]) for c in cohorts.values()) == renters, cohorts
    print(f"Phase 5: category and store totals equal the oracles; segments {segs} add up to the {renters} renters; "
          f"every cohort's month 0 is 100% ({len(cohorts)} cohorts).")

    spring = get("/dvd/insights?from=2026-04-01&to=2026-06-30&store_id=1")
    rev = float(re.search(r'data-kpi="revenue">\$([0-9.]+)<', spring).group(1))
    assert 0 < rev < 30628.91, f"April-June at store 1: revenue {rev}"
    status = 0
    try:
        get("/dvd/insights?from=yesterday")
    except HTTPError as err:
        status = err.code
    assert status == 400, f"a bad from answered {status}"
    print(f"Phase 5: the range and store filter (April-June, store 1: ${rev:.2f}); a bad date is 400.")

    market = get("/dvd/customers")
    assert re.search(r'data-total="(\d+)"', market).group(1) == str(len(rows("customer"))), "the customer list total"
    chips = {html.unescape(a): int(b) for a, b in re.findall(r'data-chip="([^"]+)" data-size="(\d+)"', market)}
    champions = get("/dvd/customers?segment=Champions&page_num=1")
    assert int(re.search(r'data-total="(\d+)"', champions).group(1)) == chips["Champions"] == segs["Champions"], chips
    assert set(re.findall(r'data-segment="([^"]+)"', champions)) == {"Champions"}, "the segment filter"
    p1 = re.findall(r'data-customer="(\d+)"', get("/dvd/customers?page_num=1"))
    p2 = re.findall(r'data-customer="(\d+)"', get("/dvd/customers?page_num=2"))
    assert len(p1) == 25 and p2 and set(p1).isdisjoint(p2), "customer pages"
    assert re.search(r'data-reward="\d+"', market) and re.search(r'data-winback="\d+"', market), "rewards or win-back empty"
    c360 = get(f"/dvd/customer/{p1[0]}")
    assert 'data-event="rental"' in c360 and 'data-event="payment"' in c360, "the 360 timeline"
    print(f"Phase 5: the customer list pages and filters by segment ({chips['Champions']} Champions); rewards and "
          f"win-back are listed; the 360 view shows the timeline.")

    mutate("address", "register_address", {"Address": " ", "District": "x", "CityID": 1, "PostalCode": "1", "Phone": "1", "StoreID": 1}, expected=(400,))
    mutate("address", "register_address", {"Address": "1 Test Lane", "District": "x", "CityID": 0, "PostalCode": "1", "Phone": "1", "StoreID": 1}, expected=(400,))
    mutate("address", "register_address", {"Address": "1 Test Lane", "District": "Alberta", "CityID": 300, "PostalCode": "T1A", "Phone": "5550100", "StoreID": 1})
    address = max(a["address_id"] for a in rows("address"))
    assert f'data-fresh="{address}"' in get("/dvd/register?store_id=1"), "step 1 does not list the new address"
    reg = {"StoreID": 1, "AddressID": address, "FirstName": "Test", "LastName": "Renter", "Email": "test.renter@example.org"}
    mutate("customer", "register", dict(reg, Email="nobody"), expected=(400,))
    mutate("customer", "register", reg)
    status, text = mutate("customer", "register", reg, expected=(409,))
    assert "already registered" in text, text
    new = max(x["customer_id"] for x in rows("customer"))
    assert f'data-registered="{new}"' in get(f"/dvd/register/1/address/{address}"), "step 2 does not link the customer"
    mutate("customer", "deactivate", {"CustomerID": new})
    mutate("customer", "deactivate", {"CustomerID": new}, expected=(409,))
    mutate("customer", "reactivate", {"CustomerID": new})
    renting = next(r["customer_id"] for r in rows("rental") if is_open(r))
    status, text = mutate("customer", "deactivate", {"CustomerID": renting}, expected=(409,))
    assert "rentals out" in text, text
    print(f"Phase 5: registration in two steps (address {address}, customer {new}), refusing a blank address, no "
          f"city, a bad email and a second customer; deactivate and reactivate, refused with rentals out.")


ROUTES = ["/", "/dvd", "/dvd/who", "/dvd/browse?customer_id=148", "/dvd/film/1?customer_id=148",
          "/dvd/actor/1?customer_id=148", "/dvd/search?q=alien&customer_id=148", "/dvd/me/148", "/dvd/watch/148",
          "/dvd/admin", "/dvd/counter?store_id=1", "/dvd/counter/1/customer/148", "/dvd/store/1",
          "/dvd/catalog?film_id=1&store_id=1&inventory_id=0", "/dvd/insights", "/dvd/customers", "/dvd/customer/148",
          "/dvd/register?store_id=1", "/dvd/register/1/address/1", "/dvd/exec", "/film", "/rental"]
DEVICES = {240: "Mozilla/5.0 (Watch; watchOS 11) AppleWebKit/605.1.15", 390: "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X)",
           820: "Mozilla/5.0 (iPad; CPU OS 18_0 like Mac OS X)", 1440: "Mozilla/5.0 (Macintosh; Intel Mac OS X 14_0)"}


def get_as(path, width):
    request = Request(f"{BASE_URL}{path}", headers={"User-Agent": DEVICES[width], "Viewport-Width": str(width), "Sec-CH-Viewport-Width": str(width)})
    with urlopen(request, timeout=300) as response:
        return response.status, response.read().decode("utf-8")


def phase6():
    """Executive, home and polish: every route answers 200 at watch, phone, tablet and desktop widths with the
    page structure intact, and a refused move shows the server's message in SSR and WASM."""
    for path in ROUTES:
        for width in DEVICES:
            status, page = get_as(path, width)
            assert status == 200, f"{path} at {width}px: {status}"
            for marker in ('name="viewport"', 'id="main-content"', 'class="dvd-skip"', '<html lang="en">'):
                assert marker in page, f"{path} at {width}px: {marker} missing"
            assert "template:" not in page and "executing" not in page, f"{path}: a template error"
            if path.startswith("/dvd"):
                assert 'class="mode-admin dvd-shell"' in page, f"{path}: the shell body class is missing"
                assert ("dvd-app" in page) or ("dvd-staff" in page), f"{path}: no page frame"
                assert "max-width" in page, f"{path}: no responsive rules"
    print(f"Phase 6: {len(ROUTES)} routes answer 200 at {', '.join(f'{w}px' for w in DEVICES)} with the viewport, the main "
          f"landmark, the skip link and the page frame.")

    home = get("/dvd")
    roles = set(re.findall(r'data-role="(\w+)"', home))
    assert {"Counter", "Store", "Catalog", "Insights", "Customers", "Exec", "Admin"} <= roles, roles
    assert 'data-door="customer"' in home and 'data-door="staff"' in home, "the launcher's doors"
    assert "data-launch" in get("/"), "/ does not open the launcher"
    execp = get("/dvd/exec")
    for s in (1, 2):
        for key in ("revenue_30", "change", "active", "per_day", "utilisation", "overdue", "receivables"):
            assert f'data-kpi="{s}-{key}"' in execp, f"exec: store {s} KPI {key} missing"
    assert execp.count("dvd-chart") >= 3 and "data-empty" not in execp, "exec charts"
    print(f"Phase 6: the launcher has both doors and the role grid {sorted(roles)}; the exec page has a 7-KPI strip per "
          f"store and three charts.")

    film = get("/dvd/film/1?customer_id=148")
    assert "r.text().then((m)=&gt;alert(m||r.statusText))" in film or "r.text().then((m)=>alert(m||r.statusText))" in film, \
        "SSR: a refused move does not show the server's message"
    # WASM renders the same page template, which it fetches from /core/data/<name> (data/ana/wasm/util)
    request = Request(f"{BASE_URL}/core/data/xyz.page.film_page.gohtml",
                      headers={"Accept": "application/json", "X-Requested-With": "XMLHttpRequest"})
    with urlopen(request, timeout=300) as response:
        source = json.loads(response.read())["source"]
    moves = source.count("/api/mutation")
    assert moves > 0 and source.count("alert(m||r.statusText)") == moves, \
        "WASM: the film page template does not show the server's message on every move"
    with urlopen(Request(f"{BASE_URL}/data-assets/project.wasm", method="HEAD"), timeout=300) as response:
        assert response.status == 200, "the WASM bundle is not served"
    status, text = mutate("film_review", "review", {"FilmID": 1, "CustomerID": 148, "stars": "0", "body": "x"}, expected=(400,))
    assert text.strip(), "a refusal without a message"
    print(f"Phase 6: a refused move shows the server's message in SSR and in the template WASM renders ({moves} "
          f"moves on the film page), e.g. \"{text.strip()}\".")


PHASES = {"1": phase1, "2": phase2, "3": phase3, "4": phase4, "5": phase5, "6": phase6}
# read-only checks first: phases 3 and 4 write rentals, payments and copies that move the oracles
ORDER = ["1", "2", "5", "6", "3", "4"]


def main(argv):
    for name in argv or ORDER:
        PHASES[name]()


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
