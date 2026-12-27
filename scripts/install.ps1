$ErrorActionPreference = "Stop"

$Binary = "gossh.exe"
$Version = (git describe --tags --always --dirty 2>$null)
if (-not $Version) { $Version = "0.2.0" }
$Commit = (git rev-parse --short HEAD 2>$null)
if (-not $Commit) { $Commit = "local" }
$Ldflags = "-s -w -X main.version=$Version -X main.commit=$Commit"

$GoBin = (go env GOBIN).Trim()
if (-not $GoBin) {
    $GoPath = (go env GOPATH).Trim()
    $GoBin = Join-Path $GoPath "bin"
}

New-Item -ItemType Directory -Force -Path $GoBin | Out-Null
go install -ldflags "$Ldflags" .
Write-Host "✓ gossh installé dans $(Join-Path $GoBin $Binary)"

$UserPath = [Environment]::GetEnvironmentVariable("Path", "User")
$Entries = @()
if ($UserPath) {
    $Entries = $UserPath -split ";" | Where-Object { $_ -ne "" }
}

if ($Entries -contains $GoBin) {
    Write-Host "✓ $GoBin est déjà dans ton PATH utilisateur"
} else {
    $NewPath = if ($UserPath) { "$UserPath;$GoBin" } else { $GoBin }
    [Environment]::SetEnvironmentVariable("Path", $NewPath, "User")
    $env:Path = "$env:Path;$GoBin"
    Write-Host "✓ PATH utilisateur mis à jour automatiquement avec $GoBin"
}

Write-Host "→ Ouvre un nouveau terminal PowerShell puis tape simplement : gossh"
