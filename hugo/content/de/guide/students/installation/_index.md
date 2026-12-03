---
title: Installation
description: Franklyn Sentinel auf deinem Computer installieren
weight: 10
---

Wähle dein System.

## Schul-PC

### Windows

<div class="download-button">{{< hextra/hero-button text="Download für Windows" link="https://github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/releases/latest/download/franklyn-sentinel-x86_64-windows-setup.exe" >}}</div>
<div class="download-button">{{< hextra/hero-button text="Download für Windows on ARM" link="https://github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/releases/latest/download/franklyn-sentinel-aarch64-windows-setup.exe" >}}</div>

### Linux und macOS

Kein `sudo` nötig.

```shell
curl -fsSL https://franklyn.htl-leonding.ac.at/scripts/sentinel-install.sh | bash
```

## Windows und macOS

{{< cards >}}
{{< card link="windows" title="Windows" icon="desktop-computer" subtitle="Windows 11" >}}
{{< card link="macos" title="macOS" icon="desktop-computer" subtitle="Apple Silicon, macOS 14 oder neuer" >}}
{{< /cards >}}

## Linux

{{< cards >}}
{{< card link="debian" title="Ubuntu / Debian" icon="terminal" subtitle="Ubuntu, Kubuntu, Debian, Linux Mint, MX Linux, Pop!_OS, Zorin OS" >}}
{{< card link="fedora" title="Fedora" icon="terminal" subtitle="Fedora Workstation, Fedora KDE, Silverblue" >}}
{{< card link="arch" title="Arch Linux" icon="terminal" subtitle="Arch Linux, EndeavourOS, Manjaro, Omarchy" >}}
{{< card link="opensuse" title="openSUSE" icon="terminal" subtitle="Tumbleweed, Leap 16" >}}
{{< card link="script" title="Anderes Linux" icon="terminal" tag="ohne Root" tagColor="red" subtitle="Jede Distribution mit glibc 2.34+" >}}
{{< /cards >}}

## Probleme?

Wenn die Installation fehlschlägt, schreib eine E-Mail an [franklyn@htl-leonding.ac.at](mailto:franklyn@htl-leonding.ac.at) mit deinem System, seiner Version und der Fehlermeldung. Das gilt nicht für Fehler mit der GitHub-API oder Windows auf ARM, diese sind bekannte Probleme.

Fahre nach der Installation mit der [Einrichtung]({{< relref "/guide/students/setup" >}}) fort.
