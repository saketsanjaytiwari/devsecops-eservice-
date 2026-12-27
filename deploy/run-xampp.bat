@echo off
rem Runs the app on this computer without Docker: XAMPP database + Go + Python.
rem Start MySQL in the XAMPP Control Panel first. No login in this mode.
cd /d "%~dp0\.."

set "MYSQL=C:\xampp\mysql\bin\mysql.exe"
if not exist "%MYSQL%" (echo XAMPP was not found in C:\xampp & pause & exit /b 1)
where go >nul 2>&1 || (echo Go was not found. & pause & exit /b 1)
set "PY=py"
where py >nul 2>&1 || set "PY=python"

"%MYSQL%" -u root --protocol=tcp -P 3306 < backend\schema.sql
if errorlevel 1 (echo Could not reach the database. Start MySQL in XAMPP, then run this again. & pause & exit /b 1)

start "frontend - close to stop" %PY% -m http.server 5500 --bind 127.0.0.1 --directory frontend

set "DATABASE_DSN=root:@tcp(127.0.0.1:3306)/eservice?parseTime=true"
cd backend
echo Open http://localhost:5500 once you see "API listening". Close both windows to stop.
go run .
pause
