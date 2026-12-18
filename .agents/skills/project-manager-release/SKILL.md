---
name: project-manager-release
description: >-
  Use this skill whenever planning a Lite-Music release, deciding version
  numbers, auditing release readiness (Go/No-Go), updating RELEASING.md or
  CHANGELOG.md, or prioritizing TODO roadmap items across milestones.
---

# Project Manager Release Governance

Run this workflow before tagging a release, proposing a version number, or planning release milestones.

## 1. Use the `project-manager` Subagent

The read-only `project-manager` agent is defined at [`.pi/agents/project-manager.md`](../../../.pi/agents/project-manager.md). If this session is already that agent, do not delegate recursively: perform the audit directly and report to the parent.

Otherwise invoke it with the live facts and relevant file paths below.

## 2. Gather Live Repository Facts

Before invoking `project-manager`, collect live facts:
- `git tag -l --sort=-creatordate | head -n 20`
- `gh release list --limit 10`
- `gh secret list`
- `gh repo view --json nameWithOwner,url,defaultBranchRef`
- `git log -n 20 --oneline`

## 3. Run Go / No-Go Audit

Pass the live facts and paths to `RELEASING.md`, `CHANGELOG.md`, `mygo.json`, `.github/workflows/build.yml`, `TODO.md`, `README.md`, `Makefile` and `tools/ci/main.go`. For Arc 2.0 milestones also pass `docs/arc-2.0.md`: feature PRs target `dev/2.0`; the final integration PR targets `main`, and the development codename is not a release version.

Require it to verify:
1. Version continuity (`mygo.json` == top versioned `CHANGELOG.md` heading == Git tag, no arbitrary version jumps or duplicate headings).
2. All user-facing PRs since the last release are recorded in `CHANGELOG.md` with valid `11ximi/Lite-Music` links.
3. Tag builds accept a currently unsigned project but must label the draft as ad-hoc/notarization-missing/update-manifests-missing; partially configured Apple signing secrets must fail fast. When secrets exist, verify macOS signature/notarization is actually wired, not only that secret names are set.
4. Tag workflow stops at a Draft Release; public release happens only after artifact download, checksum and real-device smoke acceptance, using the explicit command in `RELEASING.md`.
5. Honest platform verification notes (Tier 1 real-device verified vs Tier 2 CI/experimental vs Tier 3 unsupported). Cross-compilation and headless tests are not real-device verification.
6. Clear Go / No-Go verdict and concrete blockers before tagging or publishing.
