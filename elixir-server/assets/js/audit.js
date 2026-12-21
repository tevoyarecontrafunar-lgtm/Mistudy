require("regenerator-runtime/runtime");
const Chess = require("chess.js");

import { string_hash } from "./modules/hash.js";
import { load_saved_trees, save_trees_storage } from "./modules/localstorage.js";
import { tree_children } from "./modules/tree_utils.js";
import { analyze_chapter_srs } from "./modules/study_extras.js";
import {
    parse_pgn_to_trees_robust,
    ensure_chapter_tree_validated,
    flip_fen_turn,
    is_cached_trees_healthy,
    legacy_clean_pgn
} from "./modules/pgn_v52.js";

const DEFAULT_FEN = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1";
const PGN_TAG_RE = /^\[\s*([A-Za-z0-9_]+)\s+"((?:[^"\\]|\\.)*)"\s*\]\s*$/;

// v5.0.2: non-destructive cleanup (same as window.clean_pgn in the study page)
function cleanPgn(raw) {
    return String(raw || "")
        .replace(/\ufeff/g, "")
        .replace(/\r\n/g, "\n")
        .replace(/\r/g, "\n")
        .replace(/&gt;/g, ">")
        .replace(/&lt;/g, "<")
        .replace(/&quot;/g, '"')
        .replace(/&#39;/g, "'");
}

function splitPgnGames(rawPgn) {
    if (!rawPgn) return [];
    const lines = rawPgn.split(/\r?\n/);
    const games = [];
    let cur = [];
    let seenBody = false;
    let inBrace = false;

    for (const line of lines) {
        const trimmed = line.trim();
        const isHeader = !inBrace && PGN_TAG_RE.test(trimmed);
        if (isHeader && seenBody) {
            if (cur.length > 0) games.push(cur.join("\n").trim());
            cur = [line];
            seenBody = false;
        } else {
            cur.push(line);
            if (!isHeader && trimmed !== "") seenBody = true;
        }
        for (let i = 0; i < line.length; ++i) {
            const ch = line[i];
            if (!inBrace && ch === ";" && !isHeader) break;
            if (ch === "{") inBrace = true;
            else if (ch === "}") inBrace = false;
        }
    }
    if (cur.length > 0 && cur.join("").trim() !== "") {
        games.push(cur.join("\n").trim());
    }
    return games;
}

function normFenKey(fen) {
    return String(fen || DEFAULT_FEN).split(" ").slice(0, 4).join(" ");
}

// v5.0.2: chess.js 0.10.3 move("SAN") regenerates SAN for every legal move (very slow on
// 20k+ node courses). Resolve SAN -> {from,to} geometrically and let chess.js validate the
// much cheaper object form; fall back to the SAN parser for ambiguous/odd cases.
const FILES = "abcdefgh";
const FAST_SAN_RE = /^([NBRQK])?([a-h])?([1-8])?x?([a-h][1-8])(?:=?([QRBNqrbn]))?$/;
function sqName(f, r) { return FILES[f] + (r + 1); }
function canReach(c, type, f0, r0, f1, r1) {
    const df = f1 - f0, dr = r1 - r0;
    const adf = Math.abs(df), adr = Math.abs(dr);
    if (type === "n") return (adf === 1 && adr === 2) || (adf === 2 && adr === 1);
    if (type === "k") return adf <= 1 && adr <= 1 && (adf + adr) > 0;
    const straight = df === 0 || dr === 0;
    const diag = adf === adr;
    if (type === "r" && !straight) return false;
    if (type === "b" && !diag) return false;
    if (type === "q" && !straight && !diag) return false;
    if (adf === 0 && adr === 0) return false;
    const sf = Math.sign(df), sr = Math.sign(dr);
    let f = f0 + sf, r = r0 + sr;
    while (f !== f1 || r !== r1) {
        if (c.get(sqName(f, r))) return false;
        f += sf; r += sr;
    }
    return true;
}
function fastSanMove(c, san) {
    let s = String(san || "").replace(/[+#!?]+$/g, "").replace(/0/g, "O");
    const turn = c.turn();
    const back = turn === "w" ? "1" : "8";
    if (s === "O-O") return { from: "e" + back, to: "g" + back };
    if (s === "O-O-O") return { from: "e" + back, to: "c" + back };
    const m = s.match(FAST_SAN_RE);
    if (!m) return null;
    const type = (m[1] || "p").toLowerCase();
    const dest = m[4];
    const f1 = FILES.indexOf(dest[0]), r1 = Number(dest[1]) - 1;
    const promotion = m[5] ? m[5].toLowerCase() : undefined;
    const fromFile = m[2] ? FILES.indexOf(m[2]) : -1;
    const fromRank = m[3] ? Number(m[3]) - 1 : -1;
    if (type === "p") {
        const dir = turn === "w" ? 1 : -1;
        if (fromFile >= 0 && fromFile !== f1) {
            return { from: sqName(fromFile, r1 - dir), to: dest, promotion };
        }
        const one = sqName(f1, r1 - dir);
        const p1 = c.get(one);
        if (p1 && p1.type === "p" && p1.color === turn) return { from: one, to: dest, promotion };
        if (!p1 && r1 - 2 * dir >= 0 && r1 - 2 * dir <= 7) {
            const two = sqName(f1, r1 - 2 * dir);
            const p2 = c.get(two);
            if (p2 && p2.type === "p" && p2.color === turn) return { from: two, to: dest, promotion };
        }
        return null;
    }
    let found = null;
    for (let f = 0; f < 8; ++f) {
        if (fromFile >= 0 && f !== fromFile) continue;
        for (let r = 0; r < 8; ++r) {
            if (fromRank >= 0 && r !== fromRank) continue;
            const pc = c.get(sqName(f, r));
            if (!pc || pc.type !== type || pc.color !== turn) continue;
            if (!canReach(c, type, f, r, f1, r1)) continue;
            if (found) return null; // ambiguous (e.g. pinned piece) -> let chess.js decide
            found = { from: sqName(f, r), to: dest };
        }
    }
    return found;
}
function applySanFast(c, san) {
    let mv = null;
    try {
        const ft = fastSanMove(c, san);
        if (ft) mv = c.move(ft.promotion ? ft : { from: ft.from, to: ft.to });
    } catch (_e) { mv = null; }
    if (!mv) {
        try { mv = c.move(san) || c.move(san, { sloppy: true }); } catch (_e) { mv = null; }
    }
    return mv;
}

function getTreeChildrenLocal(treesArr, access) {
    if (!access || access.length === 0) return [];
    let nodes = treesArr[access[0]] ? treesArr[access[0]].root : [];
    for (let i = 1; i < access.length; ++i) {
        if (!nodes || !nodes[access[i]]) return [];
        nodes = nodes[access[i]].children;
    }
    return nodes || [];
}

function computeStudySummaryOnly(treesArr) {
    const now = Date.now();
    let due_count = 0;
    let sumPct = 0;
    for (let i = 0; i < treesArr.length; ++i) {
        const st = analyze_chapter_srs(treesArr[i], now);
        sumPct += st.pct;
        if (st.isDue) due_count += 1;
    }
    const mastery_pct = treesArr.length > 0 ? Math.round(sumPct / treesArr.length) : 0;
    return { due_count, mastery_pct };
}

function escapeHtml(s) {
    return String(s || "")
        .replace(/&/g, "&amp;")
        .replace(/</g, "&lt;")
        .replace(/>/g, "&gt;")
        .replace(/"/g, "&quot;");
}

function initAuditor() {
    const runBtn = document.getElementById("audit_run_btn");
    if (!runBtn) return;

    const loc = window.LISTUDY_LOCALE || "es";
    const statusEl = document.getElementById("audit_status_msg");
    const resSec = document.getElementById("audit_results_section");
    const summaryEl = document.getElementById("audit_summary_cards");
    const listEl = document.getElementById("audit_deviations_list");
    const bulkBtn = document.getElementById("audit_bulk_due_btn");
    const filterTabs = document.querySelectorAll("[data-audit-filter]");

    let currentFindings = [];
    let activeFilter = "all";
    let loadedBundles = {};

    async function buildRepertoireIndex(scopeStudyId) {
        const resp = await fetch(`/api/studies/catalog?include_pgn=1&locale=${encodeURIComponent(loc)}`, { cache: "no-store" });
        const data = await resp.json();
        const studies = ((data && data.studies) || []).filter(s => scopeStudyId === "ALL" || s.id === scopeStudyId);

        loadedBundles = {};
        const posIndex = new Map(); // key: `${color}::${fen4}` -> array of position refs

        for (const st of studies) {
            if (!st.pgn || !st.pgn.trim()) continue;
            const cleaned = cleanPgn(st.pgn);
            const hash = string_hash(cleaned + st.color) + 3;
            const legacyHash = string_hash(legacy_clean_pgn(st.pgn) + st.color) + 3;
            let studyTrees = null;
            try {
                studyTrees = await load_saved_trees(st.id, hash, legacyHash);
            } catch (_e) {
                studyTrees = null;
            }
            if (!studyTrees || !Array.isArray(studyTrees) || studyTrees.length === 0 || !is_cached_trees_healthy(studyTrees, st.pgn)) {
                try {
                    studyTrees = parse_pgn_to_trees_robust(st.pgn);
                } catch (_e) {
                    studyTrees = [];
                }
            }
            if (!studyTrees || studyTrees.length === 0) continue;
            loadedBundles[st.id] = { meta: st, hash, trees: studyTrees };

            for (let chIdx = 0; chIdx < studyTrees.length; ++chIdx) {
                if (studyTrees.length <= 80) {
                    try { ensure_chapter_tree_validated(studyTrees, chIdx); } catch (_e) { /* ignore */ }
                }
                const tr = studyTrees[chIdx];
                if (!tr || !tr.root || tr.root.length === 0) continue;
                const startFen = (tr.headers && tr.headers.FEN) || DEFAULT_FEN;
                const hdr = tr.headers || {};
                let chTitle;
                if (hdr.Event && hdr.Event !== "?" && hdr.Event.trim() !== "") {
                    chTitle = hdr.Event;
                } else if ((hdr.White && hdr.White !== "?") || (hdr.Black && hdr.Black !== "?")) {
                    chTitle = `${hdr.White || "?"} - ${hdr.Black || "?"}`;
                } else {
                    chTitle = `Cap. ${chIdx + 1}`;
                }
                const sideColor = st.is_tactics
                    ? (startFen.split(" ")[1] === "b" ? "black" : "white")
                    : st.color;

                // v5.0.2: one Chess instance per chapter (move/undo) instead of new Chess() per node,
                // and only index the opening phase (deviations deeper than ~40 moves are irrelevant
                // for a repertoire audit) so 600+ chapter courses index in a few seconds.
                const MAX_AUDIT_PLY = 80;
                function indexWalk(c, nodes, access, depth) {
                    if (depth > MAX_AUDIT_PLY || !nodes || nodes.length === 0) return;
                    const fen = c.fen();

                    const movesSet = new Set(nodes.map(n => n && n.move).filter(m => m && m !== "--"));
                    if (movesSet.size > 0) {
                        const key = `${sideColor}::${normFenKey(fen)}`;
                        let bucket = posIndex.get(key);
                        if (!bucket) {
                            bucket = [];
                            posIndex.set(key, bucket);
                        }
                        bucket.push({
                            study_id: st.id,
                            study_slug: st.slug,
                            study_title: st.title,
                            study_color: sideColor,
                            eco_code: st.eco_code || "",
                            chapter_idx: chIdx,
                            chapter_name: chTitle,
                            access_path: [...access],
                            expected_moves: Array.from(movesSet)
                        });
                    }

                    for (let i = 0; i < nodes.length; ++i) {
                        const ch = nodes[i];
                        if (!ch || !ch.move) continue;
                        access.push(i);
                        if (ch.move === "--") {
                            let c2 = null;
                            try { c2 = new Chess(flip_fen_turn(fen)); } catch (_e) { c2 = null; }
                            if (c2) indexWalk(c2, ch.children, access, depth + 1);
                        } else {
                            const mv = applySanFast(c, ch.move);
                            if (mv) {
                                indexWalk(c, ch.children, access, depth + 1);
                                c.undo();
                            }
                        }
                        access.pop();
                    }
                }

                try {
                    const c0 = new Chess(startFen);
                    indexWalk(c0, tr.root, [chIdx], 0);
                } catch (_e) { /* skip broken chapter */ }
            }
        }
        return posIndex;
    }

    function analyzeSingleGame(parsedGame, auditSide, posIndex) {
        const headers = {};
        for (const h of (parsedGame.headers || [])) {
            headers[h.name] = h.value;
        }
        const startFen = headers.FEN || DEFAULT_FEN;
        const gameChess = new Chess(startFen);
        const startPly = gameChess.turn() === "b" ? 1 : 0;
        const moves = parsedGame.moves || [];
        if (moves.length === 0) return null;

        let deepestMatch = null;
        let deepestPly = -1;
        const sanTrail = [];

        for (let i = 0; i < moves.length; ++i) {
            const ply = startPly + i;
            const fenBefore = gameChess.fen();
            const key = `${auditSide}::${normFenKey(fenBefore)}`;
            const candidates = posIndex.get(key);

            const rawSan = String(moves[i].move || "").replace(/[^a-zA-Z0-9-+=#]/g, "");
            if (!rawSan) break;
            const mvObj = gameChess.move(rawSan);
            if (!mvObj) break;
            const cleanSan = mvObj.san;

            const moveNum = 1 + Math.floor(ply / 2);
            sanTrail.push(ply % 2 === 0 ? `${moveNum}.${cleanSan}` : (sanTrail.length === 0 ? `${moveNum}...${cleanSan}` : cleanSan));

            if (candidates && candidates.length > 0) {
                // Check if ANY study covering this position includes cleanSan
                const matchingEntry = candidates.find(entry => entry.expected_moves.includes(cleanSan));
                if (matchingEntry) {
                    deepestMatch = matchingEntry;
                    deepestPly = ply;
                } else {
                    // Deviation found right here!
                    const refEntry = candidates[0];
                    const turnSide = (ply % 2 === 0) ? "white" : "black";
                    const allExpected = Array.from(new Set(candidates.flatMap(c => c.expected_moves)));
                    return {
                        type: turnSide === auditSide ? "player" : "opponent",
                        audit_side: auditSide,
                        white_player: headers.White || "?",
                        black_player: headers.Black || "?",
                        date: headers.Date || headers.Event || "",
                        move_num: moveNum,
                        ply,
                        played_san: cleanSan,
                        expected_sans: allExpected,
                        fen_before: fenBefore,
                        trail: sanTrail.slice(0, -1).join(" "),
                        ref: refEntry,
                        queued: false
                    };
                }
            }
        }

        if (deepestMatch && deepestPly >= 1) {
            return {
                type: "in_book",
                audit_side: auditSide,
                white_player: headers.White || "?",
                black_player: headers.Black || "?",
                date: headers.Date || headers.Event || "",
                move_num: 1 + Math.floor(deepestPly / 2),
                ref: deepestMatch
            };
        }
        return null;
    }

    async function markFindingDue(finding) {
        const ref = finding.ref;
        const bundle = loadedBundles[ref.study_id];
        if (!bundle) return false;

        const children = getTreeChildrenLocal(bundle.trees, ref.access_path);
        if (!children || children.length === 0) return false;

        const now = Date.now();
        for (const node of children) {
            if (node) {
                node.due = now;
                node.srs_streak = 0;
                node.value = 0;
                node.errors = (node.errors || 0) + 1;
                node.attempts = (node.attempts || 0) + 1;
            }
        }

        const summary = computeStudySummaryOnly(bundle.trees);
        await save_trees_storage(ref.study_id, bundle.hash, bundle.trees, true, summary);

        await fetch("/api/stats/record", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({
                study_id: ref.study_id,
                study_slug: ref.study_slug,
                study_title: ref.study_title,
                eco_code: ref.eco_code,
                chapter_idx: ref.chapter_idx,
                chapter_name: ref.chapter_name,
                access_path: ref.access_path.join(","),
                move_num: finding.move_num,
                expected_san: finding.expected_sans.join(" / "),
                move_trail: finding.trail,
                fen: finding.fen_before,
                correct: false
            })
        }).catch(() => {});

        finding.queued = true;
        return true;
    }

    const evalSfBtn = document.getElementById("audit_eval_sf_btn");
    const evalSfStatus = document.getElementById("audit_sf_status");
    let sfWorker = null;
    let sfReadyPromise = null;

    function ensureAuditSfWorker() {
        if (sfReadyPromise) return sfReadyPromise;
        sfReadyPromise = new Promise((resolve, reject) => {
            try {
                const wasmOk = typeof WebAssembly === "object" &&
                    WebAssembly.validate(Uint8Array.of(0x0, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00));
                sfWorker = new Worker(wasmOk ? "/stockfish/js/stockfish.wasm.js" : "/stockfish/js/stockfish.js");
            } catch (err) {
                reject(err);
                return;
            }
            const onInit = (e) => {
                const line = typeof e.data === "string" ? e.data : "";
                if (line.includes("uciok")) {
                    sfWorker.removeEventListener("message", onInit);
                    resolve(sfWorker);
                }
            };
            sfWorker.addEventListener("message", onInit);
            sfWorker.postMessage("uci");
        });
        return sfReadyPromise;
    }

    function evalFenOpponentScore(worker, postFen, depth = 10) {
        return new Promise((resolve) => {
            let lastPawns = 0.0;
            let done = false;
            const timer = setTimeout(() => {
                if (done) return;
                done = true;
                worker.removeEventListener("message", onMsg);
                resolve(lastPawns);
            }, 6000);

            const onMsg = (e) => {
                const line = typeof e.data === "string" ? e.data : "";
                if (line.startsWith("info ") && line.includes(" score ") && !line.includes("lowerbound") && !line.includes("upperbound")) {
                    const mateM = line.match(/\bscore\s+mate\s+(-?\d+)/);
                    const cpM = line.match(/\bscore\s+cp\s+(-?\d+)/);
                    if (mateM) {
                        const mv = parseInt(mateM[1], 10);
                        lastPawns = mv > 0 ? 15.0 : -15.0;
                    } else if (cpM) {
                        lastPawns = parseInt(cpM[1], 10) / 100.0;
                    }
                }
                if (line.startsWith("bestmove ")) {
                    if (done) return;
                    done = true;
                    clearTimeout(timer);
                    worker.removeEventListener("message", onMsg);
                    resolve(lastPawns);
                }
            };

            worker.addEventListener("message", onMsg);
            worker.postMessage("stop");
            worker.postMessage("position fen " + postFen);
            worker.postMessage("go depth " + depth);
        });
    }

    async function scoreMoveForMover(worker, fenBefore, san, depth = 10) {
        const tmp = new Chess(fenBefore);
        const mv = tmp.move(san);
        if (!mv) return 0.0;
        if (tmp.in_checkmate()) return 15.0;
        if (tmp.in_draw()) return 0.0;
        const oppScore = await evalFenOpponentScore(worker, tmp.fen(), depth);
        return -oppScore;
    }

    function renderResults(totalGamesCount) {
        if (!resSec || !summaryEl || !listEl) return;
        resSec.classList.remove("hidden");

        const playerDevs = currentFindings.filter(f => f.type === "player");
        const oppDevs = currentFindings.filter(f => f.type === "opponent");
        const inBook = currentFindings.filter(f => f.type === "in_book");

        summaryEl.innerHTML = `
            <div class="stats_kpi_card">
              <div class="stats_kpi_label">♟ Partidas PGN leídas</div>
              <div class="stats_kpi_value">${totalGamesCount}</div>
              <div class="stats_kpi_sub">${currentFindings.length} cruzadas con estudios</div>
            </div>
            <div class="stats_kpi_card">
              <div class="stats_kpi_label">⚠️ Tus desviaciones</div>
              <div class="stats_kpi_value" style="color:#ff8a80;">${playerDevs.length}</div>
              <div class="stats_kpi_sub">Olvidos de repertorio</div>
            </div>
            <div class="stats_kpi_card">
              <div class="stats_kpi_label">🧭 Novedades del rival</div>
              <div class="stats_kpi_value" style="color:#ffb74d;">${oppDevs.length}</div>
              <div class="stats_kpi_sub">Fuera de tus líneas</div>
            </div>
            <div class="stats_kpi_card">
              <div class="stats_kpi_label">✓ 100% en repertorio</div>
              <div class="stats_kpi_value" style="color:#81c784;">${inBook.length}</div>
              <div class="stats_kpi_sub">Sin errores de apertura</div>
            </div>
        `;

        if (bulkBtn) {
            const unqueuedPlayer = playerDevs.filter(f => !f.queued).length;
            bulkBtn.disabled = unqueuedPlayer === 0;
        }
        if (evalSfBtn) {
            evalSfBtn.disabled = (playerDevs.length + oppDevs.length) === 0;
        }

        listEl.innerHTML = "";
        const visible = currentFindings.filter(f => activeFilter === "all" || f.type === activeFilter);
        if (visible.length === 0) {
            listEl.innerHTML = `<p style="opacity:0.85;">No hay partidas en esta categoría.</p>`;
            return;
        }

        const frag = document.createDocumentFragment();
        visible.forEach((f) => {
            const card = document.createElement("div");
            card.className = "failed_pos_card";

            const badgeHtml = f.type === "player"
                ? `<span class="srs_pill due_hot">⚠️ Tu desviación</span>`
                : (f.type === "opponent"
                    ? `<span class="srs_pill" style="border-color:#33c3f0; color:#33c3f0;">🧭 Novedad rival</span>`
                    : `<span class="srs_pill" style="border-color:#4caf50; color:#81c784;">✓ En repertorio</span>`);

            let sfVerdictHtml = "";
            if (f.sf_verdict) {
                const v = f.sf_verdict;
                sfVerdictHtml = `<span class="audit_sf_verdict_pill ${escapeHtml(v.cssClass)}">${escapeHtml(v.label)} (${escapeHtml(v.playedText)} vs ${escapeHtml(v.repText)} • Δ ${v.loss.toFixed(2)})</span>`;
            }

            const body = document.createElement("div");
            body.className = "failed_pos_body";

            let detailHtml = "";
            if (f.type === "player") {
                detailHtml = `Jugada <b>${f.move_num}</b>: jugaste <code style="color:#ff8a80; font-weight:700;">${escapeHtml(f.played_san)}</code> &nbsp;→&nbsp; Tu estudio pide: <code style="color:#81c784; font-weight:700;">${escapeHtml(f.expected_sans.join(" / "))}</code>`;
            } else if (f.type === "opponent") {
                detailHtml = `Jugada <b>${f.move_num}</b>: el rival jugó <code style="color:#ffb74d; font-weight:700;">${escapeHtml(f.played_san)}</code> &nbsp;(cubierto en estudio: <code>${escapeHtml(f.expected_sans.join(" / "))}</code>)`;
            } else {
                detailHtml = `Línea completada dentro del estudio hasta la jugada <b>${f.move_num}</b>.`;
            }

            body.innerHTML = `
                <div style="display:flex; flex-wrap:wrap; align-items:center; gap:8px;">
                  ${badgeHtml}
                  <b>${escapeHtml(f.white_player)} vs ${escapeHtml(f.black_player)}</b>
                  ${f.date ? `<span style="opacity:0.75; font-size:0.9em;">(${escapeHtml(f.date)})</span>` : ""}
                  ${sfVerdictHtml}
                </div>
                <div style="margin-top:4px; font-size:1.25rem;">
                  📚 Estudio: <b>${escapeHtml(f.ref.study_title)}</b> — ${escapeHtml(f.ref.chapter_name)}
                </div>
                <div style="margin-top:3px; font-size:1.25rem;">${detailHtml}</div>
                ${f.trail ? `<div class="eco-sample-pgn" style="margin-top:3px;">${escapeHtml(f.trail)}</div>` : ""}
            `;
            card.appendChild(body);

            const actions = document.createElement("div");
            actions.className = "failed_pos_actions";

            if (f.type === "player") {
                const qBtn = document.createElement("button");
                qBtn.type = "button";
                qBtn.className = f.queued ? "secondary" : "primary";
                qBtn.style.cssText = "margin-bottom:0; height:34px; line-height:32px; padding:0 12px;";
                qBtn.disabled = f.queued;
                qBtn.innerText = f.queued ? "✓ En cola SRS" : "🔥 Enviar a repaso";
                qBtn.onclick = async () => {
                    qBtn.disabled = true;
                    await markFindingDue(f);
                    renderResults(totalGamesCount);
                };
                actions.appendChild(qBtn);
            }

            const trainLink = document.createElement("a");
            const pathParam = f.ref.access_path ? `&path=${encodeURIComponent(f.ref.access_path.join(","))}` : "";
            trainLink.href = `/${loc}/studies/${encodeURIComponent(f.ref.study_slug)}?ch=${f.ref.chapter_idx}${pathParam}`;
            trainLink.innerHTML = `<button type="button" class="secondary" style="margin-bottom:0; height:34px; line-height:32px; padding:0 12px;">▶ Abrir posición</button>`;
            actions.appendChild(trainLink);

            card.appendChild(actions);
            frag.appendChild(card);
        });

        listEl.appendChild(frag);
    }

    let lastTotalGames = 0;

    if (evalSfBtn) {
        evalSfBtn.onclick = async () => {
            const devs = currentFindings.filter(f => f.type === "player" || f.type === "opponent");
            if (devs.length === 0) return;

            evalSfBtn.disabled = true;
            if (evalSfStatus) {
                evalSfStatus.innerText = loc === "en"
                    ? "Loading local Stockfish WASM..."
                    : "Cargando motor Stockfish WASM local...";
            }
            try {
                const worker = await ensureAuditSfWorker();
                for (let i = 0; i < devs.length; ++i) {
                    const f = devs[i];
                    if (evalSfStatus) {
                        evalSfStatus.innerText = loc === "en"
                            ? `Evaluating deviation ${i + 1} / ${devs.length}...`
                            : `Evaluando desviación ${i + 1} / ${devs.length}...`;
                    }
                    const playedScore = await scoreMoveForMover(worker, f.fen_before, f.played_san, 10);
                    const repMoves = (f.expected_sans || []).slice(0, 2);
                    let repScore = playedScore;
                    if (repMoves.length > 0) {
                        const repScores = [];
                        for (const rm of repMoves) {
                            repScores.push(await scoreMoveForMover(worker, f.fen_before, rm, 10));
                        }
                        repScore = Math.max(...repScores);
                    }
                    const loss = Math.max(0, repScore - playedScore);
                    let label = loc === "en" ? "🟢 Playable alternative" : "🟢 Alternativa jugable";
                    let cssClass = "verdict_playable";
                    if (loss > 1.0) {
                        label = loc === "en" ? "🔴 Serious error" : "🔴 Error grave";
                        cssClass = "verdict_blunder";
                    } else if (loss >= 0.45) {
                        label = loc === "en" ? "🟠 Inaccuracy" : "🟠 Imprecisión";
                        cssClass = "verdict_inaccuracy";
                    }
                    const fmt = (v) => (v >= 0 ? "+" : "") + v.toFixed(2);
                    f.sf_verdict = {
                        label,
                        cssClass,
                        loss,
                        playedText: `${f.played_san}: ${fmt(playedScore)}`,
                        repText: `${repMoves[0] || "rep"}: ${fmt(repScore)}`
                    };
                    renderResults(lastTotalGames);
                }
                if (evalSfStatus) {
                    evalSfStatus.innerText = loc === "en"
                        ? `✓ Evaluated ${devs.length} deviation(s) locally.`
                        : `✓ Evaluación local completada (${devs.length} desviación(es)).`;
                }
            } catch (err) {
                if (evalSfStatus) evalSfStatus.innerText = "Error Stockfish: " + err.message;
            } finally {
                evalSfBtn.disabled = false;
            }
        };
    }

    filterTabs.forEach(tab => {
        tab.onclick = () => {
            activeFilter = tab.getAttribute("data-audit-filter") || "all";
            filterTabs.forEach(t => t.classList.toggle("active", t === tab));
            renderResults(lastTotalGames);
        };
    });

    if (bulkBtn) {
        bulkBtn.onclick = async () => {
            bulkBtn.disabled = true;
            const toQueue = currentFindings.filter(f => f.type === "player" && !f.queued);
            for (const f of toQueue) {
                await markFindingDue(f);
            }
            if (statusEl) statusEl.innerText = `✓ ${toQueue.length} posición(es) enviadas a la cola de repaso SRS.`;
            renderResults(lastTotalGames);
        };
    }

    runBtn.onclick = async () => {
        const filesInp = document.getElementById("audit_pgn_files");
        const textInp = document.getElementById("audit_pgn_text");
        const userInp = document.getElementById("audit_username");
        const sideSel = document.getElementById("audit_side");
        const scopeSel = document.getElementById("audit_study_scope");

        let rawCombined = "";
        if (filesInp && filesInp.files && filesInp.files.length > 0) {
            for (const file of Array.from(filesInp.files)) {
                const txt = await file.text();
                rawCombined += "\n\n" + txt;
            }
        }
        if (textInp && textInp.value.trim()) {
            rawCombined += "\n\n" + textInp.value.trim();
        }
        rawCombined = rawCombined.trim();
        if (!rawCombined) {
            if (statusEl) statusEl.innerText = "⚠️ Sube un archivo PGN o pega el texto PGN de tus partidas.";
            return;
        }

        runBtn.disabled = true;
        if (evalSfStatus) evalSfStatus.innerText = "";
        if (statusEl) statusEl.innerText = "Indexando estudios locales y analizando partidas...";

        try {
            const scope = scopeSel ? scopeSel.value : "ALL";
            const posIndex = await buildRepertoireIndex(scope);
            const username = (userInp ? userInp.value : "").trim().toLowerCase();
            const sideChoice = sideSel ? sideSel.value : "auto";

            const robustTrees = parse_pgn_to_trees_robust(rawCombined);
            const parsedGames = [];
            for (let gi = 0; gi < robustTrees.length; ++gi) {
                ensure_chapter_tree_validated(robustTrees, gi);
                const tr = robustTrees[gi];
                if (!tr || !Array.isArray(tr.root) || tr.root.length === 0) continue;
                const headersArr = Object.entries(tr.headers || {}).map(([name, value]) => ({ name, value }));
                const movesArr = [];
                let curNodes = tr.root;
                while (Array.isArray(curNodes) && curNodes.length > 0 && curNodes[0]) {
                    if (curNodes[0].move === "--") break;
                    movesArr.push({ move: curNodes[0].move });
                    curNodes = curNodes[0].children;
                }
                if (movesArr.length > 0) {
                    parsedGames.push({ headers: headersArr, moves: movesArr });
                }
            }

            lastTotalGames = parsedGames.length;
            currentFindings = [];

            for (const g of parsedGames) {
                const hdrs = {};
                for (const h of (g.headers || [])) hdrs[h.name] = h.value;
                const wName = String(hdrs.White || "").trim().toLowerCase();
                const bName = String(hdrs.Black || "").trim().toLowerCase();

                let sidesToTry = [];
                if (sideChoice === "white") {
                    sidesToTry = ["white"];
                } else if (sideChoice === "black") {
                    sidesToTry = ["black"];
                } else if (username) {
                    if (wName === username) sidesToTry.push("white");
                    if (bName === username) sidesToTry.push("black");
                } else {
                    sidesToTry = ["white", "black"];
                }

                for (const side of sidesToTry) {
                    const res = analyzeSingleGame(g, side, posIndex);
                    if (res) {
                        currentFindings.push(res);
                        if (sidesToTry.length > 1 && res.type === "player") {
                            break;
                        }
                    }
                }
            }

            if (statusEl) statusEl.innerText = `✓ Análisis completado (${lastTotalGames} partidas procesadas).`;
            renderResults(lastTotalGames);
        } catch (err) {
            if (statusEl) statusEl.innerText = "Error: " + err.message;
        } finally {
            runBtn.disabled = false;
        }
    };
}

document.addEventListener("DOMContentLoaded", initAuditor);
