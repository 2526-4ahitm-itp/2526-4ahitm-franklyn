---
title: Installation
description: Install Franklyn Sentinel on your computer
weight: 10
---

Pick your system.

## School PC

### Windows

<div class="download-button">{{< hextra/hero-button text="Download for Windows" link="https://github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/releases/latest/download/franklyn-sentinel-x86_64-windows-setup.exe" >}}</div>
<div class="download-button">{{< hextra/hero-button text="Download for Windows on ARM" link="https://github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/releases/latest/download/franklyn-sentinel-aarch64-windows-setup.exe" >}}</div>

### Linux and macOS

No `sudo` required.

```shell
curl -fsSL https://franklyn.htl-leonding.ac.at/scripts/sentinel-install.sh | bash
```

## Windows and macOS

{{< cards >}}
{{< card link="windows" title="Windows" icon="desktop-computer" subtitle="Windows 11" >}}
{{< card link="macos" title="macOS" icon="desktop-computer" subtitle="Apple Silicon, macOS 14 or newer" >}}
{{< /cards >}}

## Linux

{{< cards >}}
{{< card link="debian" title="Ubuntu / Debian" icon="terminal" subtitle="Ubuntu, Kubuntu, Debian, Linux Mint, MX Linux, Pop!_OS, Zorin OS" >}}
{{< card link="fedora" title="Fedora" icon="terminal" subtitle="Fedora Workstation, Fedora KDE, Silverblue" >}}
{{< card link="arch" title="Arch Linux" icon="terminal" subtitle="Arch Linux, EndeavourOS, Manjaro, Omarchy" >}}
{{< card link="opensuse" title="openSUSE" icon="terminal" subtitle="Tumbleweed, Leap 16" >}}
{{< card link="script" title="Other Linux" icon="terminal" tag="rootless" tagColor="red" subtitle="Any distribution with glibc 2.34+" >}}
{{< /cards >}}

## Problems?

If the installation fails, write an email to [franklyn@htl-leonding.ac.at](mailto:franklyn@htl-leonding.ac.at) with your system, its version and the error message. This does not apply to GitHub API errors or Windows on ARM, which are known issues.

After installing, continue with the [Setup]({{< relref "/guide/students/setup" >}}).
