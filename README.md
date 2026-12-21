# ♟️ Mistudy — Unofficial Offline Fork of Listudy

**English** | [Español](README.es.md)

**Mistudy** is an unofficial, **100% local and offline** fork of [ArneVogel/listudy](https://github.com/ArneVogel/listudy) with **no game count or PGN size limits**. It includes a portable **Go** server (compiles to a standalone executable with no external dependencies) alongside the **JavaScript/Webpack** frontend source and the **Elixir/Phoenix/Docker** server.

> Compiled binaries (`.exe`, `.apk`, `.zip`) are not stored in this repository. Build from source using the instructions below (or use GitHub Releases if published).

---

## ✨ Features (v1–v5)

### v1–v3 — Unlimited Base & Study Suite
- No 50 KB PGN limit and no chapter count limit (`listudy_data/progress/` + IndexedDB).
- Instant chapter search with `◀` / `▶`, `🎲 Random position`, `✏️ Edit variation PGN`, and `Retry from mistake` (including automatic mode).
- `▶ Play line`, **full ECO opening tree `A00`–`E99`** (500 codes / 3,865 offline variations), `✂️ Split into chapters`, `🔥 Review weak lines` (SRS with calendar), live Stockfish evaluation, and visual move tree.

### v4 — Tactics, Blindfold, Blitz, Auditor & Statistics
- **🧩 Import tactics from PGN (`[FEN "..."]`)**
- **🙈 Blindfold mode** (+ `👁 Peek 1.5s` and Spanish/English SAN input)
- **⏱ Configurable Blitz timer**
- **⚔️ Continue vs Stockfish** (with Elo selector)
- **🔍 Repertoire Auditor** (`/en/audit`, `/es/audit`)
- **🎨 Visual notes & arrows editor** (`[%cal]`, `[%csl]`, `{...}`)
- **📊 Statistics & Top 10 most missed moves** (`/en/stats`, `/es/stats`)
- **🎨 Visual themes + custom background color**, `🎲 Random review`, and `🎯 Review selection`.

### v5.0.2 — Universal PGN Compatibility
- Two-stage parser (698 chapters in < 1 s, lazy validation per chapter).
- Compatible with PGNs exported from standard platforms and editors (including Informant notation, Spanish SAN, null moves `--`, comment-only chapters, BOM/Latin-1/CRLF encoding, and automatic repair of malformed FENs).

### v5 — Project Finalization
1. **Depth Trainer & `🔑 Key moves only` (`K`)**: per-study max depth selector (`Full | 6 | 8 | 10 | 12 | 16 moves`) and mode that skips routine moves, pausing only on `!`, `!!`, `!?` (`$1`, `$3`, `$5`) or moves with comments/arrows.
2. **Smart `Alt Move` / Transposition detector**: checks by normalized FEN whether a played move exists in another variation or chapter of the same study, showing a non-punitive yellow notice (`#warning_box`) without penalizing SRS or breaking your streak.
3. **Chunked *Learn* mode (`L`) + SRS pace + Pause chapters + Daily goal**: cumulative training in 4-move blocks (demonstration + blind recall), SRS interval multiplier (`×1.5`, `×1.0`, `×0.5`), `⏸ Pause` chapters, and a configurable daily goal bar.
4. **Local Stockfish verdict in the Auditor (`/en/audit`, `/es/audit`)**: classifies deviations offline using `stockfish.wasm` (`🔴 Blunder > 1.0`, `🟠 Inaccuracy`, `🟢 Playable alternative`).
5. **1-click `.zip` Backup & Restore**: `GET /api/backup/export` and `POST /api/backup/restore` (merge or replace without restarting).
6. **Full offline customization**: boards *Tournament Green*, *Wood / Walnut*, *Classic Blue*, *Slate Gray*, *Classic Brown*, and *Glass / Crystal*; pieces *Cburnett*, *Merida*, *Alpha*, *Neo*, *Classic*, and *Glass / Crystal*; individual sound mixer (4 events); and direct **`⬇ Download PGN`** export.
7. **Three UX upgrades**: centered **Zen Mode (`Z`)**, **Blitz Trainer** selector with visual timer bar beneath the board and non-blocking timeout, and a quick-action bar (`📋 FEN`, flip `F`, hint `H`, reset `R`, search `/`, help `?`).

---

## 🛠️ Build from Source

```bash
# 1. Build Webpack frontend + sync static assets
cd elixir-server/assets
npm install
npm run deploy
cp -rf ../priv/static/js/* ../../portable/static/js/
cp -rf ../priv/static/css/* ../../portable/static/css/
cp -rf ../priv/static/images/* ../../portable/static/images/

# 2. Build portable Windows executable (Go 1.22+)
cd ../../portable
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags="-s -w" -o mistudy-portable.exe .
```

To run natively on Linux/macOS, omit `GOOS=windows` and build with `go build -o mistudy-portable .`.

---

## 📄 License & Attributions
This project is an **unofficial fork** of Listudy and is distributed under the **AGPL-3.0** license (see [LICENSE](LICENSE)).

- **Listudy** — [ArneVogel/listudy](https://github.com/ArneVogel/listudy) (AGPL-3.0)
- **Stockfish / `stockfish.wasm`** — [stockfishchess.org](https://stockfishchess.org/) (GPL-3.0)
- **ECO opening data** — [lichess-org/chess-openings](https://github.com/lichess-org/chess-openings) (CC0)
- **Piece sets, fonts & sounds** inherited from Listudy / Lichess (including `cburnett`, `merida`, `alpha`, and other open-source assets under their respective licenses).

*Disclaimer: Mistudy is an independent project and is not affiliated with, endorsed by, or sponsored by Arne Vogel, Listudy, Lichess, or any commercial platform.*
