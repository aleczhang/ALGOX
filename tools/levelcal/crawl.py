#!/usr/bin/env python3
"""Fetch what tools/levelcal/fit.py needs, and nothing else.

Three sources, all written to a cache directory as one JSON file each:

    luogu_AT.json   {pid: {"difficulty": 1-8, "submit": n}}  Luogu's own labels
    luogu_CF.json   same, for the Codeforces mirror
    atcoder.json    {id: {"difficulty": float|None}}          AtCoder Problems' estimate
    codeforces.json {"4A": {"rating": int, "name": str}}      Codeforces' problem rating

Luogu has no API: each list page is read as the site's own JSON, one page per
1.1 s as the site asks, and a page already in the cache is skipped so an
interrupted run continues where it stopped. The two platform files are single
calls.

    python3 tools/levelcal/crawl.py                  # everything
    python3 tools/levelcal/crawl.py --limit-pages 2  # just to see the pipeline work
    python3 tools/levelcal/crawl.py --platform atcoder
"""

import argparse
import json
import os
import sys
import tempfile
import time
import urllib.request

LUOGU = "https://www.luogu.com.cn/problem/list?type={kind}&page={page}"
ATCODER_MODELS = "https://kenkoooo.com/atcoder/resources/problem-models.json"
CF_PROBLEMS = "https://codeforces.com/api/problemset.problems"

PACE = 1.1  # seconds between Luogu requests; the site asks for at least 1


def get(url, tries=2, timeout=60):
    """One GET with the headers Luogu needs to answer with its own JSON."""
    req = urllib.request.Request(url, headers={
        "x-lentille-request": "content-only",
        "x-requested-with": "XMLHttpRequest",
        "user-agent": "algox-levelcal",
    })
    for attempt in range(tries):
        try:
            with urllib.request.urlopen(req, timeout=timeout) as r:
                return json.load(r)
        except Exception as e:               # network, 429, a truncated body …
            if attempt + 1 == tries:
                raise SystemExit(f"{url}: {e}")
            time.sleep(5)


def luogu_list(kind, cache, limit_pages=None, pages=None):
    """Luogu's problem list for a mirror, pid -> its own eight-level difficulty.

    `pages` carries the page counter between runs so an interrupted crawl
    resumes; the count comes from the site's own first response.
    """
    path = os.path.join(cache, f"luogu_{kind}.json")
    state = {"pages_done": 0, "pages_total": 0, "problems": {}}
    if os.path.exists(path):
        state = json.load(open(path))
    page = state["pages_done"] + 1
    total = pages or 0
    while True:
        if limit_pages and page > limit_pages:
            break
        if total and page > total:
            break
        data = get(LUOGU.format(kind=kind, page=page))["data"]["problems"]
        total = total or -(-data["count"] // data["perPage"])
        for x in data["result"]:
            state["problems"][x["pid"]] = {"difficulty": x["difficulty"], "submit": x["totalSubmit"]}
        state["pages_done"] = page
        state["pages_total"] = total
        print(f"  luogu {kind} page {page}/{total}: {len(state['problems'])} problems", file=sys.stderr)
        with open(path, "w") as f:           # rewritten per page, so a stop loses none
            json.dump(state, f)
        page += 1
        time.sleep(PACE)
    return total or 0, page - 1


def atcoder(cache):
    models = get(ATCODER_MODELS)
    out = {k: {"difficulty": v.get("difficulty")} for k, v in models.items()}
    json.dump(out, open(os.path.join(cache, "atcoder.json"), "w"))
    print(f"  atcoder: {len(out)} problems", file=sys.stderr)


def codeforces(cache):
    result = get(CF_PROBLEMS)
    if result.get("status") != "OK":
        raise SystemExit(f"codeforces: {result.get('comment')}")
    out = {}
    for p in result["result"]["problems"]:
        out[f"{p['contestId']}{p['index']}"] = {"rating": p.get("rating"), "name": p["name"]}
    json.dump(out, open(os.path.join(cache, "codeforces.json"), "w"))
    print(f"  codeforces: {len(out)} problems", file=sys.stderr)


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--platform", choices=["atcoder", "codeforces", "both"], default="both")
    ap.add_argument("--cache", default=os.path.join(tempfile.gettempdir(), "algox-levelcal"))
    ap.add_argument("--limit-pages", type=int, default=None,
                    help="stop Luogu's lists after N pages (a smoke test, not a calibration)")
    args = ap.parse_args()

    os.makedirs(args.cache, exist_ok=True)
    kinds = {"atcoder": ["AT"], "codeforces": ["CF"], "both": ["AT", "CF"]}[args.platform]
    for kind in kinds:
        total, done = luogu_list(kind, args.cache, args.limit_pages)
        if args.limit_pages and done < total:
            print(f"  luogu {kind}: {done}/{total} pages — fit.py needs the last page too",
                  file=sys.stderr)
    if args.platform in ("atcoder", "both"):
        atcoder(args.cache)
    if args.platform in ("codeforces", "both"):
        codeforces(args.cache)
    print(f"cache: {args.cache}\nnext: python3 tools/levelcal/fit.py --cache {args.cache}")


if __name__ == "__main__":
    main()
