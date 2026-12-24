@echo off
node "%~dp0build-frontend.mjs" web
exit /b %errorlevel%
