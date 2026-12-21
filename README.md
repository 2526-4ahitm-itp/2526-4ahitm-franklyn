![Franklyn](./images/banner.png)

![](https://img.shields.io/badge/Quarkus-Version_3.30.8-04668d)
![](https://img.shields.io/badge/Java-21-blue)
![](https://img.shields.io/badge/Rust-1.91.1-lightblue)
![](https://img.shields.io/badge/Maven-Build-blue)
![](https://img.shields.io/badge/Bun-Build_Tool-04668d)
![](https://img.shields.io/badge/Vue.js-Frontend-blue)
![](https://img.shields.io/badge/Hugo-Docs-lightblue)
![](https://img.shields.io/badge/MIT-License-blue)
![](https://img.shields.io/badge/NIX-Building-04668d)
[![codecov](https://codecov.io/github/2526-4ahitm-itp/2526-4ahitm-franklyn/branch/main/graph/badge.svg?token=JL3NBVZT15)](https://codecov.io/github/2526-4ahitm-itp/2526-4ahitm-franklyn)
[![build result](https://build.opensuse.org/projects/home:franklyn/packages/franklyn/badge.svg?type=percent)](https://build.opensuse.org/package/show/home:franklyn/franklyn)
[![AUR version](https://img.shields.io/aur/version/franklyn-bin?color=04668d)](https://aur.archlinux.org/packages/franklyn-bin)

---

⚠️ NOTE: This README is subject to further change during development of the project

## 📘 Project Description

Franklyn is a project that is meant to assist instructors by streaming current activities to the teachers screen during tests and exams. The program also allows the teacher to switch between different views, enabling monitoring of all students via a small dashboard that displays every active student screen, or viewing one individual screen in the detailed dashboard.
Franklyn will also allow the teacher to look at recordings of previous exams. There will also be a login system to schedule future tests.

## 🛠️ Installation

### 📦 Requirements

- [nix package manager](https://nixos.org/download/) or [docker](https://docs.docker.com/engine/install/) / [podman](https://podman.io/docs/installation)

---

### 🐳 Using Docker

1. Run `./enter-env.sh`
   - Usage: `./enter-env.sh [podman] [server|hugo|proctor|sentinel]`
   - A nix docker container with persistent volumes will start with a shell
     in the terminal and you can continue at `❄️ Using Nix`.

### ❄️ Using Nix

#### Clone the project and enter environment:

```shell
git clone https://github.com/2526-4ahitm-itp/2526-4ahitm-franklyn
nix develop
```

#### **🔐 Build Sentinel**:

```shell
 cd sentinel
 cargo build --release
```

#### **🖥️ For Server**:

```shell
 cd server
 mvn clean package -DskipTests=true
```

#### **🌐 For Proctor**

```shell
cd proctor
bun install
# run live
bun run dev
# build to dist/
bun run build
```

## 🎓 How to use

### 👨‍🎓 For Students

There will be an automatic pop-up window as soon as the teacher starts the test where you will enter your name and you will be connected to the test.

### 👩‍🏫 For Teachers

Just log in to Franklyn Proctor, choose your test account prefix (e.g. `testD`) and start the test.
You can then see the list of participants that joined the test with their name.

## 👥 Team

Supervisors 🧭 - Thomas Stütz [GitHub](https://github.com/htl-leonding), Christian Aberger [GitHub](https://github.com/caberger)

Scrum Master 🌀 - Jakob Huemer-Fistelberger [GitHub](https://github.com/JakobHuemer)

Praktikant Nr. 1 💻 - Eldin Beganovic [GitHub](https://github.com/EldinBegano)

Assistent von Praktikant Nr. 1 💻 - Gregor Geigenberger [GitHub](https://github.com/GregGeig)

Kunde des AMS 💻 - Clemens Zangenfeind [GitHub](https://github.com/ClemiZ)

## 📄 License

[📝 MIT License](./LICENSE)

## 📘 Additional Documentation

Check out our docs [here](https://franklyn.htl-leonding.ac.at/en/docs/)
