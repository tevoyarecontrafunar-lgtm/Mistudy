# ♟️ Mistudy PC — Aplicación Nativa de Escritorio (Windows 64-bit)

Versión **100 % nativa de escritorio** de Mistudy (v5.0.2), construida en **Go + Fyne v2 (OpenGL)** con **Stockfish 11 nativo embebido**.

- **Cero navegador y cero web**: sin servidor HTTP `localhost`, sin `net/http`, sin Electron, sin WebView2/CEF, sin HTML/CSS/JS y sin ventana de consola (`-H=windowsgui`).
- **Ejecutable portable único**: `Mistudy-PC.exe` (empaquetado en `Mistudy-PC-windows-x64.zip` junto con `LEEME-PC.txt`), enlazado estáticamente (`-extldflags=-static`).
- **100 % compatible con `listudy_data/`**: lee y escribe el mismo formato `studies.json`, `study_pgn/*.pgn`, `progress/*.json` (incluyendo compatibilidad exacta con `string_hash`), `stats.json` y backups `.zip` que la versión portable anterior.
- **Carpeta independiente**: todo vive en `desktop-pc/` sin modificar `portable/` ni `elixir-server/`.

## 📦 Descarga y uso
1. Extrae `Mistudy-PC-windows-x64.zip`.
2. Si ya tienes datos previos, copia tu carpeta `listudy_data/` junto a `Mistudy-PC.exe`.
3. Haz doble clic en `Mistudy-PC.exe`.

## 🛠️ Compilar desde el código fuente

```bash
cd desktop-pc
# 1. Regenerar assets PNG y compilar Stockfish 11 estático para Windows
bash scripts/prepare_assets.sh

# 2. Ejecutar tests unitarios, de integración, UCI y UI headless
go test -v ./...

# 3. Compilar Mistudy-PC.exe para Windows x64 y empaquetar .zip
# (en Linux usa automáticamente clang + x86_64-w64-mingw32-ld si están instalados)
bash build-windows.sh
```

En Windows con MinGW-w64 / MSYS2 instalado puedes ejecutar `build-windows.bat`.

## 📄 Licencia
**AGPL-3.0**, igual que Mistudy / ArneVogel/listudy. Datos ECO de `lichess-org/chess-openings` (CC0).
