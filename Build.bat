@echo off
rem ===========================================================================
rem  EVTX Log Viewer - local build (pure batch, no PowerShell)
rem
rem  Compiles EVTX_Log_Viewer.exe on THIS PC from the included source code.
rem  A locally compiled EXE has no "Mark of the Web", so SmartScreen does not
rem  flag it. The EXE has no console window: double-click it and only your
rem  browser opens.
rem
rem  Uses only tools built into Windows 10 (1803+) / 11:
rem    curl.exe  - downloads the portable Go toolchain from Google (one time)
rem    certutil  - verifies the download against the SHA-256 pinned below
rem    tar.exe   - unzips it
rem  Nothing is installed and no admin rights are needed; the toolchain is
rem  kept in .toolchain\ next to this file.
rem
rem  Usage:
rem    Build.bat                         build (downloads Go if needed)
rem    Build.bat C:\path\go1.27.5.windows-amd64.zip   use a Go zip you copied (offline PC)
rem    Build.bat /clean                  delete .toolchain after building
rem    Build.bat /run                    start the viewer after building
rem    Build.bat /test                   run the test suite before building
rem    Build.bat /nopause                do not wait for a key at the end (scripts)
rem    Build.bat /?                      show this list
rem    Behind a proxy:  set HTTPS_PROXY=http://proxy:8080  before running.
rem ===========================================================================
setlocal EnableExtensions
cd /d "%~dp0"

rem  Go version and its official SHA-256 (from https://go.dev/dl/). The zip is
rem  used only if it matches. repo_test.go checks the version matches go.mod.
set "GOVER=1.27.5"
set "EXPECTED=d32fac0b088b92c35df5c230fd5e8a71f3b68c5196c5c53dd349cbcb989e1847"
set "GOFILE=go%GOVER%.windows-amd64.zip"
set "ROOT=%~dp0"
set "TOOL=%ROOT%.toolchain"
set "OUT=%ROOT%EVTX_Log_Viewer.exe"
set "GOZIP="
set "CLEAN="
set "RUNAFTER="
set "GOEXE="
set "RUNTESTS="
set "NOPAUSE="
set "STARTED=%TIME%"

:args
if "%~1"=="" goto args_done
if "%~1"=="/?" goto usage
if /i "%~1"=="/help" goto usage
set "ARG=%~1"
if /i "%~1"=="/clean" (
  set "CLEAN=1"
) else if /i "%~1"=="/run" (
  set "RUNAFTER=1"
) else if /i "%~1"=="/test" (
  set "RUNTESTS=1"
) else if /i "%~1"=="/nopause" (
  set "NOPAUSE=1"
) else if "%ARG:~0,1%"=="/" (
  call :fail "Unknown option %~1 - run Build.bat /? for the list."
  goto end
) else (
  set "GOZIP=%~f1"
)
shift
goto args
:args_done

set "SRC=%ROOT%source"
if exist "%ROOT%go.mod" set "SRC=%ROOT%"
if not exist "%SRC%\go.mod" (
  call :fail "Source code not found next to Build.bat. If you opened Build.bat from inside a zip, extract the whole zip to a folder first, then run it from there."
  goto end
)

echo.
echo   EVTX Log Viewer - local build
echo   source : %SRC%
echo   output : %OUT%

rem ---------------------------------------------------------------- 1. find Go
echo.
echo ==^> Looking for Go 1.26 or newer
if defined GOZIP goto get_go

rem a) portable copy from an earlier run
if exist "%TOOL%\go\bin\go.exe" (
  call :check_version "%TOOL%\go\bin\go.exe"
  if not errorlevel 1 (
    set "GOEXE=%TOOL%\go\bin\go.exe"
    echo     using portable Go from .toolchain
    goto build
  )
)
rem b) Go installed on PATH
for /f "delims=" %%G in ('where go.exe 2^>nul') do (
  if not defined GOEXE (
    call :check_version "%%G"
    if not errorlevel 1 set "GOEXE=%%G"
  )
)
if not defined GOEXE goto no_installed_go
echo     using installed Go: %GOEXE%
goto build
:no_installed_go
echo     not found - a portable copy will be downloaded

rem ---------------------------------------------------------------- 2. get portable Go
:get_go
if not exist "%TOOL%" mkdir "%TOOL%"
if defined GOZIP goto have_zip

where curl.exe >nul 2>&1
if errorlevel 1 (
  call :fail "curl.exe not found (needs Windows 10 1803 or newer). Download %GOFILE% from https://go.dev/dl/ and run: Build.bat C:\path\%GOFILE%"
  goto end
)
where tar.exe >nul 2>&1
if errorlevel 1 (
  call :fail "tar.exe not found (needs Windows 10 1803 or newer)."
  goto end
)

set "GOZIP=%TOOL%\%GOFILE%"
if exist "%GOZIP%" (
  call :hash "%GOZIP%"
  call :same_hash
  if not errorlevel 1 (
    echo     reusing the zip downloaded earlier
    goto verified
  )
)
echo.
echo ==^> Downloading portable Go %GOVER% from Google (about 75 MB, one time only)
call :fetch "https://dl.google.com/go/%GOFILE%" "%GOZIP%"
if errorlevel 1 call :fetch "https://go.dev/dl/%GOFILE%" "%GOZIP%"
if errorlevel 1 (
  call :fail "Download failed. Check internet/proxy, or download %GOFILE% from https://go.dev/dl/ and run: Build.bat C:\path\%GOFILE%"
  goto end
)
call :hash "%GOZIP%"
call :same_hash
if errorlevel 1 (
  del /q "%GOZIP%" >nul 2>&1
  call :fail "Checksum mismatch - the download was corrupted or altered. Expected %EXPECTED%, got %ACTUAL%."
  goto end
)
:verified
echo     SHA-256 verified: %EXPECTED%
goto extract

:have_zip
echo.
echo ==^> Using the Go zip you provided
if not exist "%GOZIP%" (
  call :fail "File not found: %GOZIP%"
  goto end
)
call :hash "%GOZIP%"
echo     SHA-256 %ACTUAL%
for %%Z in ("%GOZIP%") do set "GIVEN=%%~nxZ"
if /i not "%GIVEN%"=="%GOFILE%" (
  echo     not Go %GOVER%, so compare this hash yourself with https://go.dev/dl/
  goto extract
)
call :same_hash
if errorlevel 1 (
  call :fail "%GIVEN% does not match its official SHA-256. Download it again from https://go.dev/dl/"
  goto end
)
echo     matches the official SHA-256

:extract
echo.
echo ==^> Extracting Go into .toolchain
if exist "%TOOL%\go" rmdir /s /q "%TOOL%\go"
tar.exe -xf "%GOZIP%" -C "%TOOL%"
if errorlevel 1 (
  call :fail "Could not extract %GOZIP%."
  goto end
)
if not exist "%TOOL%\go\bin\go.exe" (
  call :fail "go.exe not found after extracting - is this a go*.windows-amd64.zip file?"
  goto end
)
call :check_version "%TOOL%\go\bin\go.exe"
if errorlevel 1 (
  call :fail "This Go version is too old; 1.26 or newer is required."
  goto end
)
set "GOEXE=%TOOL%\go\bin\go.exe"

rem ---------------------------------------------------------------- 3. build
:build
echo.
echo ==^> Compiling EVTX_Log_Viewer.exe (offline)
set "GOOS=windows"
set "GOARCH=amd64"
set "CGO_ENABLED=0"
set "GOTOOLCHAIN=local"
set "GOPROXY=off"
set "GOFLAGS=-mod=mod"
set "GOTELEMETRY=off"
set "GOCACHE=%TOOL%\cache"
set "GOPATH=%TOOL%\gopath"
if exist "%OUT%" del /q "%OUT%" >nul 2>&1
if exist "%OUT%" (
  call :fail "EVTX_Log_Viewer.exe is in use. Stop the viewer with the power button in the app, then run Build.bat again."
  goto end
)
pushd "%SRC%"
if not defined RUNTESTS goto compile
echo     running the tests first...
"%GOEXE%" test -count=1 ./...
if errorlevel 1 (
  popd
  call :fail "The tests failed, so nothing was built (see the messages above)."
  goto end
)
:compile
"%GOEXE%" build -trimpath -buildvcs=false -ldflags "-s -w -H windowsgui" -o "%OUT%" .
set "BUILDERR=%errorlevel%"
popd
if not "%BUILDERR%"=="0" (
  call :fail "go build failed with exit code %BUILDERR% (see the messages above)."
  goto end
)
if not exist "%OUT%" (
  call :fail "The EXE was not produced."
  goto end
)
call :hash "%OUT%"
echo     SHA-256 %ACTUAL%

rem ---------------------------------------------------------------- 4. tidy up
if defined CLEAN (
  echo.
  echo ==^> Removing .toolchain
  rmdir /s /q "%TOOL%" >nul 2>&1
)

echo.
for %%S in ("%OUT%") do set /a "MB=%%~zS/1048576"
echo   Done: %OUT%  (%MB% MB, started %STARTED:~0,8%, finished %TIME:~0,8%)
echo   Double-click it to start - only your browser opens, no console window.
echo   It was compiled on this PC, so SmartScreen will not flag it.
if not defined CLEAN echo   (Go stays in .toolchain for fast rebuilds; run "Build.bat /clean" to remove it.)
echo.
if defined RUNAFTER start "" "%OUT%"
set "RC=0"
goto end_ok

rem ===========================================================================
rem  helpers
rem ===========================================================================

rem :fetch "url" "outfile" [quiet]  -> errorlevel 0 on success
rem  Corporate networks often block the certificate revocation (CRL/OCSP)
rem  servers, which makes Windows curl fail with CRYPT_E_REVOCATION_OFFLINE.
rem  In that case retry once with --ssl-no-revoke: the certificate itself is
rem  still validated, and every download is verified against Google's
rem  published SHA-256 before it is used.
:fetch
set "CURLOPT=-fL --retry 3 --progress-bar"
if /i "%~3"=="quiet" set "CURLOPT=-fsSL --retry 3"
curl.exe %CURLOPT% -o "%~2" "%~1"
if not errorlevel 1 exit /b 0
echo     retrying without the certificate revocation check (blocked on this network)...
curl.exe %CURLOPT% --ssl-no-revoke -o "%~2" "%~1"
if not errorlevel 1 exit /b 0
exit /b 1

rem :check_version "path\go.exe"  -> errorlevel 0 if Go >= 1.26
:check_version
set "GV="
set "GMAJ="
set "GMIN="
for /f "tokens=3" %%V in ('call "%~1" version 2^>nul') do set "GV=%%V"
if not defined GV exit /b 1
set "GV=%GV:go=%"
for /f "tokens=1,2 delims=." %%A in ("%GV%") do (
  set "GMAJ=%%A"
  set "GMIN=%%B"
)
if not defined GMIN exit /b 1
set /a "GMAJ=GMAJ+0, GMIN=GMIN+0" 2>nul
if %GMAJ% GTR 1 exit /b 0
if %GMAJ% EQU 1 if %GMIN% GEQ 26 exit /b 0
exit /b 1

rem :hash "file"  -> ACTUAL = lower/upper hex SHA-256 without spaces
:hash
set "ACTUAL="
for /f "skip=1 delims=" %%L in ('certutil -hashfile "%~1" SHA256 2^>nul') do (
  if not defined ACTUAL set "ACTUAL=%%L"
)
if defined ACTUAL set "ACTUAL=%ACTUAL: =%"
exit /b 0

rem :same_hash  -> errorlevel 0 if ACTUAL equals EXPECTED (case-insensitive)
:same_hash
if not defined ACTUAL exit /b 1
if /i "%ACTUAL%"=="%EXPECTED%" exit /b 0
exit /b 1

:fail
echo.
echo   BUILD FAILED: %~1
set "RC=1"
exit /b 1

:end
echo.
if not defined NOPAUSE pause
endlocal & exit /b 1

:end_ok
if not defined NOPAUSE pause
endlocal & exit /b 0

:usage
echo.
echo   Build.bat            build EVTX_Log_Viewer.exe (downloads portable Go once)
echo   Build.bat FILE.zip   build with a Go zip you copied here (offline PC)
echo     /run       start the viewer after building
echo     /test      run the tests before building
echo     /clean     delete the downloaded Go afterwards
echo     /nopause   do not wait for a key at the end
echo.
echo   Behind a proxy, first run:  set HTTPS_PROXY=http://proxy:8080
endlocal & exit /b 0
