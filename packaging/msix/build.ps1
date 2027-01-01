# Builds MyPC.msix for Microsoft Store submission (the Store signs it).
#   pwsh packaging/msix/build.ps1 -Exe path\to\MyPC.exe -Version 1.2.0.0 `
#        -IdentityName 12345AaritPoddar.MyPC -Publisher "CN=..." -PublisherDisplayName "Aarit Poddar"
param(
  [Parameter(Mandatory)] [string] $Exe,
  [Parameter(Mandatory)] [string] $Version,
  [string] $IdentityName = "AaritPoddar.MyPC",
  [string] $Publisher = "CN=Aarit Poddar",
  [string] $PublisherDisplayName = "Aarit Poddar",
  [string] $Out = "MyPC.msix"
)
$ErrorActionPreference = "Stop"
$here = Split-Path -Parent $MyInvocation.MyCommand.Path
$stage = Join-Path ([IO.Path]::GetTempPath()) ("mypc-msix-" + [Guid]::NewGuid())
New-Item -ItemType Directory $stage | Out-Null
Copy-Item -Recurse (Join-Path $here "Assets") $stage
Copy-Item $Exe (Join-Path $stage "MyPC.exe")

$m = Get-Content -Raw (Join-Path $here "AppxManifest.xml")
$esc = { param($s) [Security.SecurityElement]::Escape($s) }
$m = $m.Replace("{{IDENTITY_NAME}}", (& $esc $IdentityName)).Replace("{{PUBLISHER}}", (& $esc $Publisher))
$m = $m.Replace("{{PUBLISHER_DISPLAY_NAME}}", (& $esc $PublisherDisplayName)).Replace("{{VERSION}}", $Version)
Set-Content -Encoding utf8 (Join-Path $stage "AppxManifest.xml") $m

$sdk = Get-ChildItem "${env:ProgramFiles(x86)}\Windows Kits\10\bin\*\x64\makeappx.exe" |
  Sort-Object FullName -Descending | Select-Object -First 1
if (-not $sdk) { throw "makeappx.exe not found; install the Windows SDK" }
& $sdk.FullName pack /o /d $stage /p $Out
if ($LASTEXITCODE) { throw "makeappx failed" }
Remove-Item -Recurse -Force $stage
Write-Host "Built $Out"
