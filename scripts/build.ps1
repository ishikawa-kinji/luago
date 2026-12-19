param(
    [string]$Version = "0.1.0",
    [string]$OutDir = "dist",
    [string]$IsccPath = "",
    [switch]$SkipInstaller,
    [switch]$RequireInstaller
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"
$ProgressPreference = "SilentlyContinue"

function Find-Iscc {
    param([string]$ExplicitPath)

    if ($ExplicitPath -ne "") {
        if (Test-Path $ExplicitPath) {
            return (Resolve-Path $ExplicitPath).Path
        }
        throw "Specified ISCC.exe not found: $ExplicitPath"
    }

    $cmd = Get-Command iscc.exe -ErrorAction SilentlyContinue
    if ($cmd) {
        return $cmd.Source
    }

    $candidates = @(
        "${env:ProgramFiles(x86)}\Inno Setup 7\ISCC.exe",
        "${env:ProgramFiles}\Inno Setup 7\ISCC.exe",
        "$env:LOCALAPPDATA\Programs\Inno Setup 7\ISCC.exe",
        "${env:ProgramFiles(x86)}\Inno Setup 6\ISCC.exe",
        "${env:ProgramFiles}\Inno Setup 6\ISCC.exe",
        "$env:LOCALAPPDATA\Programs\Inno Setup 6\ISCC.exe"
    )
    foreach ($c in $candidates) {
        if ($c -and (Test-Path $c)) {
            return $c
        }
    }
    return $null
}

$repoRoot = Split-Path -Parent $PSScriptRoot
Push-Location $repoRoot
try {
    $env:CGO_ENABLED = "0"
    $env:GOOS = "windows"
    $env:GOARCH = "amd64"

    $outPath = if ([System.IO.Path]::IsPathRooted($OutDir)) {
        $OutDir
    } else {
        Join-Path $repoRoot $OutDir
    }
    if (-not (Test-Path $outPath)) {
        New-Item -ItemType Directory -Path $outPath -Force | Out-Null
    }

    $cliExe = Join-Path $outPath "luago.exe"
    $guiExe = Join-Path $outPath "luagow.exe"

    Write-Host "Building luago.exe (version $Version, CGO_ENABLED=0)..."
    go build -trimpath -ldflags "-s -w -X luago/internal/runtime.Version=$Version" -o $cliExe ./cmd/luago
    if ($LASTEXITCODE -ne 0) {
        throw "go build failed for luago.exe (exit $LASTEXITCODE)"
    }

    Write-Host "Building luagow.exe (version $Version, windowsgui, CGO_ENABLED=0)..."
    go build -trimpath -ldflags "-H=windowsgui -s -w -X luago/internal/runtime.Version=$Version" -o $guiExe ./cmd/luago
    if ($LASTEXITCODE -ne 0) {
        throw "go build failed for luagow.exe (exit $LASTEXITCODE)"
    }

    $archiveName = "luago-$Version-windows-amd64"
    $stageDir = Join-Path $outPath $archiveName
    $zipPath = Join-Path $outPath "$archiveName.zip"
    $installerExe = Join-Path $outPath "$archiveName-setup.exe"

    if (Test-Path $stageDir) {
        Remove-Item -Path $stageDir -Recurse -Force
    }
    if (Test-Path $zipPath) {
        Remove-Item -Path $zipPath -Force
    }
    if (Test-Path $installerExe) {
        Remove-Item -Path $installerExe -Force
    }

    $artifacts = @($cliExe, $guiExe)
    try {
        New-Item -ItemType Directory -Path $stageDir -Force | Out-Null
        Copy-Item -Path $cliExe -Destination (Join-Path $stageDir "luago.exe") -Force
        Copy-Item -Path $guiExe -Destination (Join-Path $stageDir "luagow.exe") -Force
        Copy-Item -Path (Join-Path $repoRoot "README.md") -Destination (Join-Path $stageDir "README.md") -Force
        Copy-Item -Path (Join-Path $repoRoot "LICENSE") -Destination (Join-Path $stageDir "LICENSE") -Force
        Copy-Item -Path (Join-Path $repoRoot "docs") -Destination (Join-Path $stageDir "docs") -Recurse -Force
        Copy-Item -Path (Join-Path $repoRoot "examples") -Destination (Join-Path $stageDir "examples") -Recurse -Force

        $htmlOutDir = Join-Path $stageDir "docs\html"
        Write-Host "Generating offline HTML documentation..."
        & $cliExe (Join-Path $repoRoot "scripts\render_docs.lua") --in $repoRoot --out $htmlOutDir --version $Version
        if ($LASTEXITCODE -ne 0) {
            throw "HTML documentation generation failed (exit $LASTEXITCODE)"
        }

        Write-Host "Creating $zipPath..."
        Compress-Archive -Path (Join-Path $stageDir "*") -DestinationPath $zipPath -Force
        $artifacts += $zipPath

        if (-not $SkipInstaller) {
            $iscc = Find-Iscc -ExplicitPath $IsccPath
            if ($iscc) {
                Write-Host "Building Inno Setup installer with $iscc..."
                $issFile = Join-Path $repoRoot "installer\luago.iss"
                & $iscc "/DMyAppVersion=$Version" "/DSourceDir=$stageDir" "/DOutputDir=$outPath" $issFile
                if ($LASTEXITCODE -ne 0) {
                    throw "Inno Setup compiler failed (exit $LASTEXITCODE)"
                }
                if (Test-Path $installerExe) {
                    $artifacts += $installerExe
                }
            } elseif ($RequireInstaller) {
                throw "Inno Setup (ISCC.exe) not found. Install with: winget install JRSoftware.InnoSetup"
            } else {
                Write-Warning "Inno Setup (ISCC.exe) not found - skipping installer build. Install with: winget install JRSoftware.InnoSetup"
            }
        }
    }
    finally {
        if (Test-Path $stageDir) {
            Remove-Item -Path $stageDir -Recurse -Force
        }
    }

    $checksumLines = foreach ($f in $artifacts) {
        $hash = (Get-FileHash -Path $f -Algorithm SHA256).Hash.ToLowerInvariant()
        $name = Split-Path -Leaf $f
        "$hash  $name"
    }
    $sumsPath = Join-Path $outPath "SHA256SUMS.txt"
    $utf8NoBom = New-Object System.Text.UTF8Encoding($false)
    [System.IO.File]::WriteAllLines($sumsPath, $checksumLines, $utf8NoBom)

    Write-Host ""
    Write-Host "Release artifacts written to $outPath`:"
    foreach ($artifact in ($artifacts + @($sumsPath))) {
        $info = Get-Item -Path $artifact
        $mb = [Math]::Round($info.Length / 1MB, 2)
        Write-Host ("  - {0} ({1} bytes, {2} MB)" -f $info.Name, $info.Length, $mb)
    }
}
finally {
    Pop-Location
}
