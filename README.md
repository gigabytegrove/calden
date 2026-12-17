<p align="center">
  <img src="web/calden-logo-official.webp" alt="Calden" width="520">
</p>

[RecipeCove meal planning](docs/releases/recipecove-meal-integration-candidate.md) is implemented in unreleased development source as an optional family integration. Calden reads and updates RecipeCove's authoritative meal schedule through a server-side key.

<h1 align="center">Calden</h1>


<!-- GIGABYTE GROVE REPOSITORY BADGES START -->
<p align="center">
  <a href="https://github.com/gigabytegrove/calden"><img alt="GitHub repository" src="https://img.shields.io/badge/GitHub-Repository-181717?logo=github&logoColor=white"></a>
  <a href="https://github.com/gigabytegrove/calden/stargazers"><img alt="GitHub stars" src="https://img.shields.io/github/stars/gigabytegrove/calden?style=flat&label=Stars&logo=github"></a>
  <a href="https://github.com/gigabytegrove/calden/issues"><img alt="Issues" src="https://img.shields.io/badge/Issues-View-555555?logo=github"></a>
  <a href="https://github.com/gigabytegrove/calden/releases"><img alt="Releases" src="https://img.shields.io/badge/Releases-View-555555?logo=github"></a>
  <a href="https://paypal.me/gigabytegrove"><img alt="Donate via PayPal" src="https://img.shields.io/badge/Donate-PayPal-0070BA?logo=paypal&logoColor=white"></a>
</p>
<p align="center">
  <a href="https://github.com/gigabytegrove/calden">Repository</a> · <a href="https://github.com/gigabytegrove/calden/stargazers">Stars</a> · <a href="https://github.com/gigabytegrove/calden/issues">Issues</a> · <a href="https://github.com/gigabytegrove/calden/releases">Releases</a> · <a href="https://paypal.me/gigabytegrove">Donate via PayPal</a>
</p>
<!-- GIGABYTE GROVE REPOSITORY BADGES END -->

<p align="center"><strong>A family calendar and scheduling system you control.</strong></p>

Calden is a self-hosted family calendar built for normal people, not calendar administrators. It keeps household schedules in one place, makes it obvious which calendar an event belongs to, and shows exactly who an event is assigned to.

A calendar has its own color. A person has their own identity. The two never compete with each other.

Calden 1.2.0 is the first stable release. Development continues on the existing web application, with compatible in-place updates.

## Unreleased family expansion development

The approved family platform expansion is now being implemented on the existing application. A development candidate adds personal dashboard configuration and household shopping lists with shared/private access, persistent items, feature visibility and a responsive browser interface. A subsequent integrated candidate adds editable recurring family routines, per-person checklist completion and archived history; see [Family Routines candidate notes](docs/releases/family-routines-candidate.md). A further development candidate adds manager-approved chore points, a reward catalog with redemption history, and recorded recurring allowances; see [Rewards and Allowances candidate notes](docs/releases/family-rewards-candidate.md). The family-safety candidate adds explicitly restricted child accounts, assigned guardians, server-side feature permissions and child-specific layouts; see [Child and Guardian candidate notes](docs/releases/family-children-candidate.md). More recent candidate commits implement [school, home upkeep and pet care](docs/releases/family-care-candidate.md), [household appearance](docs/releases/family-appearance-candidate.md) and [personal notification delivery preferences](docs/releases/personal-notification-preferences-candidate.md). An additional development candidate adds configurable [advance school, maintenance and pet reminders](docs/releases/family-care-reminders-candidate.md) using the existing notification pipeline (migration 040). See the [90%-target gap audit](docs/releases/family-expansion-90-percent-gap.md) for remaining unimplemented requirements and unverified acceptance gates. **These changes are not part of the 1.4.8 stable release and are not yet production accepted.** See [implementation and acceptance notes](docs/releases/family-home-shopping-candidate.md) and [the full approved scope](docs/FAMILY-PLATFORM-EXPANSION.md). Android parity, integration tests and remaining family modules are still required before announcing the full expansion as released.

## Automatic package discovery candidate

See [Package Tracking and USPS Informed Delivery](docs/PACKAGE_TRACKING.md) for the opt-in mailbox and optional tracking-provider configuration in 2.0.6.

## Product direction

The approved product scope, implementation priorities, and compatibility boundaries are documented in [Product Direction](docs/PRODUCT-DIRECTION.md). Proposed capabilities are not represented as released until implemented and tested.

## What Calden does

Calden gives a household one shared place to manage schedules without forcing every calendar to be shared with everybody.

You can use it to:

- create separate calendars for things like Family, Bills, School, Work, Appointments, Birthdays, and Vacations
- choose exactly who can see each calendar
- choose exactly who can make changes to each calendar
- assign an event to one or more people
- tell who is responsible for an event by looking at the person's icon
- tell which calendar an event belongs to by looking at the event color
- give people their own sign-in
- use reminder records for personal-device notifications
- send household-wide reminders through Monita
- use Calden from a browser on desktop, tablet, or phone
- use the same Calden server/API as the foundation for the upcoming mobile app

## How Calden is organized

Calden follows three simple rules:

**Calendar = where the event belongs**

The calendar decides the event color.

**Person = who the event belongs to**

The assigned person's icon or initials appear with the event.

**Reminder = how people are notified**

Personal reminders can stay on the person's phone. Household reminders can be sent through Monita.

For example, a green **Bills** calendar can contain an Internet Bill assigned to Alex and an Electric Bill assigned to Jordan. Both events stay green because they belong to Bills, while the person icon shows who is responsible for each one. Calendar bill status markers show allocated, paid, and cleared bills at a glance. Bill activity is tracked per occurrence: funds can be marked **Allocated** when money is moved into a bill-pay account, then **Paid** when the withdrawal actually happens, and **Cleared** after it settles. A month can also have no balance or several split/partial payments, each with its actual payer, payment date, and cleared date. Calden creates an end-of-day bill follow-up for open bills so the assigned payer can confirm the autopay came out.

## Current features

The current development build includes:

- guided first-run setup wizard
- automatic persistent database credential generation
- family name and time-zone setup
- starter calendar selection
- multiple user accounts
- administrator, family member, and restricted member account types
- multiple calendars
- Bill Pay calendars with expected amount, assigned payer, allocated-funds tracking, no-balance months, partial/split payments, actual payer, payment date, cleared state, end-of-day payment follow-ups, and household breakdowns
- calendar colors
- calendar visibility controls
- calendar editing permissions
- typed destructive deletion of calendars that still contain events
- permanent category deletion; events using a deleted category become uncategorized
- multi-person event assignment
- persistent assignment notifications and whole-family event alerts
- optional live browser notifications with unread inbox badges
- event creation
- event editing
- event deletion
- event notes and locations
- real 1 Day, 7 Day, 14 Day, and 30 Day calendar views
- recurring events with single-occurrence changes
- standard iCalendar import/export
- Google Calendar ZIP migration with preview and explicit mapping, plus an in-place repair tool for duplicate Google-imported event rows already stored in Calden
- profile images for family members
- personal-device reminder records
- Monita household reminder records
- Monita connection settings
- Monita test notifications
- background Monita reminder delivery
- reminder delivery retry tracking
- Tailwind CSS v4-backed responsive web interface with a polished application shell
- PostgreSQL storage
- automatic database migrations
- Docker deployment
- health checks

Calden is being developed as a rolling product. Features are being added to the working application rather than held for a future rewrite.

The production web bundle is built with Tailwind CSS v4. Docker and release builds compile it automatically. For direct source development outside Docker, run:

```bash
npm install
npm run build:css
```

## Single-container Docker deployment

Calden 2.0.5 packages the Go application and PostgreSQL 17 in one container. PostgreSQL listens only on 127.0.0.1 inside the container. No companion database or credential initialization service is required. The application, database and generated database password use separate persistent volumes. Keeping credentials outside application backups prevents a restore from overwriting the database password.

**Existing installations:** Do not redeploy an old multi-container installation with the new Compose file without migrating its database and credentials. Preserve the original database and application volumes and the original password. See [single-container migration notes](docs/releases/v2.0.5.md).

For a fresh source installation:

```bash
git clone https://github.com/gigabytegrove/calden.git
cd calden
docker compose up -d --build
```

Open http://YOUR-SERVER-IP:8787 and complete the guided setup. The example and Dokploy Raw Compose files also define only one service. Use the release image only after its qualification and publication.

## Updating and backups

The built-in updater updates the application runtime, not the Docker image or Compose topology. Container architecture changes require a qualified Docker redeployment. Retain all three persistent volumes, and never use a volume-removing Compose down command during an update. The application backup contains a PostgreSQL logical dump and application data. Keep off-host copies. For existing installations, retain the legacy credentials until the migration is verified.

## Monita reminders

Calden can use Monita for household-wide reminders.

In Calden:

1. Open **Manage**
2. Find **Monita**
3. Enter the Monita server address
4. Enter the token Calden should use
5. Choose the default channel
6. Turn on Monita reminders
7. Send a test

An event can then have both:

- a personal phone reminder
- a family reminder through Monita

These are separate on purpose. The person responsible for an event can get a private phone reminder while the rest of the household still receives the system-wide reminder.

If Monita is unavailable when a system reminder is due, Calden records the failed delivery and retries it instead of taking the calendar offline.

## Mobile app

The native Android application is developed in [gigabytegrove/calden-android](https://github.com/gigabytegrove/calden-android) alongside this server. Calden 1.3.6 supports Android's home-screen calendar and agenda widgets, date-aware quick event creation, per-user week start preferences, the Planner role, confirmations, and the per-user notification inbox.

Android source version 1.3.6 is available. APK builds must be compiled and signature-verified before installation; the presence of source or a tag alone does not prove that an APK is ready.

## Ports and storage

The application listens on 8787. Set CALDEN_PORT to change the published host port. PostgreSQL listens on internal loopback port 5432; do not publish it.

Persistent volumes:

- calden-data: application data
- calden-secrets: generated database credentials, separate from restorable application data
- calden-db: PostgreSQL 17 cluster, mounted outside the application data directory

## Reverse proxy and HTTPS

If Calden is exposed outside your home network, put it behind an HTTPS reverse proxy.

Forward the proxy to:

```text
http://CALDEN-SERVER:8787
```

or to whichever host port you selected with `CALDEN_PORT`.

Calden does not require a special URL path. Hosting it at the root of a hostname is the simplest setup, for example:

```text
https://calendar.example.com
```

## Health check

Calden exposes:

```text
/api/health
```

A healthy server returns an `ok` response and the running version.

Docker Compose uses this endpoint to confirm that the application is responding.

## Environment settings

No settings are required for a fresh Docker deployment. CALDEN_DB_NAME and CALDEN_DB_USER default to calden; CALDEN_DB_PASSWORD is an optional first-initialization override. CALDEN_DB_PASSWORD_FILE can point to a preserved credential file when migrating. Do not set an external CALDEN_DB_HOST or CALDEN_DATABASE_URL for the self-contained image. Preserve the original database name and user during migration.

For startup troubleshooting use docker compose logs calden. Both PostgreSQL and application logs appear in the same container.

## Project layout

```text
calden/
├── cmd/                 Calden server entry point
├── internal/            Server, storage, reminder, and integration code
├── web/                 Calden web interface
├── Dockerfile
├── compose.yaml
├── docker-compose.example.yml
└── docker-compose.dokploy.yml
```

## License

Calden is under active development. The repository's license file governs redistribution and use.

## Navigable URLs and update caching

Main pages have real paths (`/calendar`, `/bills`, `/agenda`, `/people`, `/settings`), and individual events and bills can be linked as `/events/{id}?at={occurrence}` and `/bills/{id}?at={occurrence}`. The event details dialog has **Copy link**. Browser Back/Forward and deep links after login restore the view, subject to each account's permissions. Calden now serves all static UI files with no-store headers and compares the running version against the browser shell so a completed update automatically refreshes the interface without Ctrl+F5.

## Calendar, agenda and household reminders (1.2.0)

Bill Pay calendar entries use a gold hourglass for allocated funds and one green check for paid or cleared bills. Bill rows show payer avatars when available, not long payment-state labels. Event assignee avatars are unchanged. On wider screens the day/week timeline adapts to viewport height; dense and smaller displays may still scroll.

Agenda defaults to upcoming 30 days, with 7, 14, 30 and 90 day windows plus type and calendar filtering. Notification inbox entries may be dismissed per household user; unread flags and dismissal are separate.

Personal phone reminders can target one named member independent of the event's assignees. An empty reminder recipient targets the event assignees, or the whole household for unassigned events. The Android app must be updated and signed into that person's account to schedule local notifications; it synchronizes in the background approximately every 15 minutes subject to Android restrictions. This is device-scheduled notification delivery, not immediate Firebase server push. For events created shortly before reminder time, a phone that has not yet synced may miss that reminder. Exact alarm permission can improve timeliness where granted.

## Settings and updater (1.2.1)

Integrations, Updates and Backups are now Settings subpages at `/settings/integrations`, `/settings/updates`, and `/settings/backups`. Previous direct links continue to resolve. While an update is running, progress is visible; after completion, Calden shows the result and moves the completed steps into a collapsed activity history. Allocated bills show a high-contrast warning-gold badge with a dark monochrome hourglass.

## 1.2.2 Settings stability

Fix an incorrect Settings pane selector that could prevent Calden from loading in the initial 1.2.1 publishing attempt. Install 1.2.2, not the earlier 1.2.1 tag.

## Tasks & Chores and live sync (1.3.8)

Household administrators may enable **Tasks & Chores** from Settings → Household.
The feature starts disabled on existing installations. Turning it off hides the
section without deleting assignments. Household administrators and Planners can
assign chores; assigned members can mark Pending, In progress, or Done.

Server changes to events, calendars, bills and chores now invalidate connected
Android app/widget caches through the authenticated Calden WebSocket, without
sharing private event data. Clients also catch up through REST when reconnecting.
Android's battery and background limits may delay updates when the direct
connection is not running.

The Android 1.3.8 source also adds a **30-day calendar-only widget**, a native
Tasks & Chores screen, and confirmation/error messaging for event saving.

## Tasks & Chores and device inventory (1.4.1)

Tasks & Chores supports recurring household work (daily, weekly, every two weeks, monthly or yearly), optional end dates, multiple assignees, and independent per-occurrence completion for each person. Existing chores migrate in place. Admins can hide Bills and Agenda in Settings → Household without deleting any data. Administrators can review registered devices and their owners under People; individual users still control their own devices from Settings → My devices. See [1.4.1 release notes](docs/releases/v1.4.1.md).

## Appointment date reliability (1.4.3)

Calden keeps the selected civil date intact when opening an event from a calendar date, confirms the PostgreSQL start and end timestamps after creation or updates (including recurring occurrence edits), and navigates to the saved date. The Notifications inbox explicitly identifies its timestamp as **Notified** rather than the appointment date. The January 13, 2027 test case is included in automated browser and API regression tests. See [1.4.3 release notes](docs/releases/v1.4.3.md).

## Getting started as a family

New to Calden? See the [simple family quick-start guide](docs/FAMILY_QUICK_START.md). It explains setup, appointments, calendars, permissions, notifications and updates without technical jargon.

## Calden 1.4.4

This update gives Calden consistent spelling throughout the website and clearer first-time instructions. Your calendars and appointments are not changed. See the [1.4.4 release notes](docs/releases/v1.4.4.md) and the [family quick-start guide](docs/FAMILY_QUICK_START.md).

## Calden 1.4.5 — Optional Features

Household administrators can open **Settings → Optional Features** to independently turn Bills, Agenda, Tasks and Chores on or off for everyone. Calden saves each switch automatically and never deletes the feature's existing data when it is disabled. [Read the 1.4.5 release notes](docs/releases/v1.4.5.md).

## Calden 1.4.6

Fixes the Tasks and Chores navigation icon disappearing when household feature switches change. The labels still reflect what your family has enabled; your saved information is unaffected. [Read the 1.4.6 notes](docs/releases/v1.4.6.md).

## Calden 1.4.7 — Clearer buttons and payment history

Bill payment records now show properly spaced **Mark cleared**, **Edit**, and **Delete** buttons instead of crowded text links. The payment history displays cleanly on narrow screens, and deleting a saved backup now uses a clearly marked button too. No data or payment behavior has changed. [Read the family-friendly release notes](docs/releases/v1.4.7.md).

## Support Gigabyte Grove

If this project is useful to you, you can support ongoing Gigabyte Grove development with an optional [PayPal donation](https://paypal.me/gigabytegrove). Donations are appreciated but never required to use this repository.
