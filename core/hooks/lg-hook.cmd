@echo off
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
