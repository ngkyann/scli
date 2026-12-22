@echo off
setlocal
cd /d "%~dp0"

for /f "usebackq delims=" %%V in ("Version") do set "VERSION=%%V"

set "REPOSITORY=%SCLI_REPOSITORY%"
if "%REPOSITORY%"=="" for /f "delims=" %%R in ('git remote get-url origin 2^>nul') do set "REPOSITORY=%%R"
if "%REPOSITORY%"=="" set "REPOSITORY=unknown"
set "REPOSITORY=%REPOSITORY:https://github.com/=%"
set "REPOSITORY=%REPOSITORY:git@github.com:=%"
set "REPOSITORY=%REPOSITORY:.git=%"
if "%REPOSITORY:~-1%"=="/" set "REPOSITORY=%REPOSITORY:~0,-1%"

set CGO_ENABLED=0
echo Resolving Go dependencies...
go mod tidy
if errorlevel 1 exit /b %errorlevel%

echo Running tests...
go test ./...
if errorlevel 1 exit /b %errorlevel%

echo Building SCLI %VERSION% for Windows...
go build -trimpath -ldflags "-s -w -X main.appVersion=%VERSION% -X main.appRepository=%REPOSITORY%" -o scli.exe .
if errorlevel 1 exit /b %errorlevel%

echo Done: %CD%\scli.exe
echo Run: scli.exe version