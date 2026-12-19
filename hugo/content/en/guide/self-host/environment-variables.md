---
title: Environment Variables
description: Environment variables read by Franklyn components at startup
weight: 10
---

Variables without a default are required; the container fails to start if they are unset.

## Server

### Authentication

| Variable | Default | Description |
|---|---|---|
| `KEYCLOAK_URL` | required | Full Keycloak realm URL used for server-side token verification (e.g. `https://auth.example.org/realms/myrealm`) |

### Database

| Variable | Default | Description |
|---|---|---|
| `DB_USERNAME` | required | PostgreSQL user |
| `DB_PASSWORD` | required | PostgreSQL password |
| `DB_HOST` | required | PostgreSQL host |
| `DB_PORT` | required | PostgreSQL port |
| `DB_DATABASE` | required | PostgreSQL database name |

### Application

| Variable | Default | Description |
|---|---|---|
| `FRANKLYN_PIN_RANGE_MIN` | `1337` | Lower bound for generated session PINs |
| `FRANKLYN_PIN_RANGE_MAX` | `4200` | Upper bound for generated session PINs |
| `FRANKLYN_STORAGE_DIR` | `/var/lib/franklyn` | Directory for all persistent data |
| `FRANKLYN_RETENTION_DAYS` | `30` | Days after an exam ends before its recorded frames and videos are deleted (checked daily at 03:00 Europe/Vienna). Must be at least `1` |

### Storage Alerts

| Variable | Default | Description |
|---|---|---|
| `FRANKLYN_STORAGE_ALERT_RECIPIENTS` | none | Comma-separated addresses that get an email when storage is low; no emails when empty |
| `FRANKLYN_STORAGE_WARN_PERCENT` | `75` | Used space of `FRANKLYN_STORAGE_DIR` in percent from which storage counts as low |
| `FRANKLYN_STORAGE_CRITICAL_PERCENT` | `90` | Used space in percent from which storage counts as critically low |
| `FRANKLYN_STORAGE_ALERT_CRON` | `0 0 3 * * ?` | When the storage is checked, as a [Quartz cron expression](https://www.quartz-scheduler.org/documentation/quartz-2.3.0/tutorials/crontrigger.html) in Europe/Vienna time |
| `FRANKLYN_SMTP_HOST` | `localhost` | SMTP server that sends the emails, e.g. `smtp.gmail.com` |
| `FRANKLYN_SMTP_PORT` | `587` | SMTP port, usually `587` with STARTTLS or `465` with TLS |
| `FRANKLYN_SMTP_START_TLS` | `REQUIRED` | STARTTLS: `DISABLED`, `OPTIONAL` or `REQUIRED`; set `DISABLED` together with `FRANKLYN_SMTP_TLS=true` |
| `FRANKLYN_SMTP_TLS` | `false` | `true` for TLS from the start (port 465) |
| `FRANKLYN_SMTP_USERNAME` | none | SMTP login; no login when empty |
| `FRANKLYN_SMTP_PASSWORD` | none | SMTP password, for Gmail an app password |
| `FRANKLYN_SMTP_FROM` | none | Sender address |
| `FRANKLYN_GRAPH_TENANT_ID` | none | Directory (tenant) ID of the Entra app; when the Graph app is set, emails go through Microsoft Graph instead of SMTP (for Microsoft 365 mailboxes without SMTP login) |
| `FRANKLYN_GRAPH_CLIENT_ID` | none | Application (client) ID of that app |
| `FRANKLYN_GRAPH_REFRESH_TOKEN` | none | Refresh token from `scripts/GraphLogin.java`; only read while `FRANKLYN_STORAGE_DIR/graph-refresh-token` does not exist |

## Proctor

| Variable | Default | Description |
|---|---|---|
| `KEYCLOAK_HOST` | required | Keycloak base URL served to the browser — no realm path (e.g. `https://auth.example.org`). Host must match `KEYCLOAK_URL`. |
| `KEYCLOAK_REALM` | required | Keycloak realm |
| `KEYCLOAK_CLIENT_ID` | required | Keycloak client ID for the Proctor SPA |
| `FRANKLYN_TELEMETRY` | `false` | When `true`, Proctor sends error reports to the Franklyn team. This helps us find and fix bugs faster. No personally identifiable data beyond your Keycloak user ID and role is sent. |
