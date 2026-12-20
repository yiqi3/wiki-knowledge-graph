@echo off
rem Windows 启动入口：固定只监听本机回环地址与高位端口。
setlocal
set "APP_DIR=%~dp0"
set "BIN=%APP_DIR%bin\repo-wiki.exe"
set "PORT=21873"
set "LISTEN_ADDR=127.0.0.1:%PORT%"
set "CONFIG=%APP_DIR%config.yaml"

if not "%~1"=="" (
  echo 用法: run.bat（端口固定为 %PORT%，只监听 127.0.0.1） 1>&2
  exit /b 2
)
if not exist "%BIN%" (
  echo FAIL: 二进制不存在，请先在 Windows 上执行：go build -o bin\repo-wiki.exe .\cmd\repo-wiki
  pause
  exit /b 1
)
cd /d "%APP_DIR%"
"%BIN%" serve -addr "%LISTEN_ADDR%" -config "%CONFIG%"
if errorlevel 1 (
  echo 启动失败：请确认 config.yaml 存在、权限仅当前账号可读写且已配置 auth_token。
  pause
  exit /b 1
)
