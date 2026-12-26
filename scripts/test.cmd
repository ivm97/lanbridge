@echo off
setlocal

cd /d "%~dp0\.."

where go >nul 2>&1
if errorlevel 1 (
	echo go not found in PATH
	exit /b 1
)

net session >nul 2>&1
if errorlevel 1 (
	echo Run this script from an elevated Command Prompt: Run as administrator.
	exit /b 1
)

go test ./... %*
exit /b %ERRORLEVEL%
