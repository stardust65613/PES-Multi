---
version: 1
slug: "frontend"
primary_target: "frontend"
related_targets: ["frontend/admin"]
---

# Surface brief — PES dual-site frontend

- **Scope:** Integrate the existing Vue user site with all frozen backend endpoints and build a separately hosted Admin SPA (`admin.<PES_HOST>`). Redesign both surfaces.
- **Mode:** Operate (working product; scanability, state clarity, standard controls serve the task).
- **Audience:** LAN Admin managing accounts/invitations/audit; invited USERs managing their own encrypted archive.
- **Job:** User: sign in/activate/recover/change password, browse and manage encrypted files/folders, review own activity. Admin: review account ledger, create users, issue/revoke invitations, disable/re-enable/revoke sessions, inspect full safe audit trail.
- **Proof:** Project truth only from `docs/API.md`; no fabricated claims. Auth pages explain one-time secrets; error/empty/loading states name the recovery action.
- **Constraints:** English; separate Admin hostname; shared design family; no backend contract changes except allowing the separate Admin origin through CSRF configuration; no secret/private metadata surfaced from audit or admin screens.

## Direction contract

**THESIS:** A quiet working archive: ledger-like tables, paper-and-ink hierarchy, and stamp-like states for encrypted storage; refuses generic dashboard card grids and neon security tropes.

**OWN-WORLD:** Warm ivory ground `#f4f0e5`, lifted paper `#fbf8f0`, ink `#1d1b16`, muted ink `#625d52`, hairline `#d5cbb8`, deep moss `#2f4a3b`, dark pine `#1c3025`, oxblood `#7c2f2a`, brass `#9a7842`. Literata editorial serif for headings; Archivo for UI body; monospace only for IDs, token fields and technical data. Ruled ledger tables, full-bordered fields, stamp badges, folio reference numerals. User site light paper shell with ink topbar; Admin site deep pine rail with ivory ledger content.

**STORY:** The user reads the state of their private vault at a glance and works through files and folders like catalogued archive items. The Admin reads a trustworthy account ledger, issues one-time invitations, and acts on accounts without ever seeing private files or keys.

**FIRST VIEWPORT:** Shell first. User Overview: ink masthead, left paper navigation, vault state strip, compact ledger summary, recent files table. Admin Overview: dark pine side rail with brass mark, ivory main ledger with account counts, quick actions, and recent audit rows. Auth pages: centered archival card with Literata title, one clear primary action, and brass-ruled Recovery Key notice.

**FORM:** Operate surface, code-led; chosen direction “Quiet archive” pinned by the user's structured answer; seed: none (pinned).

**FINISH:** "unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance"
