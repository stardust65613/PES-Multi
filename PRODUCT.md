# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Stack

Existing Vue 3 + Vite + Pinia + Vue Router frontend integrated with the existing Go backend. Two separately built SPAs: the user site and the Admin site served from a separate hostname.

## Users

- **Bootstrap Admin:** one administrator who provisions USER accounts, issues and revokes one-time invitations, enables or disables USER accounts, revokes USER sessions, and reviews account audit events. The Admin also has their own encrypted Vault and files.
- **USER:** invited members who activate their own account, sign in, manage their own encrypted files and folders, review their own activity/audit events, change their password, and recover access with a Recovery Key.

Both audiences use PES from a LAN-connected browser on desktop and mobile widths.

## Product Purpose

Personal Encrypted Storage (PES) keeps each user's files encrypted at rest and isolated per user. Success means an Admin can safely manage accounts without gaining access to private files or Vault keys, and each user can complete their storage tasks with clear, trustworthy state feedback.

## Positioning

One Bootstrap Admin and independent per-user Vaults: the Admin governs accounts and invitations but has no storage superuser bypass. Files and folders are owner-scoped, and Admin/audit responses expose only safe account and operational metadata, never private file metadata or key material.

## Operating Context

- LAN-hosted application served behind Caddy with HTTPS.
- The user site runs on the main PES hostname; the Admin site runs on a separate admin hostname with its own session cookie scope and same-origin `/api` proxy.
- Authentication uses HttpOnly session cookies. Session lifetime is 24 hours.
- Login unlocks only the signed-in user's Vault. Logout, disable, session revocation, password change, and recovery lock the affected Vault.
- Supported public flows: initial setup, login, recovery, invitation validation, and account activation. Invitation activation requires a token and password and returns a Recovery Key once.
- The backend contract is frozen in `docs/API.md`.

## Capabilities and Constraints

- Initial setup creates the single Bootstrap Admin and returns its Recovery Key once.
- Admin user management: create PENDING USER, list/detail users, disable/re-enable USER, revoke USER sessions, create/list/revoke invitations. The Admin account cannot be disabled or session-revoked through these endpoints.
- Invitations: one outstanding invitation per user including expired ones; reissue requires explicit revoke. Raw invitation token is shown only once at creation.
- Password change: verifies current password, re-wraps the same Master Key, revokes all sessions, expires the cookie, and preserves the Recovery Key.
- Recovery preserves the existing Recovery Key; there is no rotation in the current backend.
- Audit API: ADMIN sees all safe events; USER sees only events where they are actor or target. Details are a strict scalar allowlist.
- File/folder APIs are owner-scoped with no Admin bypass. File/folder metadata lists are unpaginated; Admin user and audit lists use bounded `limit`/`offset` pagination.
- Explicit Vault lock/unlock endpoints do not exist. If a user needs to unlock after logout or revocation, they sign in again.
- No frontend test suite exists yet; verification is via type-check, lint, build, and rendered browser checks.

## Brand Commitments

- Product name: PES — Personal Encrypted Storage.
- Interface language: English.
- Visual direction confirmed by the user: **Quiet archive** — warm paper surfaces, ink typography, deep moss and oxblood accents, editorial serif display with clean sans UI. Admin and user sites share the family while the Admin site reads as the darker, denser ledger side.
- No emoji as UI iconography; use one authored stroke icon set.

## Evidence on Hand

- Implemented API contract: `docs/API.md`.
- Existing frontend pages, stores, and services under `frontend/src/` represent current functionality; no real user data or production screenshots exist. Do not invent real customer data or testimonials.

## Product Principles

1. **Trust through clarity:** account state, Vault state, and destructive/security actions must be unmistakable before confirmation.
2. **Admin without surveillance:** never present or imply access to another user's files, Vault keys, or private metadata.
3. **One-time secrets stay one-time:** Recovery Keys and invitation tokens are surfaced once with deliberate copy/save guidance and then cleared from UI state.
4. **Quiet authority:** calm paper-and-ink surfaces, strong hierarchy, and dense operational tables rather than decorative dashboard cards.
5. **Contract-faithful:** every screen maps to endpoints and behavior frozen in `docs/API.md`; limitations are stated plainly rather than hidden.

## Accessibility & Inclusion

- Target WCAG 2.1 AA color contrast for text and controls.
- Full keyboard operation with visible focus rings, semantic forms/labels, dialog focus handling, and `aria-live` status feedback.
- Respect `prefers-reduced-motion`; motion is subtle and never required to understand state.
- Responsive layouts from 320 px mobile through desktop, with no horizontal page overflow.
