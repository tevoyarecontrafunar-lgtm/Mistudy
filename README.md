# ♟️ Listudy / Mistudy Unlimited & Portable (Edición Sin Límites — v5.5)

Versión completa, **100 % local y offline** (cero dependencias en la nube) y **sin límite de partidas ni tamaño de PGN**, basada en [ArneVogel/listudy](https://github.com/ArneVogel/listudy). Incluye el servidor portable en **Go** (compila `listudy-portable.exe` para Windows sin dependencias y el `.so` para Android con `-tags external_static`) y el código fuente del frontend **JavaScript/Webpack** + servidor **Elixir/Phoenix/Docker**.

> El ejecutable portable ya compilado se distribuye por separado en `listudy-portable-windows-v5.5.zip` (< 20 MB) para mantener este repositorio ligero en GitHub.

---

## ✨ Funciones Completas (v1–v5.5)

### v5.5 — Colección completa de Assets (Mistudy `Assets.rar`)
- **29 tableros nuevos** (WebP 640 px) y **40 sets de piezas nuevos** (WebP nativos, incluidos *3D Staunton*, *3D Plastic*, *3D ChessKid*, *Real 3D*, *Gothic*, *Wood*, *Marble*, *Metal*, *Neon*, *Space*, *Ocean*, *Tigers*, *Vintage*, etc.) — **509 archivos WebP (~1.69 MB total)**, 100 % offline. *(Se omite `overlay.png` por ser una capa semitransparente alfa 128–144.)*
- **Galerías con buscador instantáneo** en el modal **Apariencia y Ajustes** y opciones completas en el selector clásico de tablero y piezas.
- **Modo `external_static` en Go (`-static-zip` / `-static-dir`)** para Android APK: empaqueta `assets/static/` una sola vez dentro del APK en lugar de triplicarlo en los 3 `.so`, manteniendo el APK muy por debajo de 20 MB.

### v5.0.3 — Nuevo set de piezas Cristal 3D (Chess.com)
- Añadido el set `glass_3d` (*Cristal 3D (Chess.com)*): 12 piezas PNG originales (`chess_pieces_glass.zip`), 100 % offline.

### v5.0.2 — Compatibilidad universal de PGN
- Parser de dos etapas (698 capítulos en < 1 s, validación perezosa por capítulo).
- Chessable/ChessBase/Informant, SAN en español, jugadas nulas `--`, capítulos solo de notas, BOM/Latin-1/CRLF y reparación de FEN corruptos.

### v1–v5 — Suite completa de entrenamiento
- Sin límite de tamaño PGN ni capítulos (`listudy_data/progress/` + IndexedDB), buscador de capítulos, posición aleatoria, editor PGN de variante, `Repetir desde el error`, `▶ Reproducir línea`, **Árbol ECO `A00`–`E99`**, `✂️ Separar en capítulos`, `🔥 Repasar débiles` (SRS), **Táctica `[FEN]`**, **Modo a Ciegas**, **Blitz Trainer**, **Stockfish en vivo**, **Auditor `/es/audit`**, **Editor de notas y flechas**, **Estadísticas `/es/stats`**, **Depth Trainer & `🔑 Solo jugadas clave`**, **Alt Move / Transposiciones**, **Modo Learn**, **Backup `.zip`**, **Modo Zen (`Z`)** y utilidades rápidas (`FEN`, `F`, `H`, `R`, `/`, `?`).

---

## 🛠️ Compilar desde el Código Fuente

```bash
# 1. Compilar Frontend Webpack + sincronizar estáticos
cd elixir-server/assets
npm install
npm run deploy
cp -rf ../priv/static/js/* ../../portable/static/js/
cp -rf ../priv/static/css/* ../../portable/static/css/
cp -rf ../priv/static/images/* ../../portable/static/images/

# 2. Compilar ejecutable portable de Windows (Go 1.22+)
cd ../../portable
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags="-s -w" -o listudy-portable.exe .
```

---

## 📄 Licencia
**AGPL-3.0**, igual que [ArneVogel/listudy](https://github.com/ArneVogel/listudy). Datos ECO de [lichess-org/chess-openings](https://github.com/lichess-org/chess-openings) (CC0).
