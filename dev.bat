@echo off
title LLM Web Tools - Dev Mode

echo ============================================
echo   LLM Web Tools - Development Mode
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

:: Install frontend deps if needed
if not exist "web\node_modules" (
    echo [INFO] Installing frontend dependencies...
    pushd web
    call npm install
    popd
    echo.
)

echo [INFO] Starting Go backend (port 8080)...
start "LLM-Backend" cmd /k "title LLM Web Tools - Backend && go run ./cmd/server"

:: Wait for Go to compile and start
echo [INFO] Waiting for backend to compile...
ping 127.0.0.1 -n 4 >nul

echo [INFO] Starting Vite frontend (port 5173)...
start "LLM-Frontend" cmd /k "title LLM Web Tools - Frontend && cd web && npm run dev"

echo.
echo ============================================
echo.
echo   >>> Open: http://localhost:5173 <<<
echo.
echo   Backend API : http://localhost:8080/api
echo   Frontend HMR: http://localhost:5173
echo   Vite auto-proxies /api and /ws to backend
echo.
echo ============================================
echo.
echo Press any key to exit (servers keep running in separate windows)
pause >nul
