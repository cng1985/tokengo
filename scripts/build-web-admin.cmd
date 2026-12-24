@echo off
node "%~dp0build-frontend.mjs" web-admin
exit /b %errorlevel%
