# Accuracy benchmark

Runs `processor.Detect` (file name `LICENSE`) over three offline sets and
tallies right, extra (expected plus others), wrong, missed and top (highest
scoring match is the expected one).

- `spdx` — the 423 texts in `assets/database/licenses/`; a floor, not real
  accuracy, since the database was built from them. Each text is labelled
  with the one id lc should answer for it: a bare GNU text, shared by the
  `-only` and `-or-later` ids, expects the `-only` id, and a text shared by
  ids that are not such a pair expects the base, the shortest id. Ids SPDX
  has retired are labelled that way too.
- `changed` — each text under six changes: `copyright` (placeholders filled
  in), `rewrap` (60 columns), `slashes` (`// `), `block` (`/* ... */`),
  `surrounded` (prose around), `cut` (last quarter removed).
- `negative` — 35 files in `negatives/` with no licence in any.

## Run (from the repository root)

    go run ./assets/accuracy                    # all sets, table
    go run ./assets/accuracy --set spdx --failures
    go run ./assets/accuracy --json out.json    # counts only, no timing

## Check and baselines

    go run ./assets/accuracy --set spdx --set changed --set negative \
      --sample 4 --check assets/accuracy/baseline.json

`--sample 4` runs every 4th changed case, deterministically; `check.sh`
runs the command above and exits 1 if any set has fewer right or top, more
extra or wrong, or a different number of cases. `baseline.json` is the
sampled baseline, `baseline-full.json` the full run. Baselines are only ever
updated when the numbers improve, or when the cases change on purpose (for
example after adding or editing sets); otherwise they stay as they are, so
regressions are always visible. When one is updated, update both by
re-running those commands with `--json` instead of `--check`.
