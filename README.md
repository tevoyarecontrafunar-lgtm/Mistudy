# ♟️ Listudy Unlimited & Portable (Edición Sin Límites — v5.0.3)

Versión completa, **100 % local y offline** (cero dependencias en la nube) y **sin límite de partidas ni tamaño de PGN**, basada en [ArneVogel/listudy](https://github.com/ArneVogel/listudy). Incluye el servidor portable en **Go** (compila `listudy-portable.exe` para Windows sin dependencias) y el código fuente del frontend **JavaScript/Webpack** + servidor **Elixir/Phoenix/Docker**.

> El ejecutable portable ya compilado se distribuye por separado en `listudy-portable-windows.zip` (< 20 MB) para mantener este repositorio ligero en GitHub.

---

## ✨ Funciones Completas (v1–v5)

### v1–v3 — Base Sin Límites & Suite de Estudio
- Sin límite de 50 KB por PGN ni de número de capítulos (`listudy_data/progress/` + IndexedDB).
- Buscador instantáneo de capítulos con `◀` / `▶`, `🎲 Posición aleatoria`, `✏️ Editar PGN de la variante`, `Repetir desde el error` (+ automático).
- `▶ Reproducir línea`, **Árbol ECO completo `A00`–`E99`** (500 códigos / 3.865 variantes offline), `✂️ Separar en capítulos`, `🔥 Repasar débiles` (SRS con calendario), Stockfish en vivo y árbol visual de jugadas.

### v4 — Táctica, Ciegas, Blitz, Auditor y Estadísticas
- **🧩 Importar Táctica desde PGN (`[FEN "..."]`)**, **🙈 Modo a Ciegas** (+ `👁 Espiar 1.5s` y SAN español/inglés), **⏱ Temporizador Blitz** configurable, **⚔️ Seguir vs Stockfish** (con selector de Elo), **🔍 Auditor de Repertorio** (`/es/audit`), **🎨 Editor visual de notas y flechas** (`[%cal]`, `[%csl]`, `{...}`), **📊 Estadísticas & Top 10 más falladas** (`/es/stats`), **🎨 Temas visuales + color libre**, `🎲 Repasar al azar` y `🎯 Repasar selección`.

### v5.0.3 — Set de piezas Glass 3D
- Nuevo set de piezas offline **Glass 3D** (`glass_3d`, PNG `300×300`) añadido al selector visual de estilos y a los ajustes de tablero (PC y Android APK).

### v5.0.2 — Compatibilidad universal de PGN
- Parser de dos etapas (698 capítulos en < 1 s, validación perezosa por capítulo).
- Chessable/ChessBase/Informant, SAN en español, jugadas nulas `--`, capítulos solo de notas, BOM/Latin-1/CRLF y reparación de FEN corruptos.

### v5 — Cierre del Proyecto
1. **Depth Trainer y `🔑 Solo jugadas clave` (`K`)**: selector de profundidad máxima por estudio (`Completa | 6 | 8 | 10 | 12 | 16 jug.`) y modo que omite jugadas rutinarias deteniéndose solo en `!`, `!!`, `!?` (`$1`, `$3`, `$5`) o jugadas con comentarios/flechas.
2. **Detector inteligente `Alt Move` / Transposiciones**: identifica por FEN normalizado si una jugada existe en otra variante o capítulo del estudio mostrando un aviso amarillo no punitivo (`#warning_box`) sin penalizar el SRS ni romper la racha.
3. **Modo *Learn* por tramos (`L`) + Ritmo SRS + Pausar capítulos + Meta diaria**: entrenamiento acumulativo de 4 en 4 jugadas (demostración + prueba sin pistas), multiplicador de intervalos SRS (`×1.5`, `×1.0`, `×0.5`), `⏸ Pausar` capítulos y barra de meta diaria configurable.
4. **Veredicto Stockfish local en el Auditor (`/es/audit`)**: clasifica desviaciones con `stockfish.wasm` offline (`🔴 Error grave > 1.0`, `🟠 Imprecisión`, `🟢 Alternativa jugable`).
5. **Backup y Restauración completa `.zip` en 1 clic**: `GET /api/backup/export` y `POST /api/backup/restore` (combinar o reemplazar sin reiniciar).
6. **Personalización total offline**: tableros *Chess.com* + *Cristal / Glass*, piezas *Alpha*, *Neo*, *Clásico Chess.com* y *Cristal / Glass*, mezclador individual de sonidos (4 eventos) y descarga directa **`⬇ Descargar PGN`**.
7. **Tres mejoras UX**: **Modo Zen (`Z`)** centrado, selector **Blitz Trainer** con barra visual bajo el tablero y timeout no bloqueante, y mini-barra rápida (`📋 FEN`, girar `F`, pista `H`, reiniciar `R`, buscador `/`, ayuda `?`).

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
