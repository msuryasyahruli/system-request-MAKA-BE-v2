# Disposable PostgreSQL for the API. No credentials from the project .env are used.
param(
    [switch]$Test,
    [string]$PostgresBin = 'C:\Program Files\PostgreSQL\18\bin',
    [string]$OpenSSL = 'C:\Program Files\Git\usr\bin\openssl.exe'
)

$ErrorActionPreference = 'Stop'
$pgCtl = Join-Path $PostgresBin 'pg_ctl.exe'
$initDB = Join-Path $PostgresBin 'initdb.exe'
foreach ($program in @($pgCtl, $initDB, $OpenSSL)) {
    if (!(Test-Path -LiteralPath $program -PathType Leaf)) {
        throw "Program not found: $program. Use -PostgresBin and -OpenSSL to set the paths."
    }
}

$parent = (Resolve-Path -LiteralPath ([System.IO.Path]::GetTempPath())).ProviderPath.TrimEnd('\')
$work = Join-Path $parent ('maka-local-' + [Guid]::NewGuid().ToString('N'))
$data = Join-Path $work 'data'
$previousTestURL = $env:MAKA_TEST_DATABASE_URL
$previousURL = $env:SUPABASE_DB_URL
$previousPort = $env:PORT
$previousHost = $env:HOST
New-Item -ItemType Directory -Path $work | Out-Null
Push-Location (Split-Path -Parent $PSScriptRoot)
try {
    $pw = [Guid]::NewGuid().ToString('N')
    $passwordFile = Join-Path $work 'initpw'
    [System.IO.File]::WriteAllText($passwordFile, $pw)
    & $initDB -D $data -U postgres -E UTF8 --locale=C --auth=scram-sha-256 "--pwfile=$passwordFile" --no-sync | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'initdb failed' }

    $argsTLS = @('req', '-new', '-x509', '-newkey', 'rsa:2048', '-nodes', '-keyout', 'server.key',
        '-out', 'server.crt', '-days', '1', '-subj', '/CN=localhost', '-addext', 'subjectAltName=IP:127.0.0.1')
    $cert = Start-Process -FilePath $OpenSSL -ArgumentList $argsTLS -WindowStyle Hidden -WorkingDirectory $data -Wait -PassThru -RedirectStandardError (Join-Path $work 'tls.log')
    if ($cert.ExitCode -ne 0) { throw 'Could not generate local TLS certificate' }

    $listener = [System.Net.Sockets.TcpListener]::new([System.Net.IPAddress]::Loopback, 0)
    $listener.Start()
    try { $port = $listener.LocalEndpoint.Port } finally { $listener.Stop() }
    & $pgCtl -s -w -t 30 -D $data -l (Join-Path $work 'postgres.log') -o "-p $port -h 127.0.0.1 -c ssl=on" start
    if ($LASTEXITCODE -ne 0) { throw 'Could not start local PostgreSQL' }

    $rootCert = [uri]::EscapeDataString((Join-Path $data 'server.crt'))
    $env:SUPABASE_DB_URL = "postgresql://postgres:$pw@127.0.0.1:$port/postgres?sslmode=verify-full&sslrootcert=$rootCert"
    $env:HOST = "127.0.0.1"
    $env:PORT = "8080"
    go run ./cmd/migrate -demo
    if ($LASTEXITCODE -ne 0) { throw 'Could not migrate local PostgreSQL' }
    if ($Test) {
        # A second migration must preserve the existing schema and demo catalog.
        go run ./cmd/migrate
        if ($LASTEXITCODE -ne 0) { throw 'Could not reapply the migrations' }
        $env:MAKA_TEST_DATABASE_URL = $env:SUPABASE_DB_URL
        go test -count=1 -shuffle=on ./...
        if ($LASTEXITCODE -ne 0) { throw 'Tests failed' }
    } else {
        Write-Output 'Disposable database. All local example data will be removed on exit.'
        go run ./cmd/api
        if ($LASTEXITCODE -ne 0) { throw 'API exited' }
    }
} finally {
    $env:MAKA_TEST_DATABASE_URL = $previousTestURL
    $env:SUPABASE_DB_URL = $previousURL
    $env:PORT = $previousPort
    $env:HOST = $previousHost
    Pop-Location
    if (Test-Path -LiteralPath (Join-Path $data 'postmaster.pid')) {
        & $pgCtl -s -w -t 30 -D $data -m fast stop
        if ($LASTEXITCODE -ne 0) { throw "Stop the temporary database in $data before cleanup" }
    }
    $resolved = (Resolve-Path -LiteralPath $work).ProviderPath
    if ($resolved -eq $work -and (Split-Path -Parent $resolved) -eq $parent -and (Split-Path -Leaf $resolved) -match '^maka-local-[0-9a-f]{32}$') {
        Remove-Item -LiteralPath $resolved -Recurse -Force
    }
}
