@echo off
py -3 -c "" >nul 2>&1 && (py -3 "%~dp0run.py" %* & exit /b %errorlevel%)
python -c "" >nul 2>&1 && (python "%~dp0run.py" %* & exit /b %errorlevel%)
python3 -c "" >nul 2>&1 && (python3 "%~dp0run.py" %* & exit /b %errorlevel%)
exit /b 0
