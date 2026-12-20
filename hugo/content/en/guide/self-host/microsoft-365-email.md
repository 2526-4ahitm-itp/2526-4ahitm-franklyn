---
title: Email via Microsoft 365
description: Send storage alerts from a Microsoft 365 mailbox
weight: 20
---

Microsoft 365 mailboxes usually cannot sign in over SMTP. In that case the server sends the alerts through Microsoft Graph, signed in as the mailbox.

## 1. Register an app

In the [Entra admin center](https://entra.microsoft.com), open **App registrations → New registration**:

- **Name:** e.g. `Franklyn Storage Alerts`
- **Supported account types:** Accounts in this organizational directory only
- **Redirect URI:** platform **Public client/native (mobile & desktop)**, URI `http://localhost:8400`

After that, in the new app:

- **API permissions → Add a permission → Microsoft Graph → Delegated permissions:** add `Mail.Send` and `offline_access`
- **Authentication → Allow public client flows:** Yes

Note the **Application (client) ID** and the **Directory (tenant) ID** from the app's Overview page.

## 2. Sign in once

On a computer with a browser and Java 11 or newer, run in the repository:

```shell
java scripts/GraphLogin.java <tenant-id> <client-id>
```

Open the printed link, sign in with the mailbox that should send the alerts and accept. The script then prints `FRANKLYN_GRAPH_REFRESH_TOKEN=...`.

{{< callout type="warning" >}}
This token lets anyone send email as the mailbox. Keep it out of the repository and chat messages.
{{< /callout >}}

## 3. Configure the server

```shell
FRANKLYN_STORAGE_ALERT_RECIPIENTS=admin@example.org
FRANKLYN_MAIL_TRANSPORT=graph
FRANKLYN_GRAPH_TENANT_ID=<tenant-id>
FRANKLYN_GRAPH_CLIENT_ID=<client-id>
FRANKLYN_GRAPH_REFRESH_TOKEN=<token>
```

Restart the server. On every check it gets a new token from Microsoft and saves it to `FRANKLYN_STORAGE_DIR/graph-refresh-token`.

If the token stops working, for example after a password change or after 90 days without a check, run step 2 again, set the new token and delete `graph-refresh-token`.
