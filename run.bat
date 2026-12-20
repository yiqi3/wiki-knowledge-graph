@echo off
chcp 65001 >nul
setlocal EnableExtensions
rem 监听地址与端口：需要改端口时只改下面两行（网页对所有地址开放，MCP 仅本机与局域网）。
set "PORT=21873"
set "LISTEN_ADDR=0.0.0.0:%PORT%"
rem repo-wiki 统一启动脚本（Windows）：从同目录 repo-wiki.bundle 取出 windows-amd64 程序并启动。
rem 端口固定 0.0.0.0:21873（网页对外，MCP 仅本机与局域网），不接受参数；配置由程序首次启动自动生成。
if not "%~1"=="" (
  echo 用法: run.bat（不接受参数，固定监听 %LISTEN_ADDR%） 1>&2
  exit /b 2
)
set "APP_DIR=%~dp0"
set "BUNDLE=%APP_DIR%repo-wiki.bundle"
if not exist "%BUNDLE%" (
  echo 错误: 找不到单文件包 "%BUNDLE%"。请确认 repo-wiki.bundle 与 run.bat 放在同一目录。 1>&2
  pause
  exit /b 1
)
set "RUNTIME_DIR=%APP_DIR%.repo-wiki-runtime\windows-amd64"
set "BIN=%RUNTIME_DIR%\repo-wiki.exe"
set "RW_BUNDLE=%BUNDLE%"
set "RW_BIN=%BIN%"
powershell -NoProfile -ExecutionPolicy Bypass -Command "$ErrorActionPreference='Stop'; $bundle=$env:RW_BUNDLE; $bin=$env:RW_BIN; Add-Type -AssemblyName System.IO.Compression; $head=New-Object byte[] 4096; $fs=[System.IO.File]::OpenRead($bundle); try { $n=$fs.Read($head,0,4096) } finally { $fs.Close() }; $text=[System.Text.Encoding]::ASCII.GetString($head,0,$n); $line=$null; foreach($l in $text.Split([char]10)) { $t=$l.Trim(); if($t -match '^windows-amd64\s+') { $line=$t; break } }; if(-not $line) { Write-Host '错误: 单文件包中没有 windows-amd64 程序，包可能已损坏。'; exit 1 }; $parts=$line -split '\s+'; $offset=[int64]$parts[1]; $length=[int64]$parts[2]; $gzSha=$parts[3]; $binSize=[int64]$parts[4]; $binSha=$parts[5]; $sha=[System.Security.Cryptography.SHA256]::Create(); function Get-FileSha([string]$p) { $s=[System.IO.File]::OpenRead($p); try { $h=$sha.ComputeHash($s) } finally { $s.Close() }; return ([BitConverter]::ToString($h) -replace '-','').ToLower() }; if((Test-Path -LiteralPath $bin) -and ((Get-FileSha $bin) -eq $binSha)) { exit 0 }; $dir=Split-Path -Parent $bin; New-Item -ItemType Directory -Force -Path $dir | Out-Null; $fs=[System.IO.File]::OpenRead($bundle); try { $fs.Seek(4096+$offset,[System.IO.SeekOrigin]::Begin) | Out-Null; $buf=New-Object byte[] 65536; $ms=New-Object System.IO.MemoryStream; $remaining=$length; while($remaining -gt 0) { $want=[int][Math]::Min([int64]$buf.Length,$remaining); $read=$fs.Read($buf,0,$want); if($read -le 0) { break }; $ms.Write($buf,0,$read); $remaining-=$read } } finally { $fs.Close() }; if($remaining -ne 0) { Write-Host '错误: 单文件包数据不完整，包可能已损坏。'; exit 1 }; $gz=$ms.ToArray(); $gzHash=([BitConverter]::ToString($sha.ComputeHash($gz)) -replace '-','').ToLower(); if($gzHash -ne $gzSha) { Write-Host '错误: 单文件包校验失败（windows-amd64 压缩数据损坏）。'; exit 1 }; $gzStream=New-Object System.IO.Compression.GZipStream((New-Object System.IO.MemoryStream(,$gz)),[System.IO.Compression.CompressionMode]::Decompress); $outMs=New-Object System.IO.MemoryStream; $gzStream.CopyTo($outMs); $gzStream.Close(); $bytes=$outMs.ToArray(); if($bytes.Length -ne $binSize) { Write-Host '错误: 解压后的程序大小不符，单文件包可能损坏。'; exit 1 }; $binHash=([BitConverter]::ToString($sha.ComputeHash($bytes)) -replace '-','').ToLower(); if($binHash -ne $binSha) { Write-Host '错误: 解压后的程序校验失败，单文件包可能损坏。'; exit 1 }; $tmp=$bin + '.' + $PID + '.tmp'; [System.IO.File]::WriteAllBytes($tmp,$bytes); Move-Item -LiteralPath $tmp -Destination $bin -Force; exit 0"
if errorlevel 1 (
  echo 错误: 解包或校验失败，单文件包可能损坏，请重新获取后重试。 1>&2
  pause
  exit /b 1
)
cd /d "%APP_DIR%"
"%BIN%" serve -addr "%LISTEN_ADDR%" -config "%APP_DIR%config.yaml"
if errorlevel 1 (
  echo 启动失败：请检查 config.yaml 是否可写、端口 %PORT% 是否被占用。 1>&2
  pause
  exit /b 1
)
endlocal
