---
name: product-manager-review
description: >-
  Use this skill whenever designing, changing, or reviewing user-facing UI or
  interaction flows in Lite-Music. Defines and consults a Product Manager
  subagent to critique UX before implementation and visually sign off on
  MM_FRAMES screenshots before shipping or reinstalling.
---

# Product Manager UI/UX Review

Run this workflow for any user-facing UI, layout, or interaction change before committing or building for user testing.

## 1. Define the `product-manager` Subagent

If not already defined in the current conversation, call `define_subagent` with:
- **Name**: `product-manager`
- **EnableWriteTools / EnableMCPTools / EnableSubagentTools**: `false`
- **SystemPrompt**: Enforce minimalist native desktop UX for Lite-Music:
  1. Compact desktop viewports first (Settings `780x640`, min `640x420`); cut redundant top/bottom banners, "healthy/OK" status chrome, or manual check buttons.
  2. Immediate, zero-jump contextual feedback: pre-allocated in-place `p.accent` alert + viewport-anchored themed toast (`appToastViewport`) visible at any scroll offset; never reuse dull `p.muted` for errors.
  3. Automatic & silent-when-healthy behavior; conditional recovery actions (e.g., `Retry`) only when a failure actually exists.
  4. Native card hierarchy, consistent light/dark theme surfaces, and zero text truncation, overlap, or crowding at minimum window dimensions.
  5. Reply concisely in Chinese with concrete removals, exact specs, and visual acceptance criteria.

## 2. Pre-Implementation Review

1. Invoke `product-manager` with the relevant UI files, user feedback/screenshots (if any), and proposed changes.
2. Apply its removals, layout structure, and feedback specs before writing final UI code.

## 3. Visual Verification with `MM_FRAMES`

1. Add or update an `MM_FRAMES` test covering:
   - Default/healthy initial viewport (`780x640` for Settings, `1180x780` or `880x580` for Main),
   - Scrolled/secondary sections and both light/dark themes where relevant,
   - Active/error states (recording, conflict, inline `p.accent` notice + viewport themed Toast),
   - Minimum viewport dimensions (`640x420` for Settings) scrolled so target headers, action buttons, and errors are all framed in view.
2. Render PNGs into `<artifactDir>/scratch/<feature>-frames` via `MM_FRAMES=... go test -run Test... ./internal/app`.
3. Inspect the PNGs directly and send their paths to `product-manager` via `send_message` for sign-off.
4. Fix every visual defect it flags (truncation, contrast, alignment, scroll framing) and re-render until it explicitly replies **验收通过**.
