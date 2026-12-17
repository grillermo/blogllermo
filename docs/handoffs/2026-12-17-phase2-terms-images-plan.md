---
created: 2026-12-17T18:04:57Z
branch: main
trigger: manual
restored: false
topic: phase2-terms-images-plan
---

# Handoff: phase 1 shipped, phase 2 (terms and images) needs its plan

## Goal
blogllermo is a Go blog engine extracted from dev.grillermo.com, so the same engine can later run blog.grillermo.com and retire its Astro/Node stack. Phase 1 (extract the engine, move dev onto it with no visible change) is done and deployed. Next is phase 2, categories, tags and images, which has no implementation plan yet.

## Current State
- **Phase 1 is complete and live.** dev.grillermo.com runs blogllermo `v0.1.0` on the macmini since 2026-12-17 11:31 (-06:00). Production checks passed: `/`, `/feed.xml`, `/robots.txt`, `/authz`, `/style.css` and the published post return 200, `/<slug>` returns 301, and the draft returns 404.
- **Database:** the production database was migrated by `./blog migrate-to-blogllermo` (2 posts, 128 blocks, 46 revisions; no `legacy_*` tables). The macmini's `~/c/dev_grillermo_com/data/` holds two backups: `blog.db.bak-20261217-113112` (written by the migration) and `blog.db.pre-blogllermo` (a read-only `.backup` taken just before).
- **Verification before the deploy:** a byte comparison (`scripts/compare-render.sh` in dev_grillermo_com) of old against new on a copy of production was identical for 14 URLs, both with the local engine and with the published v0.1.0. A browser walkthrough of all 8 editor checks passed in headless Chromium.
- **Repos:** blogllermo `main` = `71762bb` = tag `v0.1.0`, pushed to GitHub. dev_grillermo_com `main` = `4da2014` ("Require blogllermo v0.1.0"); its `blogllermo` branch and worktree are gone.
- **Not yet done by the user:** sign in again at https://dev.grillermo.com/authz (the cookie is now `bl_session`), then edit and revert one paragraph. This is the plan's last production check.
- **Phase 2:** not started; no plan file exists.

## Key Decisions
- **A failed `migrate-to-blogllermo` restores its own backup** (dev commit `60be49a`) — the plan's version could leave a half-migrated database that served an empty site and refused a rerun.
- **Revision `created_at` values are stored as UTC through `store.Stamp`** — the column was mixing `-06:00` and `Z` formats.
- **Legacy revision targets outside the mapping (production has `section:levels`) are copied unchanged** — revisions are only written, never read back, so no page depends on them.
- **The `go.work` file lives in each blog repo and is gitignored** — dev builds against the local engine during development and requires a published tag for deploys (`GOWORK=off` for the deploy checks).
- **Tags must be annotated**: `git tag -a vX -m ...` — this machine's git config refuses lightweight tags. Never move a pushed tag (the Go proxy and checksum database keep the first copy).

## Modified Files
- None uncommitted. This session's commits in dev_grillermo_com: `9425cf1` migrate command, `2145a8d` compare-render.sh, `60be49a` restore-on-failure, `b78075b` README/.env.example, `4d46bf4` serve message, `ddba1a9` ignore `/log/`, `4da2014` require v0.1.0.

## Failed Approaches
- **`git tag v0.1.0` failed** with "fatal: no tag message?" — use `git tag -a`. After that failure `go mod tidy` resolved a pseudo-version; revert go.mod/go.sum and retry once the tag exists.
- **`rm` is aliased to `trash-put`**, which fails on an empty glob — use `command rm` or `/bin/rm`.
- **`$` template quoting:** a `${path}` inside quotes of your own in a sqlite3 SQL string breaks; build the SQL string in JS first.
- **The chrome-devtools CLI cannot find Chrome**: start it with `chrome-devtools start --executablePath /usr/bin/chromium --headless --isolated`.
- **The `cd` here prints git status and log** (a shell hook); this is noise, not errors.

## Files to Read
- `docs/superpowers/specs/2026-12-16-blogllermo-design.md` — the "Phases", "Migrations", "Testing" and "Phase 1 refinements" sections define phase 2's scope.
- `docs/superpowers/plans/2026-12-16-phase1-00-index.md` and `docs/superpowers/plans/2026-12-16-phase1-extract-engine.md` — how phase 1 was split into parts; a model for the phase 2 plan.
- `~/c/dev_grillermo_com/README.md` and `~/c/dev_grillermo_com/theme/theme.yml` — dev's theme, which phase 2 extends with tags.
- `~/c/agents-configs/reference/my-machines.md` — before any ssh to the macmini.

## Next Steps
1. **User:** sign in at https://dev.grillermo.com/authz, then edit and revert one paragraph to finish phase 1's checks.
2. **Write phase 2's plan** with the writing-plans skill, from the spec. Scope: terms (categories, tags) and a term picker; image fields and uploads; Caddy `/uploads/*` for dev's `:7080` block; dev's theme declares tags. Then release blogllermo `v0.2.0` and bump dev in its own commit.
3. **Run that plan with `/go`**, the same way as phase 1: dev_grillermo_com is a production service, so work on a branch and land on `main` only after tests pass and the user agrees.
4. **Phase 3 (later):** blog.grillermo.com, which covers the Astro theme port, `cmd/import-astro` for 872 posts, the checks, cutover, and removing Astro.

## Open Questions
- **Backups:** when can the two macmini backups (`blog.db.bak-20261217-113112`, `blog.db.pre-blogllermo`) be deleted? `~/c/server/backup-databases` does not cover dev's database; should it?
- **Phase 2 order:** should terms and images ship as one release or as two (e.g. `v0.2.0` terms, `v0.3.0` images)?
