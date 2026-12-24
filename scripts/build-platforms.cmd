@echo off
powershell.exe -NoProfile -File "%~dp0build-platforms.ps1" %*
exit /b %errorlevel%
