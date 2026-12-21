@echo off
title Compilar Mistudy PC (.exe nativo)
echo Compilando Mistudy-PC.exe para Windows (64-bit GUI nativo)...
set CGO_ENABLED=1
set GOOS=windows
set GOARCH=amd64
if not exist dist mkdir dist
go build -trimpath -ldflags="-H=windowsgui -s -w -extldflags=-static" -o dist\Mistudy-PC.exe ./cmd/mistudy-pc
if %ERRORLEVEL% EQU 0 (
    echo.
    echo [OK] Compilado exitosamente: dist\Mistudy-PC.exe
) else (
    echo.
    echo [ERROR] Asegurate de tener Go 1.24+ y GCC (MinGW-w64 / MSYS2) en PATH.
)
pause
