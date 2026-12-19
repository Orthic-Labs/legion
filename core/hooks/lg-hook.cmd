@echo off
set "LG_WHY=no-install"
set "LG_CUR="
if not defined LEGION_HOME goto in_place
set "LG_WHY=no-install-at-LEGION_HOME"
if not exist "%LEGION_HOME%\current\share\legion\release.json" goto missing
set "LG_CUR=%LEGION_HOME%\current"
goto run_native
:in_place
if exist "%~dp0..\..\..\share\legion\release.json" if exist "%~dp0..\..\..\plugin\core\hooks\lg-hook.cmd" set "LG_CUR=%~dp0..\..\.."
if defined LG_CUR goto run_native
if defined LOCALAPPDATA if exist "%LOCALAPPDATA%\Orthic Labs\Legion\current\share\legion\release.json" set "LG_CUR=%LOCALAPPDATA%\Orthic Labs\Legion\current"
if defined LG_CUR goto run_native
if exist "%~dp0..\..\release\install.json" if exist "%~dp0..\..\release\go-binaries.json" set "LG_CUR=%~dp0..\.."
if defined LG_CUR goto run_native
if not exist "%~dp0..\..\legion-release.json" goto missing
if /i not "%~2"=="session_start" exit /b 0
echo [legion] The Legion plugin is loaded, but Legion itself is not installed on this machine, so no Legion hook checks anything in this session. To install it, the user runs in PowerShell: iwr -useb https://github.com/Orthic-Labs/legion/releases/latest/download/install.ps1 -OutFile "$env:TEMP\legion-install.ps1"; powershell -ExecutionPolicy Bypass -File "$env:TEMP\legion-install.ps1"
exit /b 0
:run_native
set "LG_WHY=no-native-hook"
if exist "%LG_CUR%\bin\lg-hook.exe" goto run_old
if not exist "%LG_CUR%\bin\legion.exe" goto missing
set "LEGION_PLUGIN_ROOT=%~dp0..\.."
"%LG_CUR%\bin\legion.exe" hook %*
if not errorlevel 9009 exit /b %errorlevel%
set "LG_WHY=native-hook-will-not-start"
goto missing
:run_old
rem An install from before 1.0.10 has no `legion hook`; run its own lg-hook.
set "LEGION_PLUGIN_ROOT=%~dp0..\.."
"%LG_CUR%\bin\lg-hook.exe" %*
if not errorlevel 9009 exit /b %errorlevel%
set "LG_WHY=native-hook-will-not-start"
goto missing
:missing
if not exist "%USERPROFILE%\.legion" mkdir "%USERPROFILE%\.legion" >nul 2>&1
>>"%USERPROFILE%\.legion\hook-errors.log" echo %DATE% %TIME% %LG_WHY% %*
echo legion: no hook program can run here [%LG_WHY%]; Legion checks nothing in this session. 1>&2
if /i not "%~2"=="session_start" exit /b 0
echo [legion] No Legion hook can run on this machine [%LG_WHY%]. This session has no shell gate, no edit guard and no stop check. Work may continue. Tell the user the hooks are not running, and report nothing as verified unless legion verify recorded it for this tree. A push and a Rust build are still checked by the git hook and the gate where those are installed.
exit /b 0
