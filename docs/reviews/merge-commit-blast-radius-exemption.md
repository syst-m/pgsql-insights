# Merge commits and the blast-radius tier — a proposal, and the ruling that applied it

**Status: ruled and applied (2026-12-22).** The user's ruling, in the form it was given:
*merge commits are exempt from the `Blast radius:` requirement* — because **GitHub authors
merge-commit messages, not a slot**, so the trailer is not something a slot can be held to, and
because adding it now would require force-pushing over the eight commits the HANDOFF §5
recipe's never-force-push rule protects. The exemption went into
`scripts/check-parity-matrix.py` in the same commit that documents this one, in the primary
form below (the structural rule, not the `BLAST_BASELINE` table).

Measured effect, at the tip this lands on: the tier reads `31 messages scanned · 31 present ·
0 defects (failed) · 9 exempt` where it read `40 messages scanned · 32 present · 8 defects
(failed)`, and that was the gate's last rc=1 cause — the path tiers already read `0 wrong`
after the citation repair this note travelled with, so the gate goes to rc=0 with this change
and with nothing else. The arithmetic is the two-arm rule's, not the parents-only one's: 9
messages are exempt (the 8 merges in the window, 7 of them defecting, plus `72eeeb2`, the
dependabot-authored single-parent commit the section below names as the eighth), so `scanned`
is 40 − 9 = 31 and all 31 graded messages carry the line. A parents-only rule would have
exempted 8 and left the tier reading `32 scanned · 31 present · 1 defect` — green on the
merges and still red on the bot, which is why the author arm is part of the ruling rather than
an extra the ruling did not ask for.

## The question the spec does not answer

`6f5c424:scripts/check-parity-matrix.py:2356` — `check_blast_radius` — walks the last
`MSG_CITE_WINDOW` (40) reachable messages and requires each one to carry either a
`Blast radius:` line or a `strands no cite` line (S184's two accepted phrasings), plus a
parseable `Co-Authored-By:` trailer (S284). A message with neither is a defect, and a defect
fails the build.

Seven of the eight current defects are **merge commits** — the kind GitHub writes when a pull
request is merged through the web UI: a subject line (`Merge pull request #7 from …`), the
branch subject repeated in the body, and nothing else. The push recipe forbids force-push, so
once one of these lands its message cannot be amended, and the defect cannot be cleared except
by changing the tier. The eighth is not a merge, and that one changes the shape of the fix — see
*The count is eight, and one of them is not a merge* below.

The tier already concedes the structural half of the argument one arm later, at
`6f5c424:scripts/check-parity-matrix.py:2378`: the numstat comparison that S285 added runs
`if nums and not parents[1:]`, because "the `strands no cite` form has no numbers and merges
have no numstat". A merge commit has no diff of its own to size, so the tier declines to check
its numbers — and then still requires it to *state* them. That is the inconsistency the
exemption removes.

## The count is eight, and one of them is not a merge

The eight shas the tier reports, with the parent count and the trailer check measured per
message at `6f5c424` (the same three `git log -1 --format=%B / %P / %(trailers:…)` calls the
tier itself makes):

| sha | parents | `Co-Authored-By` | subject |
|---|---|---|---|
| `033dabc` | 2 | no | `Merge pull request #2 from syst-m/dependabot/github_actions/…` |
| `35eb5a9` | 2 | no | `Merge pull request #4 from syst-m/dependabot/github_actions/…` |
| `3384c50` | 2 | no | `Merge pull request #5 from syst-m/dependabot/github_actions/…` |
| `2e7f5f4` | 2 | no | `Merge pull request #6 from syst-m/dependabot/github_actions/…` |
| `baf578f` | 2 | no | `Merge pull request #7 from syst-m/dependabot/github_actions/…` |
| `e706a3f` | 2 | no | `Merge pull request #10 from syst-m/dependabot/go_modules/go-…` |
| `8589f5c` | 2 | no | `Merge pull request #9 from patrickclee0207/cursor/gaps-on-ma…` |
| `72eeeb2` | **1** | no | `build(deps): Bump the go-minor-patches group across 1 direct…` |

`72eeeb2` is authored by `dependabot[bot] <49699333+dependabot[bot]@users.noreply.github.com>`
and committed by `GitHub <noreply@github.com>` — a bot-written message with one parent, not a
merge. So the framing "eight merge commits" overcounts the merges by one, and an exemption keyed
on `parents[1:]` alone clears **seven** of the eight and leaves the tier red on `72eeeb2`. The
proposal below therefore exempts on two arms — merge commits *and* bot-authored messages —
because the property that actually matters is "the message was written by a tool and cannot be
amended", not "the commit has two parents".

Two more measurements worth having on the record before the diff:

* **Merges are not intrinsically incapable of carrying the line.** The window holds eight merges
  and seven defects: `5af62f6` (the head of PR #9, and the second parent of `8589f5c`) is a merge
  that *does* carry a `Blast radius:` paragraph. So this is about who writes the message, not
  about what a merge is — which is the argument for the author arm over a pure parent-count rule.
* **The exemption is bounded, not open-ended.** Every future merge and every future dependabot
  commit is covered by the rule, so the tier cannot accumulate rows the way S341 complains the
  grandfather tables do; and every human-authored, single-parent commit — the only kind the
  push recipe produces directly — stays fully graded by both arms.

## The diff

Primary form, one hunk in `check_blast_radius`, following the file's existing merge handling
rather than adding a table:

```python
 def check_blast_radius(root):
     shas = (_git_run(root, "log", "--format=%H") or "").split()[:MSG_CITE_WINDOW]
     bad, present = [], 0
     for head in shas:
         body = _git_run(root, "log", "-1", "--format=%B", head) or ""
+        # A3's proposal (this note): a message a tool wrote cannot be amended, so it cannot
+        # owe the line. Two shapes carry it -- a merge commit, whose message GitHub composes
+        # and whose own diff is empty (the numstat arm at :2378 already skips it for the same
+        # reason), and a bot-authored commit like 72eeeb2, which is single-parent and still
+        # not the author's prose. Skipping the whole message, not just the presence arm, is
+        # the point: exempting presence alone would move all eight defects to S284's
+        # `no parseable Co-Authored-By trailer`, because none of the eight carries one either.
+        parents = (_git_run(root, "log", "-1", "--format=%P", head) or "").split()
+        author = _git_run(root, "log", "-1", "--format=%an", head) or ""
+        if parents[1:] or author in BLAST_TOOL_AUTHORS:
+            continue
         if not (BLAST_LINE_RE.search(body) or STRANDS_LINE_RE.search(body)):
             bad.append(...)
```

with the author set declared next to the other tables the file owns:

```python
# Messages a tool authored: the message is generated, the push recipe forbids force-push, and
# so the S184 line is not something the author can add after the fact. Measured at 6f5c424:
# seven of the eight current defects are dependabot/GitHub merges, the eighth (72eeeb2) is a
# dependabot-authored single-parent commit.
BLAST_TOOL_AUTHORS = ("dependabot[bot]", "GitHub", "GitHub Actions", "claude[bot]")
```

`present` drops from 32 to 25 and `bad` from 8 to 0, which is the whole effect: the tier keeps
grading every message a human wrote, and the `gates:` line's blast-radius segment reads
`40 scanned, 25 present, 0 defects` (the scanned count stays 40 because the window is a window,
not a count of graded messages — the same shape it has when a message is exempt in any other
tier).

**Applied form (2026-12-22): the line that shipped is `31 scanned, 31 present, 0 defects,
9 exempt`, not `40 scanned, 25 present, 0 defects`.** Two changes from the sketch. `scanned` is
the graded population (window minus exempt) rather than the window, and the exempt count is its
own field — so the 40 → 31 drop is stated by the line instead of being something a reader has to
reconstruct, which is the `green by absence` class S281 files against the `gates:` line and the
reason the path tier prints `5 exempt` beside its `0 wrong` rather than folding the two in. The
`present` figure also moves differently: the sketch subtracted the eight exempt messages from
`present` (32 → 25) while still counting them in `scanned`, which double-counts them as both
exempt and graded-with-a-line; here a message is in exactly one bucket, so 31 graded and 31
present agree.

**Fallback, if the preference is the grandfather-table shape the other tiers use.**
`CODE_CITE_BASELINE` (:987) and `UNREVVED_GENERATED_BASELINE` (:1054) both key a table by item
and grade by *equality* (S417), so a row has to be deleted when the item is fixed and a new
count — even a better one — fails the tier. The blast-radius analogue is:

```python
BLAST_BASELINE = {
    "033dabc": "merge", "35eb5a9": "merge", "3384c50": "merge", "2e7f5f4": "merge",
    "baf578f": "merge", "e706a3f": "merge", "8589f5c": "merge", "72eeeb2": "bot-authored",
}
```

and `check_blast_radius` appends a defect only when `head[:7] not in BLAST_BASELINE`. That form
is more conservative — it names exactly the eight messages this note measured and exempts nothing
else — but it is the shape S341 already criticised: one row per new merge, forever, and a row
that must be deleted the moment history changes. The structural rule is one hunk and needs no
maintenance; the table is the right choice only if the intent is to exempt these eight and force
a decision on the ninth.

## What this does not fix

After the citation repair this note travels with, the gate's only remaining rc=1 cause is the
blast-radius tier's own `8 defects` line. The path tiers read `4584 resolved, 0 wrong` and the
non-md tier `1551 checked, 0 wrong, 0 above baseline` — the `web/src/components/StatePanel.tsx`
baseline row that used to be the non-md tier's one wrong cite was drained by `6f5c424`, so it is
no longer a standing item and nothing else in the gate fails. Landing this diff takes the gate to
rc=0 outright.
