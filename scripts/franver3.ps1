#!/usr/bin/env pwsh
# recreates the version from flake.nix project-version
# dependencies: PowerShell 5.1+ or pwsh, git
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

function Die([string]$msg) {
    [Console]::Error.WriteLine("version: error: $msg")
    exit 1
}

if (-not (Get-Command git -ErrorAction SilentlyContinue)) { Die 'missing tool: git' }

$versionFile = Join-Path (Get-Location).Path 'VERSION'
if (-not (Test-Path -LiteralPath $versionFile -PathType Leaf)) { Die "VERSION not found in $((Get-Location).Path)" }

try {
    $raw = [System.IO.File]::ReadAllText($versionFile)
} catch {
    Die 'VERSION not readable'
}

# strip a single trailing newline
if ($raw.EndsWith("`n")) { $raw = $raw.Substring(0, $raw.Length - 1) }
$projectVersion = $raw

if ($projectVersion -eq '') { Die 'VERSION is empty' }
if ($projectVersion -cnotmatch '(?m)^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$') {
    Die "VERSION is not X.Y.Z or X.Y.Z-<pre>: '$projectVersion'"
}

$gitErr = git rev-parse --is-inside-work-tree 2>&1
if ($LASTEXITCODE -ne 0) { Die "git: $gitErr" }

$head = git rev-parse --verify -q HEAD 2>$null
if ($LASTEXITCODE -ne 0 -or -not $head) { Die 'repository has no HEAD commit' }

if ($projectVersion -cnotlike '*-dev*') {
    [Console]::Out.Write($projectVersion)
    exit 0
}

$short = $head.Substring(0, 7)
$status = git status --porcelain --untracked-files=no --ignore-submodules=all
if ($LASTEXITCODE -ne 0) { Die 'git status failed' }
if ($status) { $rev = "$short-dirty" } else { $rev = $short }

$ts = git show -s --format=%ct HEAD
if ($LASTEXITCODE -ne 0) { Die 'cannot read HEAD commit time' }

$date = [DateTimeOffset]::FromUnixTimeSeconds([int64]$ts).UtcDateTime.ToString('yyyy-MM-dd')

[Console]::Out.Write("$projectVersion.$date.g$rev")
