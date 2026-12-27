@echo off
title Orvio AI - Autonomous Enterprise Database Agent
echo ==========================================================
echo        Orvio AI (Hermes Agent) Launcher
echo ==========================================================
echo.

if not exist "%~dp0hermes.exe" (
    echo [INFO] hermes.exe not found in this folder.
    echo [INFO] Build it first with:
    echo        go build -o hermes.exe ./cmd/hermes
    echo.
    pause
    exit /b 1
)

echo [INFO] Starting Orvio AI Server...
"%~dp0hermes.exe"
pause
