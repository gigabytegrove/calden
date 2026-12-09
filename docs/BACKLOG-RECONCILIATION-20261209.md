# Calden backlog reconciliation — 2026-12-09

Issue #44 remains the authoritative register. The following original issue descriptions and PR requirements remain binding and unverified where not supported by evidence. Duplicate tracking closures are not implementation completion. Android repository retains its own native acceptance tracker. Preserve stable/alpha separation. Do not publish or deploy based on this record.

## Issue #48 — Verify post-quantum transport and release trust
https://github.com/gigabytegrove/calden/issues/48

Verify shipped runtime, TLS negotiation for direct/proxied and outbound connections, and update verification. Inventory signature and key-establishment algorithms; preserve symmetric encryption and authentication behavior. Add compatibility regression tests and document deployment boundaries.

Tracking future cryptographic modernization, not a confirmed exploitable vulnerability or CVE. Acceptance requires runtime evidence, regression tests, and documented fallback behavior. Reference: https://csrc.nist.gov/projects/post-quantum-cryptography

## Issue #44 — MASTER: Calden exhaustive outstanding work + acceptance register (alpha.13 forward)
https://github.com/gigabytegrove/calden/issues/44

# Calden: engineering acceptance register (2026-10-28)

**Purpose:** Maintain an exhaustive *verified-outstanding* inventory, not count commits or reclassify source as shipped. Implement the approved product, not documents or error-message substitutes. No silent scope reduction. Verified criteria can be ticked only with code, tests, runtime/installer evidence and links.

## Authoritative baselines
- **Stable source:** `main` `969ff5581683d6b599f27a957ad09e0f4ce524bc`; latest observed 1.4.x release `v1.4.11`. Release publication does not prove a particular live installation was updated.
- **Alpha:** `alpha/v1.5.0-alpha.13` `ea45dceb11ce04211f327024c1b5edc20032d142`; `v1.5.0-alpha.13` prerelease has five verified uploaded assets (application AMD64/ARM64, tracker AMD64/ARM64, SHA256SUMS), plus successful workflow 40704015992. Actual host repair and live carrier checks not verified.
- **Android:** `gigabytegrove/calden-android` main `a3c76ec5dfaec6ba5024c661a609a5068c203383`, VERSION 1.4.8; no GitHub releases returned. Earlier `dist` APKs are not proof of this version.
- **RecipeCove:** `gigabytegrove/recipecove` main `90c95a1a733b6ff44718347c03de7542eb7ab6a9`; current public release v2.4.1. Source includes scoped `meals:sync` API proposal; no cross-system acceptance evidence.
- **Source of requirements:** `docs/PRODUCT-DIRECTION.md`, `docs/FAMILY-PLATFORM-EXPANSION.md`, `docs/PACKAGE_TRACKING.md`; requirements are cumulative.
- Project-specific boundaries: preserve Go/PostgreSQL, Tailwind v4, Docker/Dokploy, native Kotlin Android, approved Calden identity, Monita separation, and RecipeCove as recipe/meal authority. No default third-party push dependency, paid parcel API or manual tracking infrastructure.

## Workstreams — remain open until acceptance
- [ ] **P0 real tracking / self-repair** — #38: genuine keyless carrier status, two-field entry, permanent owner deletion, scheduled checks, robust Gmail inbox onboarding and provider gaps; verify alpha.13 automatic rootless repair on the existing image and avoid dead-end carrier links. PR #37 addresses disabled-feature runtime downloads (candidate only).
- [ ] **P0 core calendar and bill integrity** — #39: recurring/timezone/DST/all-day/Google duplicate import and dedupe, bill ledger and split payments, privacy and incremental feed sync. Closed #16 checklist must be revalidated rather than presumed done.
- [ ] **P0 durable notifications** — #17, plus Android issue gigabytegrove/calden-android#2: full assigned/removed/rescheduled/recurring/bill notifications, secure direct server-to-app delivery + WorkManager recovery + Monita optional, permissions, dedupe, device and real-world delivery tests.
- [ ] **P0 updater/deployment/data safety** — #42: reconcile alpha self-heal with Docker main-based Compose builds; version/channel/rollback, staged upgrades, full secure export and real restore.
- [ ] **P1 approved 18 family capabilities** — #40: every domain and mobile parity, guardian resource privacy, UI behavior and concurrency/security tests. Existing Oct 21 90% audit explicitly says NOT 90% complete.
- [ ] **P1 RecipeCove + feeds** — #41: verify actual scoped meal API and two-way contract, idempotency/conflicts/offline recovery, ingredient preview, calendar subscription/sync.
- [ ] **P1 native Android and artifacts** — #43 + Android #2: feature parity, widgets/avatars/accessibility, Gradle APK, signing/hash, real Android device tests.
- [ ] **P2 hardening** — reconcile stale docs vs tagged releases, static+integration tests, accessibility audits at 360px, secrets/logging/privacy inspections, restore failure drills and regression coverage before stable acceptance.

## Non-negotiable gates for each tracked feature
1. Real user journey from form/Android UI to authenticated API to persistence and back; no decorative actions.
2. Effective server-side ACLs, owner/child/guardian negative tests, safe disabled-feature behavior.
3. Go/PostgreSQL + frontend tests, native Gradle when relevant; no passing-source claim used as browser/device acceptance.
4. Real install/upgrade on isolated data with backups, migration and rollback; preserve stable production.
5. Published immutable artifacts match tested commit (architecture, SHA256, image digest, verified APK/signature where relevant).
6. Report exact **Implemented / Verified / Not verified / Not done / Blocked / Assumptions / Files** and a link to objective evidence. Never close a task just because a commit or PR exists.

## Current working engineering change
PR #37 `work/exhaustive-calden-baseline-20261028` -> `alpha/v1.5.0-alpha.13` corrects unconditional large tracker repair downloads on opted-out installs, adds PostgreSQL flag checks and 30-second enablement pickup. Await CI and real installation acceptance. Do not merge or re-tag alpha.13 as if this change were published.

## Verified candidate CI (2026-10-28)
PR #37 head `a8d1e83b899b81aae19b8b786b411071561591a7`: all four GitHub workflows completed successfully: [Server CI](https://github.com/gigabytegrove/calden/actions/runs/40713213281), [Calden Local Keyless Tracking](https://github.com/gigabytegrove/calden/actions/runs/40713213392), [Calden Alpha9 Free Local Tracking CI](https://github.com/gigabytegrove/calden/actions/runs/40713213430), and [updater missing-assets regression](https://github.com/gigabytegrove/calden/actions/runs/40713213132). **CI is verified; actual on-host installation, auto-repair under legacy images, and live carrier lookup remain not verified.** No alpha.14 release was created.

## 2026-10-28 engineering delivery — alpha.14 (partial workstream completion)
- Source PR [#37](https://github.com/gigabytegrove/calden/pull/37) and release commit `149d23347455096b9fca31d28ef34e252295ca55` implement feature-gated repair, bounded retries, carrier-check queue preservation during recovery, rescan scheduling, and live Packages readiness UI.
- [Published alpha.14](https://github.com/gigabytegrove/calden/releases/tag/v1.5.0-alpha.14): two Linux update archives, two portable browser/Node tracking runtimes and SHA256SUMS. [Release workflow](https://github.com/gigabytegrove/calden/actions/runs/40716111677) completed **successfully**, including native ARM64 and AMD64 Alpine compatibility, PostgreSQL/web regression, complete-image build and image publication.
- **Still open:** real on-host legacy-image automatic recovery, valid live carrier response for each supported carrier, real Gmail inbox, OAuth onboarding and complete alpha/stable deployment/restore acceptance. This release does not close the workstream.

## UI standardization + tracking history released — 2026-10-28
- **Published:** [Calden v1.5.0-alpha.16](https://github.com/gigabytegrove/calden/releases/tag/v1.5.0-alpha.16), immutable release target `86d763bb0541b0c3002da761de325d8d66b5d8f8`. All five required assets uploaded (AMD64/ARM64 Calden, AMD64/ARM64 repair runtime, SHA256SUMS); full multi-arch Docker image published.
- **Evidence:** [alpha.16 publishing run](https://github.com/gigabytegrove/calden/actions/runs/40735674911) both jobs SUCCESS; [UI implementation PR #45](https://github.com/gigabytegrove/calden/pull/45) seven source CI workflows successful at `471b289509ee6c5ff491337a04b42658c4160bae`.
- **Implemented:** same approved light/dark UI controls across family dashboard, calendar, bills, notifications, settings, integrations, shopping, routines, rewards, and Packages; responsive modal and forms; direct Package Tracking history with paginated carrier/manual provenance, visible latest scan or explicitly no confirmed scan; child-account Package Tracking API authorization fix.
- **Real PostgreSQL regression:** private package history denied to other adults, child access forbidden, shared viewer allowed, pagination of 105 checkpoints correctly returns 100+5 with newest-first sorting.
- **Not yet accepted on actual host:** live tracking events, automatic repair on user's legacy container, Gmail and OAuth email import, Android parity and other existing feature backlog. Keep those workstreams OPEN and distinct from this completed UI/history deliverable.


## Issue #43 — P1: Native Android parity, APK artifacts, widgets and real device acceptance
https://github.com/gigabytegrove/calden/issues/43

Baseline inspected 2026-10-28: Calden alpha/v1.5.0-alpha.13 ea45dceb11ce04211f327024c1b5edc20032d142, public prerelease v1.5.0-alpha.13; stable branch main 969ff5581683d6b599f27a957ad09e0f4ce524bc (tag v1.4.11). Keep alpha isolated from stable and do not promote it by implication.

Companion repo: gigabytegrove/calden-android main a3c76ec5dfaec6ba5024c661a609a5068c203383, VERSION 1.4.8. Repo releases list was empty during audit; README notes existing `dist` APKs are older alpha builds, not evidence of current APK. Preserve distinct Android baseline and approved widget aesthetics. Coordinate with existing Android issue https://github.com/gigabytegrove/calden-android/issues/2 (notifications & widgets) and Calden issue #17 (server notifications).

## Work
- Map every server capability/role/module against the native API/UI and feature registry; no decorative or unsupported screens.
- Full authenticated direct notification delivery and WorkManager reconnection/dedupe/cancellation/quiet hours per existing issues (no mandatory FCM); test OS battery restrictions transparently.
- Widget avatar/status styles: appointment face priority, bills due/allocated/partial/paid/cleared/no-balance, date handling, responsive sizes and immediate refresh where OS permits.
- Native parity for family settings, guardian grants, dashboards, shopping, chores, care modules, routines, meals, privacy and all calendar workflows.
- Test login across proxy/LAN, expiry, account switching, fresh install, reboot, airplane/wifi/cellular, font scaling.
- Produce actual Gradle APK signed/verified by apk signing metadata, hash and package/version. No false 'installable' claim from source/tag.

## Acceptance
Compile + unit/Compose tests + matching server integration + real Android acceptance with verified installable APK and rollback. Preserve original accepted layouts and data.


## Issue #42 — P0: Docker + binary updater + migrations + backup/restore — no hidden runtime gaps
https://github.com/gigabytegrove/calden/issues/42

Baseline inspected 2026-10-28: Calden alpha/v1.5.0-alpha.13 ea45dceb11ce04211f327024c1b5edc20032d142, public prerelease v1.5.0-alpha.13; stable branch main 969ff5581683d6b599f27a957ad09e0f4ce524bc (tag v1.4.11). Keep alpha isolated from stable and do not promote it by implication.

## Confirmed deployment mismatch
The checked-in `docker-compose.dokploy.yml` in alpha13 still builds from GitHub `#main`, whose Dockerfile differs from the published alpha13 full tracking image. The in-app updater replaces the Go server/web, but cannot replace old OS packages. Alpha13 implements rootless runtime repair as a bridge. Reconcile these without changing authorized stable production installation or deleting volumes.

## Requirements
- Clarify stable versus alpha image/pinning/branch, expected update channel, exact target commit and immutable digest.
- Container dependency completeness and secure rootless automatic recovery; Package Tracking disabled never downloads ~0.8GB tracker bundle.
- Preserve all original volumes (PostgreSQL, app data, secrets) through updates/rollbacks, including previously updated legacy base images.
- Runtime preflight and migration/restore compatibility from 1.4.x; no user-operated npm/apk/Docker debugging.
- Full versioned household export and privacy-scoped selective exports; encryption/no plaintext integration secrets.
- Real restore on clean isolated volume: schema, recurrence, permissions, attachments, payments, settings and integration metadata.
- Security review of archive extraction, redirects/checksums, crash-safe promotion, restart, partial download, disk-full and cancellation.
- Release correctness: tested AMD64/ARM64, exact checksums, CI run, real image digest and in-app upgrade/rollback. Never call downloadable source an installed update.

## Acceptance
Exact deployment and installation evidence; rollback simulations and end-to-end restore checks. No stable branch mutation or destructive migration without explicit scope.


## Issue #41 — P1: RecipeCove two-way meal integration and authorized calendar feed synchronization
https://github.com/gigabytegrove/calden/issues/41

Baseline inspected 2026-10-28: Calden alpha/v1.5.0-alpha.13 ea45dceb11ce04211f327024c1b5edc20032d142, public prerelease v1.5.0-alpha.13; stable branch main 969ff5581683d6b599f27a957ad09e0f4ce524bc (tag v1.4.11). Keep alpha isolated from stable and do not promote it by implication.

## Integration baseline
RecipeCove main at 90c95a1a733b6ff44718347c03de7542eb7ab6a9 contains source-candidate docs/CALDEN-MEAL-INTEGRATION.md and server/meal_sync.py. It defines a revocable `meals:sync` key and scoped routes GET status/recipes/meal-plan, POST/PUT/DELETE meal-plan. **Source contract exists, deployment/end-to-end compatibility not established.** Earlier Calden gap audit (Oct 21) cited only `recipes:read`, so that old blocker needs re-verification against newer RecipeCove source and running versions.

## Work
- Coordinate the two repositories without mixing their branding/persistence; RecipeCove remains meal-plan/recipe authority.
- Test scoped key creation/revocation, unauthorized reads/writes, POST idempotency, conflict behavior, concurrent updates, edits from either UI and loss/recovery.
- Persist safe Calden identity/link/snapshot and handle deleted recipes and provider unavailability.
- Build bounded retries and conflict visibility; do not silently overwrite.
- Ingredient-to-shopping preview/confirmation and unit reconciliation.
- Independent subscribed calendar sync with identities/cursors/backoff/error visibility and permission mapping.

## Acceptance
Full Python RecipeCove test suite and Go/PostgreSQL Calden tests on deployed compatible versions, real two-way browser and Android data changes, offline/recovery scenarios, and protected key logging. No invented API or release claim.


## Issue #40 — P1: Finish approved 18-capability family expansion with secure authorization and real operations
https://github.com/gigabytegrove/calden/issues/40

Baseline inspected 2026-10-28: Calden alpha/v1.5.0-alpha.13 ea45dceb11ce04211f327024c1b5edc20032d142, public prerelease v1.5.0-alpha.13; stable branch main 969ff5581683d6b599f27a957ad09e0f4ce524bc (tag v1.4.11). Keep alpha isolated from stable and do not promote it by implication.

Source of requirements: docs/FAMILY-PLATFORM-EXPANSION.md + docs/PRODUCT-DIRECTION.md (additive, not replacing original work). Prior docs/releases/family-expansion-90-percent-gap.md explicitly states this expansion was NOT 90% complete.

## Full scope / outstanding gates
1. Personal dashboards: durable per-user AND device-specific layout and Android synchronization.
2. Child/guardian: delegated approvals, server-side ACL, privacy-safe exports/alerts.
3. Shared/private calendars: resource-granular access and negative tests.
4. Widgets: reorder by keyboard/touch, persisted responsive positions, Android parity.
5. RecipeCove two-way meal planning: tracked separately under integration issue.
6. Chores, rewards, allowances: real evidence/guardian review/concurrent ledger tests.
7. School: student-linked calendar and subscribed ICS, reminder/privacy tests.
8. Shopping/supplies: inventory adjustments, unit/quantity data integrity, ingredient import preview.
9. Maintenance: asset history, service attachments, recurrence/responsibility.
10. Pets: private care data, appointments/vaccine schedules, attachments and reminders.
11. Routines: exceptions, skips, streaks/guardian approval, durable history/real reminders.
12. Adult/child layouts: usability/accessibility and native client parity.
13. Names/icons: canonical stable IDs, validated catalog, web/native parity.
14. Theme presets: per-user overrides and WCAG 2.2 AA responsive contrast.
15. Per-person notification preferences: advance offsets, quiet hours, cross-device verification.
16. Calendar import/sync: see calendar integrity issue.
17. Optional household devices: consent-based real adapter, explicit physical action approvals, logging.
18. Exports/backup: see release/data-portability issue.

## Definition of done
Every exposed module has real backend persistence, API ACLs, usable web UI and native client where approved, migrations, empty/loading/error/success states, recurrence/reminder behavior, accessible navigation from 360px and security/role/integration tests. Disabled modules preserve data. Do not show unimplemented modules as functional toggles. The 18 approved items are cumulative; maintain a checked acceptance matrix with links to commits/tests and real device results.


## Issue #39 — P0: Calendar, recurrence, Google import, bills — data integrity and sync acceptance
https://github.com/gigabytegrove/calden/issues/39

Baseline inspected 2026-10-28: Calden alpha/v1.5.0-alpha.13 ea45dceb11ce04211f327024c1b5edc20032d142, public prerelease v1.5.0-alpha.13; stable branch main 969ff5581683d6b599f27a957ad09e0f4ce524bc (tag v1.4.11). Keep alpha isolated from stable and do not promote it by implication.

## Requirements
- Preserve calendar color identity, member avatar identity, ACLs, timezone/all-day semantics, recurring master and occurrence-specific editing.
- Calendar create/edit/delete, private calendars, import/export ICS and Google migration with explicit mapping; no duplicate or incorrectly shifted appointments after repeated imports.
- Resolve imported Google duplicates only with admin preview, explicit survivor selection, transaction-safe resolution, original association/payment preservation, zero Google source writes. The previously closed issue #16 contains unchecked acceptance criteria; re-audit code before treating closure as verification.
- Build actual incremental subscribed calendar sync with source identity, scopes/permissions, cursors, retries and conflicts; never imply read-only ICS can be written.
- Verify bill due/allocated/partial/paid/cleared/no-balance ledger per occurrence, split payer, advance/follow-up alerts, timezone transitions, deletion/reassignment behavior.

## Acceptance
- PostgreSQL migrations/upgrades and recurring/timezone/DST/all-day regression tests, import repeat/idempotency, duplicate near dates and private data.
- Existing real user data preserved; separate stable/alpha database, dry-run migrations + rollback.
- Web calendar and companion Android parity; explicit user acceptance after real device/integration tests.
- Document code/test evidence for every checklist item, not inferred from closed issues.


## Issue #38 — P0: Package Tracking — real live carrier coverage, user journeys, and self-repair acceptance
https://github.com/gigabytegrove/calden/issues/38

Baseline inspected 2026-10-28: Calden alpha/v1.5.0-alpha.13 ea45dceb11ce04211f327024c1b5edc20032d142, public prerelease v1.5.0-alpha.13; stable branch main 969ff5581683d6b599f27a957ad09e0f4ce524bc (tag v1.4.11). Keep alpha isolated from stable and do not promote it by implication.

## Approved outcome
- Package Tracking remains opt-in; no background downloads/notifications when off.
- Add a shipment using **name + tracking number** only; carrier detection and status updates automatic, approximately every 3 hours.
- Owner can permanently delete, including old archived test records, and re-add same number; private/shared permissions enforced.
- Carrier results must be real, not fabricated, not dead-end links. Investigate UPS/USPS/FedEx/Amazon TBA and several independent keyless public sources, including JS/browser challenges, error classification, repeated failure handling, location/time/ETA extraction.
- No paid AfterShip API, individual developer keys, carrier account signup, or additional tracking service.
- Automatic email importing needs a guided admin/user process: Gmail app-password path exists; full Gmail/Outlook OAuth and other dynamic providers are **not implemented** and must be designed without inventing authorization contracts.
- Missing local runtime must be repaired automatically with verified bundles as an unprivileged process. Root cause must be resolved, not replaced by an instruction to install packages.
- In-app update from old Alpine base to current app must not silently lose runtime dependencies.

## Evidence / current state
Alpha.13 publisher verified non-root AMD64 and ARM64 compatibility and published two updater archives, two recovery bundles and checksums. **Live package checks on actual user shipments, Gmail inbox access, and automatic recovery on the deployed host remain unverified.** Source has package tests, but end-to-end acceptance is not established.
PR #37 fixes unconditional downloading when the feature is disabled; remains unverified at time of creation.

## Acceptance
- A clean isolated alpha install and in-place upgrade from legacy base; real runtime repair, restart resilience, feature disable/enable, disk-space/download failures, checksum failure/rollback.
- Real carrier IDs of each supported family (protect user tracking numbers, capture redacted results), verify status/history/ETA and 3h jobs, manual 2-minute cooldown, repeated failures/recovery.
- Real Gmail test mailbox and provider-specific onboarding; verify no secrets or raw messages in logs.
- Real owner/viewer/child authorization negative tests and destructive data-history tests.
- Go/PostgreSQL + Node/web + Docker end-to-end tests on exact commit and release artifact tests. Do not mark complete from source-contract tests.

## 2026-10-28 engineering delivery — alpha.14 (partial workstream completion)
- Source PR [#37](https://github.com/gigabytegrove/calden/pull/37) and release commit `149d23347455096b9fca31d28ef34e252295ca55` implement feature-gated repair, bounded retries, carrier-check queue preservation during recovery, rescan scheduling, and live Packages readiness UI.
- [Published alpha.14](https://github.com/gigabytegrove/calden/releases/tag/v1.5.0-alpha.14): two Linux update archives, two portable browser/Node tracking runtimes and SHA256SUMS. [Release workflow](https://github.com/gigabytegrove/calden/actions/runs/40716111677) completed **successfully**, including native ARM64 and AMD64 Alpine compatibility, PostgreSQL/web regression, complete-image build and image publication.
- **Still open:** real on-host legacy-image automatic recovery, valid live carrier response for each supported carrier, real Gmail inbox, OAuth onboarding and complete alpha/stable deployment/restore acceptance. This release does not close the workstream.

## UI standardization + tracking history released — 2026-10-28
- **Published:** [Calden v1.5.0-alpha.16](https://github.com/gigabytegrove/calden/releases/tag/v1.5.0-alpha.16), immutable release target `86d763bb0541b0c3002da761de325d8d66b5d8f8`. All five required assets uploaded (AMD64/ARM64 Calden, AMD64/ARM64 repair runtime, SHA256SUMS); full multi-arch Docker image published.
- **Evidence:** [alpha.16 publishing run](https://github.com/gigabytegrove/calden/actions/runs/40735674911) both jobs SUCCESS; [UI implementation PR #45](https://github.com/gigabytegrove/calden/pull/45) seven source CI workflows successful at `471b289509ee6c5ff491337a04b42658c4160bae`.
- **Implemented:** same approved light/dark UI controls across family dashboard, calendar, bills, notifications, settings, integrations, shopping, routines, rewards, and Packages; responsive modal and forms; direct Package Tracking history with paginated carrier/manual provenance, visible latest scan or explicitly no confirmed scan; child-account Package Tracking API authorization fix.
- **Real PostgreSQL regression:** private package history denied to other adults, child access forbidden, shared viewer allowed, pagination of 105 checkpoints correctly returns 100+5 with newest-first sorting.
- **Not yet accepted on actual host:** live tracking events, automatic repair on user's legacy container, Gmail and OAuth email import, Android parity and other existing feature backlog. Keep those workstreams OPEN and distinct from this completed UI/history deliverable.


## Issue #17 — TODO: Complete end-to-end push notifications, reminders, assignments and bill alert integration
https://github.com/gigabytegrove/calden/issues/17

## Scope / existing behavior
Carry forward incomplete notification/assignment requirements from historical releases without reverting existing work. Current README documents persistent in-app assignment notifications, unread/dismissal, per-recipient reminder records, ~15-minute Android sync, and Monita household reminders. That is **not** instant server-to-device push. Audit actual current code first, then implement the missing pieces.

## Server + web acceptance checklist
- [ ] Audit preexisting event/assignment/bill/reminder APIs, notification persistence, migrations, access controls, and historical release/PR work; preserve working behavior.
- [ ] Publish assignment-created, assignment-removed, event-updated, rescheduled and canceled notifications targeted to affected users; no leaks to unassigned/restricted household members.
- [ ] Implement secure per-account device token registration, renewal and revocation plus authenticated notification subscription and server-initiated Android push delivery. Choose/document sustainable delivery mechanism with Android counterpart; never expose provider secrets in clients.
- [ ] Implement idempotent, durable enqueue/delivery, bounded retry and deduplication; handle offline devices, failed tokens, and changes occurring near reminder due time.
- [ ] Keep scheduled appointment/event reminders, bill due/allocated/paid/cleared/outstanding follow-ups, recipient selection, recurring-occurrence handling and cancellation coherent; prevent stale/duplicate alerts.
- [ ] Preserve separate household Monita notifications and prevent inappropriate duplicate personal alerts.
- [ ] Keep read/unread/dismissed notification history and preferences consistent across web and Android; enforce server-side permissions and device ownership.
- [ ] Add migrations and backwards compatibility as needed, API docs, observability/diagnostics, integration tests, and web UI verification.
- [ ] Pair release and test with gigabytegrove/calden-android; do not mark complete from source compilation alone.

Related existing TODO: #16 (Google duplicate resolver). Widget refinement tracked in Android repository.

## PR #45 — Standardize Calden UI across modules and expose full package tracking history
https://github.com/gigabytegrove/calden/pull/45

## Implemented
- Shared light/dark UI surface, form, action, status, focus, modal and mobile contracts across existing Calden modules while preserving approved navigation, branding, colors and household themes.
- Production Tailwind source discovery includes Packages and Meals.
- Package list and package editor expose an explicit **Tracking history** action; separate accessible, refreshed modal shows carrier-verified and manual/email sources distinctly, location/details, timestamps and empty/error states.
- Authorized history API supports pages of 100 with `has_more`/`next_offset`; not silently capped at 100 entries.
- jsdom behavioral tests cover read-only shared viewers and pagination; Server CI now compiles production CSS and runs all `npm run test:web` before real-browser setup.

## Acceptance gates
Go tests, full browser DOM suite, production Tailwind CSS compilation, real Chromium Docker smoke and dark/light/mobile checks. Do not claim production runtime acceptance from CI alone. This branch is **not a release**; alpha.14 is untouched. Outstanding operational issues #38-44 remain open.

## PR #27 — Security: update Calden Go and Node.js build toolchains
https://github.com/gigabytegrove/calden/pull/27

Build-stage security refresh: pin Go 1.27.3 (October 19 crypto/x509 security release) and Node.js 22.23.4 (October 21 security release). Runtime functionality and Go module declarations are intentionally left unchanged. Requires project tests and rebuilding images for all architectures; PR alone does not update installed copies.

## PR #26 — Calden family platform: integrated household modules and personal dashboards
https://github.com/gigabytegrove/calden/pull/26

## Integrated implementation
One cohesive 13-file commit adds five household areas (shopping, school, maintenance, pets, routines), shared/private record ACLs, recurring completion history, administrator feature toggles, per-person dashboard preferences, widget ordering, household themes, names/icons, and browser/Go regression tests.

## Release gating
This is a development preview **not a stable release**. Review `docs/releases/FAMILY_PLATFORM_INTEGRATION_PREVIEW.md` for explicit remaining requirements. Required before merging: Go 1.24 compilation and unit suite, npm browser suite and CSS build, PostgreSQL migration smoke on blank and existing installations, manual browser and Android regression, authorization negative tests, backups/restores and verified container/Dokploy upgrade.

## Preservation
Existing calendar, bill-payment, notifications, updater, backup and RecipeCove product boundaries remain unchanged. Additional approved features such as true RecipeCove two-way sync, guardian controls, allowances, device adapters, and full Android parity remain open.


## Branch reconciliation

PR #45's UI/history deliverable was published in alpha.16 per issue #44; comparison with the published commit 86d763bb0541b0c3002da761de325d8d66b5d8f8 reveals five unique commits touching four package history/scraper files. Preserve branch work/ui-standardization-alpha15 at 1a0e1cf1cba36865941f92035546597e20b77bb7; reconcile those changes before claiming completion. PR #26 household integration branch feature/family-platform-integrated at d2df527a33c31f855fe55d3b0d310342a7c0ba68 has one unique commit and requires reconciliation against later family work. PR #27 security toolchain refresh remains an independent pending security review. No code merged or tests run during this administrative pass.
