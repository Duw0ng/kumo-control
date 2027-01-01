@echo off
chcp 65001 >nul
title Kumo Control
cd /d "%~dp0"
where node >nul 2>nul
if errorlevel 1 (
  echo Falta Node.js: https://nodejs.org
  pause
  exit /b 1
)
node iniciar.mjs
pause
