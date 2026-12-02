---
title: Windows
description: Install Franklyn Sentinel on Windows 11
weight: 1
---

## 1. Install

Download the installer, double-click it and follow the installation wizard.

<div class="download-button">{{< hextra/hero-button text="Download for Windows" link="https://github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/releases/latest/download/franklyn-sentinel-x86_64-windows-setup.exe" >}}</div>
<div class="download-button">{{< hextra/hero-button text="Download for Windows on ARM" link="https://github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/releases/latest/download/franklyn-sentinel-aarch64-windows-setup.exe" >}}</div>

{{< callout type="warning" >}}
If a Windows Security Alert appears, press "More info" and "Run anyway".
{{< /callout >}}

## 2. Join an exam

Open a terminal and run:

```shell
franklyn join <pin>
```

## Update

Download and run the installer again.

## Uninstall

Open **Settings → Apps → Installed apps**, find **Franklyn**, click **⋯** and choose **Uninstall**. This also removes `franklyn` from your `PATH`.
