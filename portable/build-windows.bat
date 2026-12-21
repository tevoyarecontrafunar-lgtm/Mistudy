@echo off
title Compilar Mistudy Portable (.exe)
echo Compilando mistudy-portable.exe para Windows (64-bit)...
set CGO_ENABLED=0
set GOOS=windows
set GOARCH=amd64
go build -ldflags="-s -w" -o mistudy-portable.exe .
if %ERRORLEVEL% EQU 0 (
    echo.
    echo [OK] Compilado exitosamente: mistudy-portable.exe
) else (
    echo.
    echo [ERROR] Asegúrate de tener Go instalado desde https://go.dev/dl/
)
pause
