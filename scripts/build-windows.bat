@echo off
setlocal DisableDelayedExpansion
cd /d "%~dp0.."

set "BUILD_VERSION="
if not "%SCLI_VERSION%"=="" (
  set "BUILD_VERSION=%SCLI_VERSION%"
) else if not "%VERSION%"=="" (
  set "BUILD_VERSION=%VERSION%"
) else (
  for /f "usebackq delims=" %%V in ("Version") do set "BUILD_VERSION=%%V"
)
for /f "tokens=*" %%T in ("%BUILD_VERSION%") do set "BUILD_VERSION=%%T"
if "%BUILD_VERSION%"=="" (
  echo Invalid empty version. >&2
  exit /b 1
)
if /i "%BUILD_VERSION:~0,1%"=="v" set "BUILD_VERSION=%BUILD_VERSION:~1%"
if "%BUILD_VERSION%"=="" (
  echo Invalid version. >&2
  exit /b 1
)

set "REPOSITORY=%SCLI_REPOSITORY_URL%"
if "%REPOSITORY%"=="" set "REPOSITORY=%SCLI_REPOSITORY%"
if "%REPOSITORY%"=="" for /f "delims=" %%R in ('git remote get-url origin 2^>nul') do set "REPOSITORY=%%R"
if "%REPOSITORY%"=="" set "REPOSITORY=https://github.com/ngkyann/scli"
if /i "%REPOSITORY:~0,15%"=="git@github.com:" set "REPOSITORY=https://github.com/%REPOSITORY:~15%"
if /i "%REPOSITORY:~0,18%"=="http://github.com/" set "REPOSITORY=https://github.com/%REPOSITORY:~18%"
:trim_slash_1
if "%REPOSITORY:~-1%"=="/" (
  set "REPOSITORY=%REPOSITORY:~0,-1%"
  goto trim_slash_1
)
if /i "%REPOSITORY:~-4%"==".git" set "REPOSITORY=%REPOSITORY:~0,-4%"
:trim_slash_2
if "%REPOSITORY:~-1%"=="/" (
  set "REPOSITORY=%REPOSITORY:~0,-1%"
  goto trim_slash_2
)
if /i not "%REPOSITORY:~0,8%"=="https://" (
  if /i not "%REPOSITORY:~0,7%"=="http://" (
    if /i not "%REPOSITORY:~0,4%"=="git@" (
      set "REPOSITORY=https://github.com/%REPOSITORY%"
    )
  )
)

set "GOOS=windows"
set "GOARCH="
set "CGO_ENABLED=0"
echo Verifying Go dependencies...
go mod verify
if %errorlevel% neq 0 exit /b %errorlevel%

echo Running tests...
go test ./...
if %errorlevel% neq 0 exit /b %errorlevel%

echo Building SCLI %BUILD_VERSION% for Windows...
go build -trimpath -ldflags "-s -w -X main.appVersion=%BUILD_VERSION% -X main.appRepository=%REPOSITORY%" -o scli.exe .
if %errorlevel% neq 0 exit /b %errorlevel%

echo Done: %CD%\scli.exe
echo Run: scli.exe version
