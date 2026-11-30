#!/usr/bin/env python3
"""Fit the eight-level bands for a platform against Luogu's own labels.

Luogu mirrors AtCoder's and Codeforces' problemsets and rates every mirrored
problem 1-8 itself, which is the same scale the app uses. So the two platforms
that need a conversion can be measured instead of guessed: join Luogu's label
to the platform's own difficulty for the same problem, then look for the seven
monotone cut points that leave the smallest total squared distance between "the
level these bands give it" and "the level Luogu already gave it".

    python3 tools/levelcal/fit.py                 # both platforms
    python3 tools/levelcal/fit.py --platform atcoder --bootstrap 200

Prints, per platform: the sample behind every level, the old and the fitted
bands with their disagreement rates, how far the fitted cuts move when the data
is resampled, and the Go `switch` and SQL `CASE` that carry the result. See
README.md for why this objective, and where the numbers end up.
"""

import argparse
import bisect
import json
import math
import os
import random
import statistics
import sys
import tempfile

# The bands the code shipped before this tool existed, kept to show what the
# fit is worth: --compare is the whole point of printing two sets of numbers.
OLD = {
    "atcoder": [400, 600, 800, 1000, 1200, 1400, 1800],
    "codeforces": [1000, 1200, 1400, 1600, 1800, 2100, 2500],
}
# Where the bands end up. Update these three places together; the tool prints
# the code and the SQL for the first two.
GO_FILE = {
    "atcoder": "internal/source/atcoder/atcoder.go",
    "codeforces": "internal/source/codeforces/codeforces.go",
}
MIGRATION = {
    "atcoder": "internal/store/migrations/004_atcoder_levels.sql",
    "codeforces": "internal/store/migrations/005_codeforces_levels.sql",
}
# Codeforces' ratings come in steps of 100, so a cut is only meaningful between
# two of them; the band edges are written as those steps (<= 800, 900-1100).
QUANTUM = {"atcoder": 1, "codeforces": 100}


def load(cache, platform):
    """Pairs of (the platform's own difficulty, Luogu's level) for one problem."""
    if platform == "atcoder":
        state = json.load(open(os.path.join(cache, "luogu_AT.json")))
        luogu = state["problems"]
        other = json.load(open(os.path.join(cache, "atcoder.json")))
        key = lambda pid: pid[3:] if pid.startswith("AT_") else pid[2:]
        difficulty = lambda v: v["difficulty"]
    else:
        state = json.load(open(os.path.join(cache, "luogu_CF.json")))
        luogu = state["problems"]
        other = json.load(open(os.path.join(cache, "codeforces.json")))
        key = lambda pid: pid[2:]
        difficulty = lambda v: v["rating"]
    if state.get("pages_total", 0) > state.get("pages_done", 0):
        print(f"{platform}: only {state['pages_done']}/{state['pages_total']} pages of Luogu are "
              f"cached — finish crawl.py before trusting these numbers")
    rows, no_other, no_level = [], 0, 0
    for pid, label in sorted(luogu.items()):
        theirs = other.get(key(pid))
        d = difficulty(theirs) if theirs else None
        if d is None:
            no_other += 1
            continue
        if label["difficulty"] == 0:          # 暂无评定
            no_level += 1
            continue
        rows.append((float(d), label["difficulty"], math.log1p(min(label["submit"], 2000))))
    print(f"{platform}: {len(luogu)} mirrored problems, {len(rows)} usable "
          f"({no_other} without a difficulty of their own, {no_level} unrated by Luogu)")
    return sorted(rows)


class Bands:
    """Dynamic program over candidate cuts: the best monotone 8-way split.

    `objective` is "ls" (minimise Σ(level - label)², which is what the PAVA /
    isotonic fit gives) or "acc" (maximise exact agreement). Prefix sums over
    the sorted rows make every candidate segment a subtraction.
    """

    def __init__(self, rows, cuts):
        self.rows = rows
        n = len(rows)
        vals = [r[0] for r in rows]
        self.grid = list(cuts)
        self.pos = [bisect.bisect_left(vals, g) for g in self.grid]
        self.sw = [0.0] * (n + 1)
        self.swy = [0.0] * (n + 1)
        self.sw2 = [0.0] * (n + 1)
        self.clw = [[0.0] * (n + 1) for _ in range(9)]
        for i, (v, label, w) in enumerate(rows, 1):
            self.sw[i] = self.sw[i - 1] + w
            self.swy[i] = self.swy[i - 1] + w * label
            self.sw2[i] = self.sw2[i - 1] + w * label * label
            for l in range(1, 9):
                self.clw[l][i] = self.clw[l][i - 1]
            self.clw[label][i] += w
        self.n = n

    def fit(self, objective):
        K, pos = len(self.grid), self.pos

        def score(level, i, j):
            a, b = pos[i], pos[j]
            if objective == "acc":
                return self.clw[level][b] - self.clw[level][a]
            sw = self.sw[b] - self.sw[a]
            swy = self.swy[b] - self.swy[a]
            sw2 = self.sw2[b] - self.sw2[a]
            return -(level * level * sw - 2 * level * swy + sw2)

        NEG = -1e18
        value = [[NEG] * K for _ in range(9)]
        back = [[0] * K for _ in range(9)]
        value[0][0] = 0.0
        for level in range(1, 8):             # levels 1-7 each end at a cut
            for j in range(1, K):
                best, bi = NEG, 0
                for i in range(0, j):
                    if value[level - 1][i] == NEG:
                        continue
                    v = value[level - 1][i] + score(level, i, j)
                    if v > best:
                        best, bi = v, i
                value[level][j] = best
                back[level][j] = bi
        best, bl = NEG, 0
        for i in range(0, K):                 # level 8 takes everything above
            if value[7][i] == NEG:
                continue
            v = value[7][i] + score(8, i, K - 1)
            if v > best:
                best, bl = v, i
        cuts, j = [], bl
        for level in range(7, 0, -1):
            cuts.append(self.grid[j])
            j = back[level][j]
        cuts.reverse()
        return cuts


def level(d, cuts):
    return 1 + sum(1 for t in cuts if d >= t)


def metrics(rows, cuts):
    n = len(rows)
    d = [abs(level(r[0], cuts) - r[1]) for r in rows]
    return {
        "exact": sum(1 for x in d if x == 0) / n,
        "off1": sum(1 for x in d if x == 1) / n,
        "off2": sum(1 for x in d if x >= 2) / n,
        "mae": sum(d) / n,
        "rmse": (sum(x * x for x in d) / n) ** 0.5,
    }


def show(name, rows, cuts):
    m = metrics(rows, cuts)
    print(f"  {name:22} [" + ", ".join(f"{c:g}" for c in cuts) + "]"
          f"  exact {m['exact']:6.2%}  off-by-1 {m['off1']:6.2%}  off-by-2+ {m['off2']:6.2%}"
          f"  MAE {m['mae']:.3f}  RMSE {m['rmse']:.3f}")


def quantiles(rows, cuts_current):
    """Per level: how many samples, and the range of the platform's difficulty.

    Read this first. A level with few samples, or one that overlaps its
    neighbours, cannot be pinned down by the fit and the band will be narrow
    for a real reason — do not widen it by hand.
    """
    by = {l: [] for l in range(1, 9)}
    for d, label, _ in rows:
        by[label].append(d)

    def q(v, p):
        i = (len(v) - 1) * p
        lo = int(i)
        hi = min(lo + 1, len(v) - 1)
        return v[lo] + (v[hi] - v[lo]) * (i - lo)

    print(f"  {'lvl':>3} {'n':>6} {'p10':>7} {'p25':>7} {'median':>7} {'p75':>7} {'p90':>7}")
    for l in range(1, 9):
        v = sorted(by[l])
        if not v:
            print(f"  {l:>3} {0:>6}  (no samples)")
            continue
        print(f"  {l:>3} {len(v):>6} {q(v, .1):>7.0f} {q(v, .25):>7.0f} {q(v, .5):>7.0f}"
              f" {q(v, .75):>7.0f} {q(v, .9):>7.0f}")


def snap(cuts, rows, quantum):
    """Round each cut up to the platform's own step, if that changes nothing.

    A Codeforces rating is always a multiple of 100, so 850 and 900 split the
    data identically; 900 is the better thing to write in a table.
    """
    if quantum == 1:
        return cuts
    out = [math.ceil(c / quantum) * quantum for c in cuts]
    if metrics(rows, out) != metrics(rows, cuts):
        print(f"  ! rounding to {quantum} would change the split; keeping the raw cuts")
        return cuts
    return out


def go_switch(cuts):
    lines = ["switch {"]
    for i, c in enumerate(cuts):
        lines.append(f"case d < {c:g}:")
        lines.append(f"\treturn {i + 1}")
    lines.append("default:")
    lines.append("\treturn 8")
    lines.append("}")
    return "\n".join(lines)


def sql_case(cuts):
    lines = ["CASE"]
    for i, c in enumerate(cuts):
        lines.append(f"  WHEN CAST(diff_raw AS REAL) < {c:g} THEN {i + 1}")
    lines.append("  ELSE 8 END")
    return "\n".join(lines)


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--platform", choices=["atcoder", "codeforces", "both"], default="both")
    ap.add_argument("--cache", default=os.path.join(tempfile.gettempdir(), "algox-levelcal"))
    ap.add_argument("--bootstrap", type=int, default=100, help="resamples for the cut intervals")
    ap.add_argument("--holdout", type=int, default=20, help="split-half rounds")
    ap.add_argument("--grid", type=int, default=50,
                    help="step between candidate cuts; the shipped bands came from 50")
    args = ap.parse_args()

    platforms = ["atcoder", "codeforces"] if args.platform == "both" else [args.platform]
    for platform in platforms:
        print(f"\n=== {platform} " + "=" * (60 - len(platform)))
        rows = load(args.cache, platform)
        quantum = QUANTUM[platform]
        # Candidate cuts on a fixed step, aligned to it, so a re-run of a
        # published fit lands on the same numbers.
        step = args.grid
        lo = (int(min(r[0] for r in rows)) - 200) // step * step
        hi = (int(max(r[0] for r in rows)) + 200) // step * step + step
        grid = list(range(lo, hi + 1, step))

        print("\n  samples behind each of Luogu's labels:")
        quantiles(rows, OLD[platform])

        fitted_ls = snap(Bands(rows, grid).fit("ls"), rows, quantum)
        fitted_acc = snap(Bands(rows, grid).fit("acc"), rows, quantum)
        print("\n  bands and how they do against Luogu's label:")
        show("old (shipped)", rows, OLD[platform])
        show("fitted: least squares", rows, fitted_ls)
        show("fitted: most exact", rows, fitted_acc)

        random.seed(11)
        boots = []
        for _ in range(args.bootstrap):
            sub = sorted(random.choice(rows) for _ in range(len(rows)))
            boots.append(snap(Bands(sub, grid).fit("ls"), sub, quantum))
        # A cut that moves by more than a few grid steps under resampling is
        # one the data does not pin down; say so rather than trusting the point.
        wide = 4 * step
        print(f"\n  fitted cuts over {args.bootstrap} resamples, 5% / median / 95%:")
        for i in range(7):
            v = sorted(b[i] for b in boots)
            p5, p95 = int(.05 * len(v)), int(.95 * len(v))
            span = v[p95] - v[p5]
            print(f"    cut{i + 1}: {v[p5]:>7.0f} {v[len(v) // 2]:>7.0f} {v[p95]:>7.0f}"
                  f"   fit {fitted_ls[i]:>7.0f}   spread {span:>5.0f}"
                  f"   {'WIDE — the data does not pin this one down' if span > wide else ''}")

        old_scores, new_scores = [], []
        for _ in range(args.holdout):
            idx = list(range(len(rows)))
            random.shuffle(idx)
            train = sorted(rows[i] for i in idx[: len(rows) // 2])
            test = [rows[i] for i in idx[len(rows) // 2:]]
            cuts = snap(Bands(train, grid).fit("ls"), train, quantum)
            old_scores.append(metrics(test, OLD[platform]))
            new_scores.append(metrics(test, cuts))
        print(f"\n  {args.holdout}x split-half, scored on the half not fitted:")
        print(f"    old   exact {statistics.mean(m['exact'] for m in old_scores):6.2%}"
              f"  RMSE {statistics.mean(m['rmse'] for m in old_scores):.3f}")
        print(f"    fitted exact {statistics.mean(m['exact'] for m in new_scores):6.2%}"
              f"  RMSE {statistics.mean(m['rmse'] for m in new_scores):.3f}")

        print(f"\n  to ship these ({GO_FILE[platform]}, {MIGRATION[platform]}, p0.md):")
        for line in go_switch(fitted_ls).splitlines():
            print("    " + line)
        for line in sql_case(fitted_ls).splitlines():
            print("    " + line)


if __name__ == "__main__":
    main()
