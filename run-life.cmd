@echo off
setlocal
set "ROOT=%~dp0"
if /I "%~1"=="python" goto :python
if /I "%~1"=="go" goto :go
echo Life - выбор версии игры:
echo   1 - Python
echo   2 - Go
set "choice="
set /p "choice=Введите 1 или 2: "
if "%choice%"=="1" goto :python
if "%choice%"=="2" goto :go
echo Неверный выбор.
exit /b 2

:python
if not exist "%ROOT%apps\python\main.py" (
  echo Python-версия не найдена: apps\python\main.py
  exit /b 1
)
python "%ROOT%apps\python\main.py" %2 %3 %4 %5 %6 %7 %8 %9
exit /b %ERRORLEVEL%

:go
if not exist "%ROOT%apps\go\bin\life-go.exe" (
  echo Go-версия не собрана. Соберите: cd apps\go ^&^& go build -o bin\life-go.exe .
  exit /b 1
)
"%ROOT%apps\go\bin\life-go.exe" %2 %3 %4 %5 %6 %7 %8 %9
exit /b %ERRORLEVEL%
