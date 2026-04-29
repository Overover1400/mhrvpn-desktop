# Sign the built mhrvpn.exe with a code-signing certificate.
# Requires:
#   - signtool.exe in PATH (comes with Windows SDK)
#   - $env:CERT_PATH pointing to a .pfx file
#   - $env:CERT_PASSWORD with its passphrase (or use -CertPassword)
#
# Usage:
#   .\scripts\sign-windows.ps1
#   .\scripts\sign-windows.ps1 -CertPath C:\path\cert.pfx -CertPassword "secret"

param(
  [string]$CertPath = $env:CERT_PATH,
  [string]$CertPassword = $env:CERT_PASSWORD,
  [string]$Binary = "build\bin\mhrvpn.exe",
  [string]$TimestampUrl = "http://timestamp.digicert.com"
)

if (-not (Test-Path $Binary)) {
  Write-Error "Binary not found: $Binary  (run scripts/build-all.sh first)"
  exit 1
}
if (-not $CertPath -or -not (Test-Path $CertPath)) {
  Write-Error "CERT_PATH not set or file missing: $CertPath"
  exit 1
}
if (-not $CertPassword) {
  Write-Error "CERT_PASSWORD not set"
  exit 1
}

Write-Host "Signing $Binary..."
& signtool sign `
  /f $CertPath `
  /p $CertPassword `
  /tr $TimestampUrl `
  /td sha256 `
  /fd sha256 `
  /d "MasterHttpRelayVPN" `
  /du "https://github.com/masterking32/MasterHttpRelayVPN" `
  $Binary

if ($LASTEXITCODE -ne 0) {
  Write-Error "signtool failed"
  exit $LASTEXITCODE
}

Write-Host "Verifying signature..."
& signtool verify /pa /v $Binary
exit $LASTEXITCODE
