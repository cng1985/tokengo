param([string]$Version = "dev", [string]$Targets = "linux/amd64,linux/arm64,windows/amd64")
$ErrorActionPreference = "Stop"
node "$PSScriptRoot/build-frontend.mjs" all
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
node "$PSScriptRoot/package.mjs" $Version $Targets
exit $LASTEXITCODE
