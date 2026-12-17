# Automatic package tracking and USPS Informed Delivery

Calden's package feature is opt-in under Settings → Optional Features. This candidate extends the existing package screen and calendar overlays on the Calden 2.0.5 single-container and persistent-session baseline. It adds migrations 052–055 after migration 051 (persistent sessions). It does not create extra calendar events or require another service.

## Connect

1. Enable Package Tracking in administration settings.
2. In Packages → Connect & import, choose UPS, FedEx, USPS and/or Amazon Logistics. Sign into UPS My Choice, FedEx Delivery Manager and USPS Informed Delivery on their official websites and enable email notifications to a mailbox you control. Calden does not ask for carrier passwords.
3. Connect one or more of these independent sources for your account: Gmail OAuth, Microsoft OAuth, administrator-approved IMAP (including Gmail app passwords), an optional trusted mail gateway, or manual RFC822 import. There is one connection per mailbox provider type per Calden user. Each adult may connect their own accounts independently.
4. For USPS, enable **Save private USPS digest images for 30 days** if desired. Embedded JPEG/PNG images in Informed Delivery daily digest emails are decoded, dimension-limited, re-encoded as JPEG and encrypted in the existing PostgreSQL database. Remote image links are never fetched. Digests with no embedded scans will not produce previews. Marketing graphics included in a digest may also appear; images are not guaranteed to be envelope scans. Disable the setting or use Clear previews to erase them. Previews are private to the owner, including from other admins, and not included in public calendar overlays.
5. Check now queues a mailbox check; Refresh status shows the latest result. The worker runs within Calden, generally every five minutes. Initial scanning looks back up to 30 days and processes bounded batches, not necessarily every email on the first check. Existing mailbox cursors are preserved.

Delivery confirmation images are separately opt-in. For an explicitly delivered, single-shipment carrier email, embedded JPEG/PNG attachments may be saved privately for up to 30 days and viewed in package details. They are not verified proof of delivery and may include marketing graphics. Remote image links are never fetched; disabling the setting removes stored images.

## Google OAuth (administrator configuration)
- Enable Gmail API for your Google Cloud project and configure OAuth consent.
- Create a **Web application** OAuth client. Register the exact Calden HTTPS callback URL: `https://your-calden-host/api/packages/gmail/callback`.
- Settings → Integrations → Gmail: enter client ID, client secret and registered URI, then enable. Each user connects in Packages.
- Calden uses OAuth authorization code with PKCE S256, browser-bound state, and offline access. Tokens are encrypted and refreshed silently. The Gmail API permission is `https://www.googleapis.com/auth/gmail.readonly`; it does not grant mail send or modify access. Google's restricted-scope consent, testing-mode refresh-token duration, verification and organization policies may apply. See [Google Gmail scopes](https://developers.google.com/workspace/gmail/api/auth/scopes) and [Google web-server OAuth](https://developers.google.com/identity/protocols/oauth2/web-server).
- Disconnect deletes local token state; users can independently revoke consent in their Google account.

## Microsoft OAuth and IMAP
- Microsoft existing delegated Graph `Mail.Read` / `offline_access` workflow is retained. Register `https://your-calden-host/api/packages/microsoft/callback` for the Entra web application.
- Custom IMAP hosts still require `CALDEN_PACKAGE_IMAP_ALLOWED_HOSTS` set by the operator; all connections require verified TLS on TCP 993. Gmail app passwords remain an alternative where permitted.
- IMAP uses read-only EXAMINE, UID SEARCH and BODY.PEEK; the Graph and Gmail APIs use read-only permissions. No mail is sent, deleted, or marked read.
- Each raw message is limited to 2 MiB. Original mail and arbitrary attachments are not retained. Malformed/oversized messages can be skipped by the scanner.

## How shipments are updated

Tracking numbers are discovered and deduplicated by owner, carrier and tracking ID. New imported shipments are private by default. UPS 1Z, USPS numeric/international, FedEx numeric and Amazon TBA IDs are recognized. A matching carrier sender domain, a dated message, one unambiguous tracking ID and explicit subject status or date hint are required to update an existing email-maintained shipment. Email data is unverified: From headers are not authentication. An older email, duplicate observation, shared digest or non-carrier sender cannot overwrite status. Manual and provider-maintained records are protected from subsequent emails; archived records are protected. Delivered shipments stop updating. Manual tracking and carrier links remain available.

Date changes automatically move the existing calendar overlay. Notifications for out-for-delivery, delivered and exceptions enter the existing personal alerts and push pipeline, subject to account preference. Notification text contains no mail scan, address or tracking number. The existing Android package list and calendar overlay use the same shipment API. Optional Monita alerts can be enabled by each member in Connect & import when the administrator has configured Monita; the selected channel may be shared. Only generic status text is sent. The durable in-container outbox attempts delivery once (uncertain network outcomes are not retried to avoid duplicate alerts); Calden personal notifications remain independent. Pending entries older than 24 hours are not sent, and records expire after seven days.

## Optional Ship24 tracking
1. An administrator can use Settings → Integrations → Ship24 tracking API to store their own API key encrypted in Calden. The feature does not require a key or subscription unless enabled.
2. Each user must explicitly opt in to sending tracking numbers and the declared carrier to Ship24 in Packages → Connect & import. Only UPS, FedEx and USPS are sent. Other household members' opt-in is independent.
3. Calden uses the documented per-shipment `POST https://api.ship24.com/public/v1/trackers/track` endpoint, with a stable client tracker ID and explicit courier code. It polls eligible active shipments at roughly 30-minute intervals, bounded by the worker batch size. Pending results do not replace known status; manual non-unknown status is not overridden. Provider results and errors are distinguishable in the UI. A paid plan, quota or overage may apply; monitor usage in the Ship24 dashboard. Disable either the admin integration or member preference to stop further polling.
4. An API error does not delete a shipment. The package retains its previous status; the provider will retry. Existing provider trackers are not deleted from Ship24 when a Calden member disconnects.
5. [Ship24 official reference](https://docs.ship24.com/tracking-api-reference/) and [per-shipment usage](https://docs.ship24.com/quotas).

## What is not a carrier API
UPS My Choice, FedEx Delivery Manager and USPS Informed Delivery do not have a verified public delegated consumer account linking interface suitable for this implementation. Calden uses the carrier emails for shipment discovery and optional Ship24 for tracking-number enrichment. It does not scrape authenticated carrier dashboards, request carrier logins, or use undocumented endpoints. USPS's digest can include outbound as well as inbound packages; package direction is not automatically inferred.

## Deployment and qualification
Candidate version: 2.0.6. Branch: `feature/automatic-package-mail-20261217`, based on the web-fixed single-container 2.0.5 branch. Existing deployment volumes and persistent-session migration must remain intact. Build with the repository Dockerfile, not the older multi-container main branch. On an already migrated 2.0.5 deployment, use the same container configuration, volumes, database and secrets, changing only the image. Back up the current database and /data before attempting an upgrade; do not remove volumes. Test against a disposable copy first. No production release or automatic update has been published by this candidate.

```bash
go test ./...
go vet ./...
npm install --no-audit --no-fund --ignore-scripts
npm run test:web
CALDEN_TEST_DATABASE_URL='postgres://user:password@127.0.0.1:5432/isolated_db?sslmode=disable' go test ./internal/api -run TestPackageDatabaseIntegration -count=1 -v
docker build -t calden:2.0.6 .
```

The PostgreSQL integration tests require a disposable database and must never be pointed at production.
