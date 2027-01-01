@echo off
chcp 65001 >nul
title Firmar una version de Kumo
cd /d "%~dp0"
where node >nul 2>nul
if errorlevel 1 (
  echo Falta Node.js: https://nodejs.org
  pause
  exit /b 1
)
node firmar.mjs
pause
