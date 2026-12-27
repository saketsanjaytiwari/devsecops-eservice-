@echo off
rem Runs the deployment stack on this computer at http://localhost:8088
rem Docker Desktop must be running.
cd /d "%~dp0"
docker info >nul 2>&1 || (echo Docker Desktop is not running. Start it, wait a minute, and run this again. & pause & exit /b 1)

if not exist .env.local (
  docker pull caddy:2-alpine
  for /f "delims=" %%h in ('docker run --rm caddy:2-alpine caddy hash-password --plaintext local-test-only') do set "HASH=%%h"
  call :write
)

docker compose --env-file .env.local -p eservice-local up -d --build
if errorlevel 1 (pause & exit /b 1)
echo.
echo Open http://localhost:8088
echo Login: test    Password: local-test-only
echo Stop it later with: docker compose --env-file .env.local -p eservice-local down
pause
exit /b 0

:write
> .env.local echo SITE_ADDRESS=http://localhost
>> .env.local echo HTTP_PORT=8088
>> .env.local echo HTTPS_PORT=8444
>> .env.local echo APP_USER=test
>> .env.local echo APP_PASSWORD_HASH='%HASH%'
>> .env.local echo MYSQL_PASSWORD=local-test-db
>> .env.local echo MYSQL_ROOT_PASSWORD=local-test-root
exit /b 0
