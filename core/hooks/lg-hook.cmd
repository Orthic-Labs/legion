@echo off
if /i "%~1"=="codex" goto native
if /i "%~1"=="claude" goto native
goto python_hook
:native
if not exist "%~dp0..\..\release\install.json" goto python_hook
if not exist "%~dp0..\..\release\go-binaries.json" goto python_hook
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
exit /b 0
