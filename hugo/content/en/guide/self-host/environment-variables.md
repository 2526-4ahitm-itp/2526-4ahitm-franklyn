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
| `FRANKLYN_STORAGE_ALERT_RECIPIENTS` | empty | Email addresses that get storage alerts, separated by commas. If this is empty and `FRANKLYN_DISCORD_ENABLED` is `false`, the storage is not checked |
| `FRANKLYN_STORAGE_WARN_PERCENT` | `75` | From this percentage of used storage, each check sends a "storage low" email |
| `FRANKLYN_STORAGE_CRITICAL_PERCENT` | `90` | From this percentage, each check sends a "storage critically low" email instead. Only one email is sent per check |
| `FRANKLYN_STORAGE_ALERT_CRON` | `0 0 3 * * ?` | When the storage is checked, as a [Quartz cron expression](https://www.quartz-scheduler.org/documentation/quartz-2.3.0/tutorials/crontrigger.html) in Vienna time. The default is daily at 03:00 |
| `FRANKLYN_MAIL_TRANSPORT` | empty | How the emails are sent: `smtp` for a mail server, `graph` for a Microsoft 365 mailbox, see [Email via Microsoft 365](../microsoft-365-email). Required when `FRANKLYN_STORAGE_ALERT_RECIPIENTS` is set |
| `FRANKLYN_SMTP_HOST` | empty | Mail server, e.g. `smtp.gmail.com`. Required for `smtp` |
| `FRANKLYN_SMTP_PORT` | `587` | Port of the mail server |
| `FRANKLYN_SMTP_START_TLS` | `REQUIRED` | Whether the connection is encrypted after connecting: `DISABLED`, `OPTIONAL` or `REQUIRED`. Port 587 needs `REQUIRED` |
| `FRANKLYN_SMTP_TLS` | `false` | Set to `true` to encrypt from the start, as port 465 needs. Then set `FRANKLYN_SMTP_START_TLS` to `DISABLED` |
| `FRANKLYN_SMTP_USERNAME` | empty | User name for signing in to the mail server. Leave empty if the server needs no sign-in |
| `FRANKLYN_SMTP_PASSWORD` | empty | Password for signing in. For Gmail, use an [app password](https://support.google.com/accounts/answer/185833) |
| `FRANKLYN_SMTP_FROM` | empty | Address the emails are sent from |
| `FRANKLYN_GRAPH_TENANT_ID` | empty | Directory (tenant) ID of the Entra app. Required for `graph` |
| `FRANKLYN_GRAPH_CLIENT_ID` | empty | Application (client) ID of the Entra app. Required for `graph` |
| `FRANKLYN_GRAPH_REFRESH_TOKEN` | empty | Token printed by the sign-in script, see [Email via Microsoft 365](../microsoft-365-email). Only used on the first start, after that the server keeps a newer one in `FRANKLYN_STORAGE_DIR/graph-refresh-token` |
| `FRANKLYN_DISCORD_ENABLED` | `false` | Set to `true` to also send the storage alerts to Discord, with or without email |
| `FRANKLYN_DISCORD_WEBHOOK_URL` | empty | Discord webhook that gets the alerts. Required when `FRANKLYN_DISCORD_ENABLED` is `true`. Create it in Discord under **Server Settings → Integrations → Webhooks → New Webhook → Copy Webhook URL** |

Example for Gmail:

```shell
FRANKLYN_STORAGE_ALERT_RECIPIENTS=admin@example.org
FRANKLYN_MAIL_TRANSPORT=smtp
FRANKLYN_SMTP_HOST=smtp.gmail.com
FRANKLYN_SMTP_USERNAME=alerts@gmail.com
FRANKLYN_SMTP_PASSWORD=<app password>
FRANKLYN_SMTP_FROM=alerts@gmail.com
```

## Proctor

| Variable | Default | Description |
|---|---|---|
| `KEYCLOAK_HOST` | required | Keycloak base URL served to the browser — no realm path (e.g. `https://auth.example.org`). Host must match `KEYCLOAK_URL`. |
| `KEYCLOAK_REALM` | required | Keycloak realm |
| `KEYCLOAK_CLIENT_ID` | required | Keycloak client ID for the Proctor SPA |
| `FRANKLYN_TELEMETRY` | `false` | When `true`, Proctor sends error reports to the Franklyn team. This helps us find and fix bugs faster. No personally identifiable data beyond your Keycloak user ID and role is sent. |
