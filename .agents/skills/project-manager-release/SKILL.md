---
name: project-manager-release
description: >-
  Use this skill whenever planning a Lite-Music release, deciding version
  numbers, auditing release readiness (Go/No-Go), updating RELEASING.md or
  CHANGELOG.md, or prioritizing TODO roadmap items across milestones.
---

# Project Manager Release Governance

Run this workflow before tagging a release, proposing a version number, or planning release milestones.

## 1. Define the `project-manager` Subagent

If not already defined in the current conversation, call `define_subagent` with:
- **Name**: `project-manager`
- **EnableWriteTools / EnableMCPTools / EnableSubagentTools**: `false`
- **SystemPrompt**: Enforce strict SemVer (`vMAJOR.MINOR.PATCH`), objective Go/No-Go release gates from `RELEASING.md`, honest platform verification tiers (never claim unverified platforms are verified), CI/secrets readiness checks, and pragmatic TODO prioritization.

## 2. Gather Live Repository Facts

Before invoking `project-manager`, collect live facts:
- `git tag -l --sort=-creatordate | head -n 20`
- `gh release list --limit 10`
- `gh secret list`
- `gh repo view --json nameWithOwner,url,defaultBranchRef`
- `git log -n 20 --oneline`

## 3. Run Go / No-Go Audit

Invoke `project-manager` with the live facts and paths to `RELEASING.md`, `CHANGELOG.md`, `mygo.config.ts`, `.github/workflows/release.yml`, `TODO.md`, and `README.md`.

Require it to verify:
1. Version continuity (`mygo.config.ts` == `CHANGELOG.md` top entry == Git tag, no arbitrary version jumps).
2. All user-facing PRs since the last release are recorded in `CHANGELOG.md` with valid `11ximi/Lite-Music` links.
3. `.github/workflows/release.yml` matches currently configured GitHub Secrets (e.g., graceful ad-hoc fallback when Apple signing/notary secrets are absent, `--prerelease` for `-` tags).
4. Honest platform verification notes (Tier 1 verified vs Tier 2 CI/experimental vs Tier 3 unsupported).
5. Clear Go / No-Go verdict and concrete blockers before tagging or publishing.
