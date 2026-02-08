@echo off
setlocal enabledelayedexpansion
title LLM Web Tools - Build

echo ============================================
echo   LLM Web Tools - Build
echo ============================================
echo.

:: Check Go
where go >nul 2>nul
if %errorlevel% neq 0 (
    echo [ERROR] Go not found. Please install Go 1.24+
    pause
    exit /b 1
)

:: Check Node.js
where node >nul 2>nul
if %errorlevel% neq 0 (
    echo [ERROR] Node.js not found. Please install Node.js 20+
    pause
    exit /b 1
)

:: Version info
set "VERSION=dev"
set "COMMIT=none"
for /f "delims=" %%i in ('git describe --tags --always --dirty 2^>nul') do set "VERSION=%%i"
for /f "delims=" %%i in ('git rev-parse --short HEAD 2^>nul') do set "COMMIT=%%i"
set "LDFLAGS=-X main.version=%VERSION% -X main.commit=%COMMIT%"

echo [INFO] Version: %VERSION%  Commit: %COMMIT%
echo.

:: Step 1: Install frontend deps
echo [1/4] Installing frontend dependencies...
pushd web
call npm ci
if %errorlevel% neq 0 (
    echo [ERROR] npm ci failed
    popd
    pause
    exit /b 1
)

:: Step 2: Build frontend
echo [2/4] Building frontend...
call npm run build
if %errorlevel% neq 0 (
    echo [ERROR] Frontend build failed
    popd
    pause
    exit /b 1
)
popd

:: Step 3: Copy frontend assets
echo [3/4] Copying frontend assets...
if exist "cmd\server\web_dist" rmdir /s /q "cmd\server\web_dist"
xcopy "web\dist" "cmd\server\web_dist\" /E /I /Q >nul

:: Step 4: Build Go binary
echo [4/4] Building Go binary...

set GOOS=windows
set GOARCH=amd64

:: Release build (no console window)
go build -tags production -ldflags "%LDFLAGS% -H windowsgui" -o llmWebTools.exe ./cmd/server
if %errorlevel% neq 0 (
    echo [ERROR] Go build failed
    rmdir /s /q "cmd\server\web_dist" 2>nul
    pause
    exit /b 1
)

:: Debug build (with console window)
go build -tags production -ldflags "%LDFLAGS%" -o llmWebTools-debug.exe ./cmd/server

:: Cleanup
rmdir /s /q "cmd\server\web_dist" 2>nul

echo.
echo ============================================
echo   Build complete!
echo ============================================
echo.
if exist "llmWebTools.exe" (
    for %%A in (llmWebTools.exe) do echo   llmWebTools.exe       %%~zA bytes  [no console]
)
if exist "llmWebTools-debug.exe" (
    for %%A in (llmWebTools-debug.exe) do echo   llmWebTools-debug.exe %%~zA bytes  [with console]
)
echo.
echo   Run:  llmWebTools.exe
echo   Run:  llmWebTools.exe --port 9090
echo.
pause
