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

After that, in the new app, set **Authentication → Allow public client flows** to **Yes**.

Copy the **Application (client) ID** and the **Directory (tenant) ID** from the app's Overview page.

## 2. Sign in once

You need a computer with a browser and Java 11 or newer.

Download the sign-in script and run it with the two IDs from step 1:

```shell
curl -O https://raw.githubusercontent.com/2526-4ahitm-itp/2526-4ahitm-franklyn/main/scripts/GraphLogin.java
java GraphLogin.java <tenant-id> <client-id>
```

Open the printed link in the browser on the same computer, sign in with the mailbox that should send the alerts and accept the permissions `Mail.Send` and `offline_access`. The script then prints `FRANKLYN_GRAPH_REFRESH_TOKEN=...`.

If Microsoft says an admin has to approve the app, ask an admin of your tenant to grant consent under **API permissions** of the app (Microsoft Graph, delegated: `Mail.Send`, `offline_access`).

## 3. Configure the server

Add these variables to the server's environment, e.g. the `.env` file of your Docker Compose setup:

```shell
FRANKLYN_STORAGE_ALERT_RECIPIENTS=admin@example.org
FRANKLYN_MAIL_TRANSPORT=graph
FRANKLYN_GRAPH_TENANT_ID=<tenant-id>
FRANKLYN_GRAPH_CLIENT_ID=<client-id>
FRANKLYN_GRAPH_REFRESH_TOKEN=<token>
```

Restart the server. On every check it gets a new token from Microsoft and saves it to `FRANKLYN_STORAGE_DIR/graph-refresh-token`.

`FRANKLYN_GRAPH_REFRESH_TOKEN` is only used on the first start, while `graph-refresh-token` does not exist yet. After that the server only uses the saved file, and changing the variable has no effect until the file is deleted.

If the token stops working, for example after a password change of the mailbox or when the server was off for more than 90 days, run step 2 again, set the new token and delete `graph-refresh-token`.
