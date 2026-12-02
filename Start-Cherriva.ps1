[CmdletBinding()]
param([switch]$NoBuild, [switch]$NoCache)
$ErrorActionPreference = 'Stop'
if ($env:DATABASE_URL) { throw 'Local startup requires an isolated REVIEW_DATABASE_URL; clear DATABASE_URL first.' }
$projectRoot = $PSScriptRoot
$runtimeRoot = Join-Path $env:USERPROFILE '.codex/local-runtimes/cherriva'
New-Item -ItemType Directory -Force -Path $runtimeRoot | Out-Null
if (-not $env:PAYMENT_PUBLIC_BASE_URL) { $env:PAYMENT_PUBLIC_BASE_URL = 'http://localhost:5197' }
# Keep the durable encryption key outside the repository and reuse it across both APIs.
if (-not $env:PAYMENT_GATEWAY_ENCRYPTION_KEY) {
    $gatewayKeyPath = Join-Path $runtimeRoot 'payment-gateway.key'
    if (-not (Test-Path -LiteralPath $gatewayKeyPath)) {
        $gatewayKeyBytes = New-Object byte[] 32
        $gatewayKeyRandom = [Security.Cryptography.RandomNumberGenerator]::Create()
        try { $gatewayKeyRandom.GetBytes($gatewayKeyBytes) } finally { $gatewayKeyRandom.Dispose() }
        [IO.File]::WriteAllText($gatewayKeyPath, [Convert]::ToBase64String($gatewayKeyBytes))
    }
    & icacls.exe $gatewayKeyPath /inheritance:r /grant:r "$($env:USERDOMAIN)\$($env:USERNAME):(F)" | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'Could not restrict local gateway key permissions.' }
    $env:PAYMENT_GATEWAY_ENCRYPTION_KEY = [IO.File]::ReadAllText($gatewayKeyPath).Trim()
}
$go = (Get-Command go.exe -ErrorAction SilentlyContinue).Source
if (-not $go) { $go = Join-Path $env:LOCALAPPDATA 'Programs/Go1.27.4/go/bin/go.exe' }
if (-not (Test-Path $go)) { throw 'Install Go matching apps/api/go.mod before starting.' }
if (-not $env:REVIEW_DATABASE_URL) {
    $pgCtl = Join-Path $runtimeRoot 'postgres-native/package/native/bin/pg_ctl.exe'
    $pgData = Join-Path $runtimeRoot 'postgres-data'
    if (-not (Test-Path $pgCtl)) { throw 'Set REVIEW_DATABASE_URL to an isolated PostgreSQL database. See docs/delivery/local-review-access.md.' }
    & $pgCtl -D $pgData status *> $null
    if ($LASTEXITCODE -ne 0) {
        & $pgCtl -D $pgData -l (Join-Path $runtimeRoot 'postgres.log') -o '-h 127.0.0.1 -p 55437' -w start
        if ($LASTEXITCODE -ne 0) { throw 'Local review PostgreSQL failed to start.' }
    }
    # A previously started owned cluster may use another local port.
    # Read its actual port instead of connecting to an unrelated/default instance.
    $pidFile = Join-Path $pgData 'postmaster.pid'
    $pidLines = @(Get-Content -LiteralPath $pidFile -ErrorAction Stop)
    $reviewPort = 0
    if ($pidLines.Count -lt 4 -or -not [int]::TryParse($pidLines[3], [ref]$reviewPort) -or $reviewPort -lt 1 -or $reviewPort -gt 65535) {
        throw 'Cannot determine the owned review PostgreSQL port; set REVIEW_DATABASE_URL explicitly.'
    }
    $env:REVIEW_DATABASE_URL = "postgres://postgres@127.0.0.1:$reviewPort/postgres?sslmode=disable"
}
# Redis is optional; a failed local cache must not prevent database-backed startup.
if ($NoCache -or $env:PUBLIC_CACHE_ENABLED -eq 'false') {
    $env:PUBLIC_CACHE_ENABLED = 'false'
} else {
    if (-not $env:REDIS_URL) {
        try {
            $wslProject = (& wsl.exe --exec wslpath -u $projectRoot | Out-String).Trim()
            & wsl.exe --exec bash "$wslProject/scripts/start-review-redis.sh"
            if ($LASTEXITCODE -ne 0) { throw 'Review Redis did not start.' }
            $env:REDIS_URL = 'redis://127.0.0.1:56379/0'
        } catch {
            Write-Warning 'Review Redis unavailable. Starting with PostgreSQL fallback; see docs/local-development.md.'
        }
    }
    $env:PUBLIC_CACHE_ENABLED = $(if ($env:REDIS_URL) { 'true' } else { 'false' })
}
if (-not $env:CACHE_WARMUP_ENABLED) { $env:CACHE_WARMUP_ENABLED = 'true' }
if (-not $NoBuild) {
    $env:VITE_BACKOFFICE_REVIEW_LABELS = 'true'
    foreach ($app in @('backoffice-web', 'storefront-web')) {
        $appPath = Join-Path $projectRoot "apps/$app"
        & npm.cmd --prefix $appPath ci --prefer-offline --no-audit --no-fund
        if ($LASTEXITCODE -ne 0) { throw "Dependency installation failed: $app" }
        & npm.cmd --prefix $appPath run build
        if ($LASTEXITCODE -ne 0) { throw "Build failed: $app" }
    }
}
$apiExe = Join-Path $runtimeRoot 'api.exe'
foreach ($port in @(8098,5197)) {
    $listener = Get-NetTCPConnection -LocalPort $port -State Listen -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($listener) {
        $proc = Get-CimInstance Win32_Process -Filter "ProcessId=$($listener.OwningProcess)"
        if ($proc.ExecutablePath -notlike "$runtimeRoot\api*.exe") { throw "Port $port belongs to another application." }
        Stop-Process -Id $listener.OwningProcess
    }
}
& $go -C (Join-Path $projectRoot 'apps/api') run ./cmd/migrate -dir (Join-Path $projectRoot 'db/migrations')
if ($LASTEXITCODE -ne 0) { throw 'Review database migrations failed.' }
& $go -C (Join-Path $projectRoot 'apps/api') build -o $apiExe ./cmd/api
if ($LASTEXITCODE -ne 0) { throw 'API build failed.' }
$env:APP_ENV = 'test'
$env:BIND_HOST = '127.0.0.1'
# Optional SMS.ir settings are inherited from the launching environment.
foreach ($surface in @(@{Name='backoffice';App='backoffice-web';Port='8098'},@{Name='storefront';App='storefront-web';Port='5197'})) {
    $env:PORT = $surface.Port
    $env:WEB_SURFACE = $surface.Name
    $env:WEB_ROOT = Join-Path $projectRoot "apps/$($surface.App)/build"
    if (-not (Test-Path (Join-Path $env:WEB_ROOT 'index.html'))) { throw 'Build the frontend before using -NoBuild.' }
    Start-Process $apiExe -WindowStyle Hidden -WorkingDirectory (Join-Path $projectRoot 'apps/api') -RedirectStandardOutput (Join-Path $runtimeRoot "$($surface.Name).out.log") -RedirectStandardError (Join-Path $runtimeRoot "$($surface.Name).err.log")
}
Write-Host "Source: $projectRoot"
Write-Host 'Backoffice: http://localhost:8098'
Write-Host 'Storefront: http://localhost:5197'
Write-Host "Public cache enabled: $($env:PUBLIC_CACHE_ENABLED); startup warmup runs in the background."
