@echo off
set "LG_WHY=no-python"
if /i "%~1"=="codex" goto native
if /i "%~1"=="claude" goto native
goto python_hook
:native
if not exist "%~dp0..\..\release\install.json" goto python_hook
if not exist "%~dp0..\..\release\go-binaries.json" goto python_hook
set "LG_WHY=no-native-hook"
if not exist "%~dp0..\..\bin\lg-hook.exe" goto missing
"%~dp0..\..\bin\lg-hook.exe" %*
exit /b %errorlevel%
:python_hook
py -3 -c "" >nul 2>&1
if errorlevel 1 goto try_python
py -3 "%~dp0run.py" %*
exit /b
:try_python
python -c "" >nul 2>&1
if errorlevel 1 goto try_python3
python "%~dp0run.py" %*
exit /b
:try_python3
python3 -c "" >nul 2>&1
if errorlevel 1 goto missing
python3 "%~dp0run.py" %*
exit /b
:missing
if not exist "%USERPROFILE%\.legion" mkdir "%USERPROFILE%\.legion" >nul 2>&1
>>"%USERPROFILE%\.legion\hook-errors.log" echo %DATE% %TIME% %LG_WHY% %*
echo legion: no hook program can run here [%LG_WHY%]; Legion checks nothing in this session. 1>&2
if /i not "%~2"=="session_start" exit /b 0
echo [legion] No Legion hook can run on this machine [%LG_WHY%]. This session has no shell gate, no edit guard and no stop check. Work may continue. Tell the user the hooks are not running, and report nothing as verified unless lg-verify recorded it for this tree. A push and a Rust build are still checked by the git hook and the gate where those are installed.
exit /b 0
