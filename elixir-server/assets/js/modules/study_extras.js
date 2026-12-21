const Chess = require("chess.js");
import { load_stockfish } from "./stockfish.js";
import { tree_children, tree_progress } from "./tree_utils.js";
import { ground_move, ground_set_moves } from "./ground.js";
import { set_text, clear_all_text, info_div, success_div } from "./info_boxes.js";
import { flip_fen_turn } from "./pgn_v52.js";

// ============================================================================
// 1. REAL SPACED REPETITION (SRS CALENDAR) & SMART WEAK/DUE REVIEW QUEUE
// ============================================================================

const SRS_INTERVALS_MS = [
    0,                          // streak 0 (error -> due immediately)
    10 * 60 * 1000,             // streak 1 -> 10 minutes
    4 * 60 * 60 * 1000,         // streak 2 -> 4 hours
    24 * 60 * 60 * 1000,        // streak 3 -> 1 day
    3 * 24 * 60 * 60 * 1000,    // streak 4 -> 3 days
    7 * 24 * 60 * 60 * 1000,    // streak 5 -> 7 days
    21 * 24 * 60 * 60 * 1000,   // streak 6 -> 21 days
    60 * 24 * 60 * 60 * 1000    // streak 7+ -> 60 days
];

export function mark_user_srs_move(access, san, isCorrect) {
    const children = tree_children(access);
    if (!children || children.length === 0) return;
    const now = Date.now();
    const rawPace = parseFloat(localStorage.getItem("listudy_srs_pace") || "1.0");
    const pace = isNaN(rawPace) ? 1.0 : Math.max(0.25, Math.min(3.0, rawPace));

    if (isCorrect) {
        const node = children.find(c => c && c.move === san);
        if (node) {
            const streak = Math.min(SRS_INTERVALS_MS.length - 1, (node.srs_streak || 0) + 1);
            node.srs_streak = streak;
            node.due = now + Math.round(SRS_INTERVALS_MS[streak] * pace);
        }
    } else {
        for (const node of children) {
            if (node) {
                node.srs_streak = 0;
                node.due = now;
            }
        }
    }
}

export function analyze_chapter_srs(tree, now = Date.now()) {
    if (!tree || !tree.root || !tree.root[0]) {
        return { pct: 0, overdueNodes: 0, started: false, isDue: false, nextDue: null, paused: Boolean(tree && tree.paused) };
    }
    const prog = tree_progress(tree.root[0]);
    const pct = prog[1] > 0 ? Math.floor((prog[0] / prog[1]) * 100) : 0;
    const started = prog[0] > 0;
    let overdueNodes = 0;
    let nextDue = null;

    function walk(nodes) {
        if (!nodes) return;
        for (const n of nodes) {
            if (!n) continue;
            if (typeof n.due === "number") {
                if (n.due <= now) {
                    overdueNodes += 1;
                } else if (nextDue === null || n.due < nextDue) {
                    nextDue = n.due;
                }
            }
            if (n.children && n.children.length > 0) {
                walk(n.children);
            }
        }
    }
    walk(tree.root);

    if (tree.paused) {
        return { pct, overdueNodes: 0, started, isDue: false, nextDue: null, paused: true };
    }

    const isDue = overdueNodes > 0 || (started && pct < 100);
    return { pct, overdueNodes, started, isDue, nextDue, paused: false };
}

const srs_chapter_cache = new WeakMap();

export function invalidate_chapter_srs_cache(tree) {
    if (tree && typeof tree === "object") {
        srs_chapter_cache.delete(tree);
    }
}

export function compute_study_srs_summary(trees) {
    if (!Array.isArray(trees) || trees.length === 0) {
        return { due_count: 0, mastered_count: 0, unstarted_count: 0, mastery_pct: 0, per_chapter: [] };
    }
    const now = Date.now();
    const bucket = Math.floor(now / 30000);
    let due_count = 0;
    let mastered_count = 0;
    let unstarted_count = 0;
    let sumPct = 0;
    const per_chapter = [];

    for (let i = 0; i < trees.length; ++i) {
        const tr = trees[i];
        let st = null;
        const cached = (tr && typeof tr === "object") ? srs_chapter_cache.get(tr) : null;
        const isPaused = Boolean(tr && tr.paused);
        if (cached && cached.bucket === bucket && cached.paused === isPaused) {
            st = cached.st;
        } else {
            st = analyze_chapter_srs(tr, now);
            if (tr && typeof tr === "object") {
                srs_chapter_cache.set(tr, { bucket, paused: isPaused, st });
            }
        }
        per_chapter.push(st);
        sumPct += st.pct;
        if (st.isDue) due_count += 1;
        if (st.pct >= 100 && st.overdueNodes === 0) mastered_count += 1;
        if (!st.started) unstarted_count += 1;
    }

    const mastery_pct = Math.round(sumPct / trees.length);
    update_srs_Summary_dom(due_count, mastered_count, trees.length, mastery_pct);
    return { due_count, mastered_count, unstarted_count, mastery_pct, per_chapter };
}

function update_srs_Summary_dom(dueCount, masteredCount, totalCount, avgPct) {
    const dueEl = document.getElementById("srs_due_badge");
    const mastEl = document.getElementById("srs_mastery_badge");
    const smartBtn = document.getElementById("smart_review_btn");

    if (dueEl) {
        const lbl = (window.i18n && window.i18n.srs_due_today_label) || "pendientes hoy";
        dueEl.innerText = `📅 ${dueCount} ${lbl}`;
        if (dueCount > 0) {
            dueEl.classList.add("due_hot");
        } else {
            dueEl.classList.remove("due_hot");
        }
    }
    if (mastEl) {
        const lbl = (window.i18n && window.i18n.srs_mastered_label) || "dominadas";
        mastEl.innerText = `✓ ${masteredCount}/${totalCount} ${lbl} (${avgPct}%)`;
    }
    if (smartBtn) {
        const base = (window.i18n && window.i18n.smart_review_btn) || "🔥 Repasar débiles";
        const activeTxt = (window.i18n && window.i18n.smart_review_active_btn) || "🔥 Cola activa";
        smartBtn.innerText = smart_review_active ? `${activeTxt} (${dueCount})` : `${base}`;
        if (smart_review_active) {
            smartBtn.classList.add("active_tool");
        } else {
            smartBtn.classList.remove("active_tool");
        }
    }
}

let smart_review_active = false;

export function is_smart_review_active() {
    return smart_review_active;
}

export function pick_next_smart_chapter(trees, currentCh, lastErrorByChapter) {
    if (!Array.isArray(trees) || trees.length === 0) return 0;
    const now = Date.now();
    const cur = Number(currentCh);

    // 1. Chapters with active session errors (other than current first), skipping paused
    const errChs = Object.keys(lastErrorByChapter || {})
        .map(Number)
        .filter(idx => idx >= 0 && idx < trees.length && idx !== cur && !(trees[idx] && trees[idx].paused));
    if (errChs.length > 0) return errChs[0];

    let bestOverdue = -1;
    let maxOverdueCount = 0;
    let bestWeak = -1;
    let lowestPct = 101;
    let firstUnstarted = -1;

    for (let offset = 1; offset <= trees.length; ++offset) {
        const idx = (cur + offset) % trees.length;
        if (trees[idx] && trees[idx].paused) continue;
        const st = analyze_chapter_srs(trees[idx], now);
        if (st.overdueNodes > maxOverdueCount) {
            maxOverdueCount = st.overdueNodes;
            bestOverdue = idx;
        }
        if (st.started && st.pct < 100 && st.pct < lowestPct) {
            lowestPct = st.pct;
            bestWeak = idx;
        }
        if (!st.started && firstUnstarted === -1) {
            firstUnstarted = idx;
        }
    }

    if (bestOverdue !== -1) return bestOverdue;
    if (bestWeak !== -1) return bestWeak;
    if (firstUnstarted !== -1) return firstUnstarted;
    return (cur + 1) % trees.length;
}

export function toggle_smart_review(trees, currentCh, lastErrorByChapter, selectChapterFn) {
    smart_review_active = !smart_review_active;
    const summary = compute_study_srs_summary(trees);
    if (smart_review_active) {
        const curSt = analyze_chapter_srs(trees[Number(currentCh)]);
        let target = Number(currentCh);
        if (!curSt.isDue && curSt.pct >= 100) {
            target = pick_next_smart_chapter(trees, currentCh, lastErrorByChapter);
            selectChapterFn(target);
        }
        clear_all_text();
        const msg = (window.i18n && window.i18n.info_smart_review_on) ||
            "Cola inteligente activada: priorizando variantes con errores, repasos vencidos y líneas débiles.";
        set_text(info_div, `${msg} (${summary.due_count})`);
    } else {
        clear_all_text();
        set_text(info_div, (window.i18n && window.i18n.info_smart_review_off) || "Cola inteligente desactivada.");
    }
}

// ============================================================================
// 2. LINE PLAYBACK ("REPRODUCIR / MOSTRAR LA LINEA")
// ============================================================================

let line_playback_active = false;
let line_playback_token = 0;

export function is_line_playing() {
    return line_playback_active;
}

export function stop_line_playback(silent = false) {
    if (!line_playback_active) return;
    line_playback_active = false;
    line_playback_token += 1;
    sync_play_line_btn();
    try { ground_set_moves(); } catch (_e) {}
    if (!silent) {
        set_text(info_div, (window.i18n && window.i18n.info_playback_stopped) || "Reproducción detenida.");
    }
}

function sync_play_line_btn() {
    const btn = document.getElementById("play_line_btn");
    if (!btn) return;
    const playTxt = (window.i18n && window.i18n.play_line_btn) || "▶ Reproducir línea";
    const stopTxt = (window.i18n && window.i18n.stop_line_btn) || "⏹ Detener";
    btn.innerText = line_playback_active ? stopTxt : playTxt;
    if (line_playback_active) {
        btn.classList.add("playing_line");
    } else {
        btn.classList.remove("playing_line");
    }
}

export async function toggle_line_playback(jumpToAccessFn, displayArrowsFn, displayCommentsFn, getDelayMsFn) {
    if (line_playback_active) {
        stop_line_playback(false);
        return;
    }

    if (!window.trees || !window.trees[window.chapter]) return;

    line_playback_active = true;
    line_playback_token += 1;
    const myToken = line_playback_token;
    sync_play_line_btn();
    clear_all_text();

    // If at initial start (<= 2 length) or already at end of line, start from ply 0 so user sees the whole line
    const curChildren = tree_children(window.curr_move);
    if (!curChildren || curChildren.length === 0 || window.curr_move.length <= 2) {
        jumpToAccessFn([Number(window.chapter)]);
    }

    set_text(info_div, (window.i18n && window.i18n.info_playing_line) || "Reproduciendo variante paso a paso...");

    while (line_playback_active && myToken === line_playback_token) {
        displayArrowsFn(true);
        displayCommentsFn(true);
        render_visual_move_tree_if_open();
        refresh_live_stockfish_eval();

        const children = tree_children(window.curr_move);
        if (!children || children.length === 0) {
            break;
        }

        const baseDelay = Math.max(850, getDelayMsFn ? getDelayMsFn() : 900);
        await new Promise(r => setTimeout(r, baseDelay));
        if (!line_playback_active || myToken !== line_playback_token) {
            return;
        }

        const nextNode = children[0];
        if (!nextNode) break;
        if (nextNode.move === "--") {
            const flipped = flip_fen_turn(window.chess.fen());
            window.chess.load(flipped);
            if (window.ground) {
                window.ground.set({
                    fen: window.chess.fen(),
                    turnColor: window.chess.turn() === "w" ? "white" : "black",
                    lastMove: undefined,
                    check: window.chess.in_check()
                });
            }
            window.curr_move.push(0);
            continue;
        }
        const mv = window.chess.move(nextNode.move);
        if (!mv) break;
        ground_move(mv, window.chess);
        window.curr_move.push(0);
    }

    if (myToken === line_playback_token) {
        line_playback_active = false;
        sync_play_line_btn();
        try { ground_set_moves(); } catch (_e) {}
        displayArrowsFn(true);
        displayCommentsFn(true);
        render_visual_move_tree_if_open();
        refresh_live_stockfish_eval();
        set_text(info_div, (window.i18n && window.i18n.info_playback_finished) || "Fin de la reproducción. Pulsa Reiniciar línea (R) para entrenarla.");
    }
}

// ============================================================================
// 3. LIVE STOCKFISH EVALUATION PANEL IN SIDEBAR
// ============================================================================

let live_sf_enabled = false;
let live_sf_loading = false;
let live_sf_ready = false;
let current_eval_fen = "";
let current_eval_turn = "w";

function ensure_stockfish_script_loaded() {
    return new Promise((resolve) => {
        if (typeof window.Stockfish !== "undefined" || typeof window.sf !== "undefined") {
            resolve();
            return;
        }
        const existing = document.querySelector('script[src="/stockfish/stockfish.js"]');
        if (existing) {
            existing.addEventListener("load", () => resolve());
            setTimeout(resolve, 1200);
            return;
        }
        const s = document.createElement("script");
        s.src = "/stockfish/stockfish.js";
        s.onload = () => resolve();
        s.onerror = () => resolve(); // load_stockfish falls back to Worker('/stockfish/js/stockfish.wasm.js')
        document.head.appendChild(s);
    });
}

function uci_pv_to_san(fen, uciTokens, maxMoves = 6) {
    try {
        const tmp = new Chess(fen);
        const out = [];
        let plyOffset = tmp.turn() === "b" ? 1 : 0;
        const fullMoveStart = parseInt((fen.split(" ")[5] || "1"), 10) || 1;

        for (let i = 0; i < Math.min(uciTokens.length, maxMoves); ++i) {
            const u = uciTokens[i];
            if (!u || u.length < 4) break;
            const moveObj = { from: u.slice(0, 2), to: u.slice(2, 4) };
            if (u.length >= 5) moveObj.promotion = u[4].toLowerCase();
            const res = tmp.move(moveObj);
            if (!res) break;
            const moveNum = fullMoveStart + Math.floor((plyOffset + i) / 2);
            if ((plyOffset + i) % 2 === 0) {
                out.push(`${moveNum}.${res.san}`);
            } else if (i === 0) {
                out.push(`${moveNum}...${res.san}`);
            } else {
                out.push(res.san);
            }
        }
        return out.join(" ");
    } catch (_e) {
        return uciTokens.slice(0, maxMoves).join(" ");
    }
}

function study_sf_listener(line) {
    if (!live_sf_enabled || typeof line !== "string" || !line.startsWith("info ")) return;
    if (!line.includes(" score ") || !line.includes(" pv ")) return;

    const depthMatch = line.match(/\bdepth\s+(\d+)/);
    const cpMatch = line.match(/\bscore\s+cp\s+(-?\d+)/);
    const mateMatch = line.match(/\bscore\s+mate\s+(-?\d+)/);
    const pvIdx = line.indexOf(" pv ");
    if (pvIdx === -1) return;

    const depth = depthMatch ? parseInt(depthMatch[1], 10) : 0;
    const pvTokens = line.slice(pvIdx + 4).trim().split(/\s+/);

    let scoreText = "0.00";
    let whiteBarPct = 50;

    if (mateMatch) {
        let mateVal = parseInt(mateMatch[1], 10);
        if (current_eval_turn === "b") mateVal = -mateVal;
        scoreText = (mateVal > 0 ? "+M" : "-M") + Math.abs(mateVal);
        whiteBarPct = mateVal > 0 ? 100 : 0;
    } else if (cpMatch) {
        let cp = parseInt(cpMatch[1], 10);
        if (current_eval_turn === "b") cp = -cp;
        const pawns = (cp / 100).toFixed(2);
        scoreText = (cp > 0 ? "+" : "") + pawns;
        whiteBarPct = Math.max(3, Math.min(97, Math.round(50 + 50 * (2 / (1 + Math.exp(-0.004 * cp)) - 1))));
    }

    const scoreEl = document.getElementById("sf_score_badge");
    const depthEl = document.getElementById("sf_depth_label");
    const barEl = document.getElementById("sf_eval_bar_white");
    const pvEl = document.getElementById("sf_pv_line");

    if (scoreEl) scoreEl.innerText = scoreText;
    if (depthEl) depthEl.innerText = `d${depth}`;
    if (barEl) barEl.style.width = `${whiteBarPct}%`;
    if (pvEl) pvEl.innerText = uci_pv_to_san(current_eval_fen, pvTokens, 7);
}

export function refresh_live_stockfish_eval() {
    if (!live_sf_enabled || !live_sf_ready || typeof window.sf === "undefined" || !window.chess) return;
    current_eval_fen = window.chess.fen();
    current_eval_turn = window.chess.turn();
    try {
        window.sf.postMessage("stop");
        window.sf.postMessage("position fen " + current_eval_fen);
        window.sf.postMessage("go depth 15");
    } catch (e) {
        console.log("Stockfish eval warning:", e);
    }
}

export async function toggle_live_stockfish() {
    live_sf_enabled = !live_sf_enabled;
    const box = document.getElementById("study_stockfish_box");
    const pill = document.getElementById("toggle_live_stockfish");

    if (pill) {
        if (live_sf_enabled) pill.classList.add("active");
        else pill.classList.remove("active");
    }
    if (box) {
        if (live_sf_enabled) box.classList.remove("hidden");
        else box.classList.add("hidden");
    }

    if (!live_sf_enabled) {
        if (typeof window.sf !== "undefined") {
            try { window.sf.postMessage("stop"); } catch (_e) {}
        }
        return;
    }

    if (!live_sf_ready && !live_sf_loading) {
        live_sf_loading = true;
        const pvEl = document.getElementById("sf_pv_line");
        if (pvEl) pvEl.innerText = "Cargando motor Stockfish WASM...";
        await ensure_stockfish_script_loaded();
        load_stockfish(study_sf_listener, () => {
            live_sf_ready = true;
            live_sf_loading = false;
            window.sf.postMessage("uci");
            refresh_live_stockfish_eval();
        });
    } else if (live_sf_ready) {
        refresh_live_stockfish_eval();
    }
}

// ============================================================================
// 4. INTERACTIVE VISUAL MOVE TREE IN SIDEBAR ("ARBOL DE JUGADAS")
// ============================================================================

let visual_tree_enabled = false;
let stored_jump_fn = null;

export function register_jump_handler(fn) {
    stored_jump_fn = fn;
}

function same_path(a, b) {
    if (!Array.isArray(a) || !Array.isArray(b) || a.length !== b.length) return false;
    for (let i = 0; i < a.length; ++i) {
        if (Number(a[i]) !== Number(b[i])) return false;
    }
    return true;
}

export function toggle_visual_move_tree() {
    visual_tree_enabled = !visual_tree_enabled;
    const box = document.getElementById("study_move_tree_box");
    const pill = document.getElementById("toggle_move_tree");
    if (pill) {
        if (visual_tree_enabled) pill.classList.add("active");
        else pill.classList.remove("active");
    }
    if (box) {
        if (visual_tree_enabled) {
            box.classList.remove("hidden");
            render_visual_move_tree();
        } else {
            box.classList.add("hidden");
        }
    }
}

export function render_visual_move_tree_if_open() {
    if (visual_tree_enabled) {
        render_visual_move_tree();
    }
}

export function render_visual_move_tree() {
    const box = document.getElementById("study_move_tree_box");
    if (!box || !window.trees || !window.trees[window.chapter]) return;

    box.innerHTML = "";
    const ch = Number(window.chapter);
    const tree = window.trees[ch];
    if (!tree || !tree.root) return;

    const startFen = (tree.headers && tree.headers.FEN) || "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1";
    const startPly = (startFen.split(" ")[1] === "b") ? 1 : 0;
    const now = Date.now();
    const frag = document.createDocumentFragment();
    let activeChip = null;

    // Root [Inicio] chip
    const startChip = document.createElement("span");
    startChip.className = "tree_move_chip" + (same_path([ch], window.curr_move) ? " active_move" : "");
    startChip.innerText = (window.i18n && window.i18n.tree_start_label) || "[Inicio]";
    startChip.onclick = (e) => {
        e.stopPropagation();
        stop_line_playback(true);
        if (stored_jump_fn) stored_jump_fn([ch]);
    };
    frag.appendChild(startChip);

    function renderNodes(parentEl, nodes, prefixAccess, ply, forceMoveNum) {
        if (!nodes || nodes.length === 0) return;
        const mainNode = nodes[0];
        const mainAccess = [...prefixAccess, 0];
        const moveNum = 1 + Math.floor(ply / 2);

        if (ply % 2 === 0 || forceMoveNum) {
            const numSpan = document.createElement("span");
            numSpan.className = "tree_move_num";
            numSpan.innerText = ply % 2 === 0 ? `${moveNum}.` : `${moveNum}...`;
            parentEl.appendChild(numSpan);
        }

        const chip = document.createElement("span");
        let cls = "tree_move_chip";
        if (same_path(mainAccess, window.curr_move)) {
            cls += " active_move";
            activeChip = chip;
        }
        if (typeof mainNode.due === "number" && mainNode.due <= now) {
            cls += " srs_lvl_due";
        } else if (mainNode.value >= 5) {
            cls += " srs_lvl_high";
        } else if (mainNode.value >= 1) {
            cls += " srs_lvl_mid";
        }
        chip.className = cls;
        chip.innerText = mainNode.move;
        chip.onclick = (e) => {
            e.stopPropagation();
            stop_line_playback(true);
            if (stored_jump_fn) stored_jump_fn(mainAccess);
        };
        parentEl.appendChild(chip);

        let hadVariations = false;
        if (nodes.length > 1) {
            hadVariations = true;
            for (let r = 1; r < nodes.length; ++r) {
                const varDiv = document.createElement("div");
                varDiv.className = "tree_variation_block";
                const altNode = nodes[r];
                const altAccess = [...prefixAccess, r];
                const altNum = document.createElement("span");
                altNum.className = "tree_move_num";
                altNum.innerText = ply % 2 === 0 ? `(${moveNum}.` : `(${moveNum}...`;
                varDiv.appendChild(altNum);

                const altChip = document.createElement("span");
                let altCls = "tree_move_chip";
                if (same_path(altAccess, window.curr_move)) {
                    altCls += " active_move";
                    activeChip = altChip;
                }
                altChip.className = altCls;
                altChip.innerText = altNode.move;
                altChip.onclick = (e) => {
                    e.stopPropagation();
                    stop_line_playback(true);
                    if (stored_jump_fn) stored_jump_fn(altAccess);
                };
                varDiv.appendChild(altChip);

                if (altNode.children && altNode.children.length > 0) {
                    renderNodes(varDiv, altNode.children, altAccess, ply + 1, false);
                }
                const closeParen = document.createTextNode(")");
                varDiv.appendChild(closeParen);
                parentEl.appendChild(varDiv);
            }
        }

        if (mainNode.children && mainNode.children.length > 0) {
            renderNodes(parentEl, mainNode.children, mainAccess, ply + 1, hadVariations);
        }
    }

    renderNodes(frag, tree.root, [ch], startPly, startPly === 1);
    box.appendChild(frag);

    if (activeChip) {
        requestAnimationFrame(() => {
            activeChip.scrollIntoView({ block: "nearest" });
        });
    }
}

// ============================================================================
// 5. SPLIT STUDY INTO CHAPTERS ("SEPARAR ESTUDIO EN CAPITULOS")
// ============================================================================

let current_split_mode = "tree"; // "tree" | "filter" | "blocks"

function cloneNodeShallow(node) {
    return {
        move: node.move,
        value: node.value || 0,
        updated: node.updated || Date.now(),
        comments: node.comments ? JSON.parse(JSON.stringify(node.comments)) : undefined,
        nags: Array.isArray(node.nags) ? [...node.nags] : undefined,
        move_index: node.move_index,
        srs_streak: node.srs_streak,
        due: node.due,
        children: []
    };
}

function cloneSubtree(nodes) {
    if (!nodes) return [];
    return nodes.map(n => {
        const copy = cloneNodeShallow(n);
        copy.children = cloneSubtree(n.children || []);
        return copy;
    });
}

// Splits a single tree into multiple trees whenever branches occur before maxBranchPly (0 = split all branches to leaves)
function split_single_tree_branches(tree, baseChapterTitle, maxBranchPly) {
    const startFen = (tree.headers && tree.headers.FEN) || "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1";
    const startPly = (startFen.split(" ")[1] === "b") ? 1 : 0;

    function expandNodes(nodes, ply, moveTrail) {
        if (!nodes || nodes.length === 0) {
            return [{ rootNodes: [], trail: moveTrail }];
        }
        const shouldSplitHere = (maxBranchPly === 0 || ply < maxBranchPly);
        if (!shouldSplitHere) {
            return [{ rootNodes: cloneSubtree(nodes), trail: moveTrail }];
        }

        const results = [];
        for (const branchNode of nodes) {
            const moveNum = 1 + Math.floor(ply / 2);
            const labelMove = ply % 2 === 0 ? `${moveNum}.${branchNode.move}` : `${moveNum}...${branchNode.move}`;
            const nextTrail = [...moveTrail, labelMove];

            if (!branchNode.children || branchNode.children.length === 0) {
                const leafCopy = cloneNodeShallow(branchNode);
                results.push({ rootNodes: [leafCopy], trail: nextTrail });
            } else {
                const subBranches = expandNodes(branchNode.children, ply + 1, nextTrail);
                for (const sub of subBranches) {
                    const parentCopy = cloneNodeShallow(branchNode);
                    parentCopy.children = sub.rootNodes;
                    results.push({ rootNodes: [parentCopy], trail: sub.trail });
                }
            }
        }
        return results;
    }

    const expanded = expandNodes(tree.root, startPly, []);
    return expanded.map((item, idx) => {
        const newHeaders = Object.assign({}, tree.headers || {});
        const summaryMoves = item.trail.slice(0, 8).join(" ");
        newHeaders.Event = expanded.length > 1
            ? `${baseChapterTitle} — Var. ${idx + 1} (${summaryMoves})`
            : baseChapterTitle;
        return {
            headers: newHeaders,
            comments: tree.comments,
            first_variation: null,
            root: item.rootNodes
        };
    });
}

export function init_split_study_modal(deps) {
    // deps: { getChapterName, serializeTreeToPgn, getStudyTitle, reloadAfterInPlaceSplit }
    const openBtn = document.getElementById("split_study_btn");
    const modal = document.getElementById("split_study_modal");
    const closeX = document.getElementById("close_split_study_modal");
    const cancelBtn = document.getElementById("cancel_split_study_btn");
    const confirmBtn = document.getElementById("confirm_split_study_btn");
    if (!openBtn || !modal) return;

    const tabs = modal.querySelectorAll(".split_mode_tab");
    const panels = {
        tree: document.getElementById("split_panel_tree"),
        filter: document.getElementById("split_panel_filter"),
        blocks: document.getElementById("split_panel_blocks")
    };

    function computeSplitPlan() {
        const trees = window.trees || [];
        if (trees.length === 0) return { valid: false, summary: "Sin capítulos." };

        if (current_split_mode === "tree") {
            const scope = (document.getElementById("split_tree_scope") || {}).value || "current";
            const cutMove = parseInt((document.getElementById("split_tree_depth") || {}).value || "0", 10) || 0;
            const targetDest = (document.getElementById("split_tree_dest") || {}).value || "replace";
            const newTitle = ((document.getElementById("split_tree_new_title") || {}).value || "").trim();
            const maxBranchPly = cutMove <= 0 ? 0 : cutMove * 2;

            const generated = [];
            if (scope === "current") {
                const ch = Number(window.chapter);
                const splitCh = split_single_tree_branches(trees[ch], deps.getChapterName(ch), maxBranchPly);
                generated.push(...splitCh);
            } else {
                for (let i = 0; i < trees.length; ++i) {
                    generated.push(...split_single_tree_branches(trees[i], deps.getChapterName(i), maxBranchPly));
                }
            }
            return {
                valid: generated.length > 0,
                mode: "tree",
                scope,
                targetDest,
                newTitle: newTitle || (deps.getStudyTitle() + " (Capítulos divididos)"),
                generatedTrees: generated
            };
        }

        if (current_split_mode === "filter") {
            const q = ((document.getElementById("split_filter_query") || {}).value || "").toLowerCase().trim();
            const fromNum = Math.max(1, parseInt((document.getElementById("split_filter_from") || {}).value || "1", 10) || 1);
            const toNum = Math.min(trees.length, parseInt((document.getElementById("split_filter_to") || {}).value || String(trees.length), 10) || trees.length);
            const removeOrig = Boolean((document.getElementById("split_filter_move") || {}).checked);
            const newTitle = ((document.getElementById("split_filter_title") || {}).value || "").trim();

            const matchedIndices = [];
            const remainingIndices = [];
            for (let i = 0; i < trees.length; ++i) {
                const num = i + 1;
                const name = deps.getChapterName(i);
                const inRange = num >= fromNum && num <= toNum;
                const inQuery = q === "" || name.toLowerCase().includes(q);
                if (inRange && inQuery) {
                    matchedIndices.push(i);
                } else {
                    remainingIndices.push(i);
                }
            }
            return {
                valid: matchedIndices.length > 0 && (!removeOrig || remainingIndices.length > 0),
                mode: "filter",
                matchedIndices,
                remainingIndices,
                removeOrig,
                newTitle: newTitle || (deps.getStudyTitle() + (q ? ` — ${q}` : ` (${fromNum}-${toNum})`))
            };
        }

        // blocks mode
        const blockSize = Math.max(1, parseInt((document.getElementById("split_block_size") || {}).value || "50", 10) || 50);
        const baseTitle = ((document.getElementById("split_block_title") || {}).value || "").trim() || deps.getStudyTitle();
        const parts = [];
        for (let start = 0; start < trees.length; start += blockSize) {
            const end = Math.min(trees.length, start + blockSize);
            parts.push({
                title: `${baseTitle} — Parte ${parts.length + 1} (${start + 1}-${end})`,
                start,
                end
            });
        }
        return {
            valid: parts.length > 0,
            mode: "blocks",
            parts
        };
    }

    function refreshPreview() {
        const previewEl = document.getElementById("split_preview_box");
        if (!previewEl) return;
        const plan = computeSplitPlan();

        if (plan.mode === "tree") {
            const sample = plan.generatedTrees.slice(0, 12).map((t, i) => `• #${i + 1}: ${t.headers.Event}`).join("\n");
            previewEl.innerText = `Se generarán ${plan.generatedTrees.length} capítulos:\n${sample}` +
                (plan.generatedTrees.length > 12 ? `\n... (+${plan.generatedTrees.length - 12} más)` : "");
        } else if (plan.mode === "filter") {
            const names = plan.matchedIndices.slice(0, 12).map(idx => `• ${deps.getChapterName(idx)}`).join("\n");
            let msg = `Seleccionados ${plan.matchedIndices.length} de ${(window.trees || []).length} capítulos para "${plan.newTitle}":\n${names}`;
            if (plan.matchedIndices.length > 12) msg += `\n... (+${plan.matchedIndices.length - 12} más)`;
            if (plan.removeOrig && plan.remainingIndices.length === 0) {
                msg = "⚠️ No puedes mover TODOS los capítulos dejando vacío el estudio actual (desmarca 'Mover' para copiar).";
            }
            previewEl.innerText = msg;
        } else if (plan.mode === "blocks") {
            const lines = plan.parts.slice(0, 15).map(p => `• ${p.title} (${p.end - p.start} caps.)`).join("\n");
            previewEl.innerText = `Se crearán ${plan.parts.length} estudios separados:\n${lines}`;
        }
        if (confirmBtn) confirmBtn.disabled = !plan.valid;
    }

    tabs.forEach(tab => {
        tab.addEventListener("click", () => {
            current_split_mode = tab.getAttribute("data-split-mode") || "tree";
            tabs.forEach(t => t.classList.toggle("active", t === tab));
            Object.keys(panels).forEach(k => {
                if (panels[k]) panels[k].classList.toggle("hidden", k !== current_split_mode);
            });
            refreshPreview();
        });
    });

    modal.querySelectorAll("input, select").forEach(inp => {
        inp.addEventListener("input", refreshPreview);
        inp.addEventListener("change", refreshPreview);
    });

    const destSelect = document.getElementById("split_tree_dest");
    const treeTitleWrap = document.getElementById("split_tree_title_wrap");
    if (destSelect && treeTitleWrap) {
        destSelect.addEventListener("change", () => {
            treeTitleWrap.classList.toggle("hidden", destSelect.value !== "new_study");
        });
    }

    openBtn.addEventListener("click", () => {
        const trees = window.trees || [];
        const toInput = document.getElementById("split_filter_to");
        if (toInput) toInput.value = String(trees.length);
        const blockTitle = document.getElementById("split_block_title");
        if (blockTitle && !blockTitle.value) blockTitle.value = deps.getStudyTitle();
        modal.style.display = "block";
        refreshPreview();
    });

    const closeModal = () => { modal.style.display = "none"; };
    if (closeX) closeX.onclick = closeModal;
    if (cancelBtn) cancelBtn.onclick = closeModal;

    if (confirmBtn) {
        confirmBtn.onclick = async () => {
            const plan = computeSplitPlan();
            if (!plan.valid) return;
            confirmBtn.disabled = true;

            try {
                const trees = window.trees || [];
                let payload = null;

                if (plan.mode === "tree") {
                    if (plan.targetDest === "replace") {
                        let finalTrees;
                        if (plan.scope === "current") {
                            finalTrees = [...trees];
                            finalTrees.splice(Number(window.chapter), 1, ...plan.generatedTrees);
                        } else {
                            finalTrees = plan.generatedTrees;
                        }
                        const fullPgn = finalTrees.map(deps.serializeTreeToPgn).join("\n\n") + "\n";
                        await deps.reloadAfterInPlaceSplit(finalTrees, fullPgn);
                        closeModal();
                        return;
                    } else {
                        const newPgn = plan.generatedTrees.map(deps.serializeTreeToPgn).join("\n\n") + "\n";
                        payload = { action: "create_single", title: plan.newTitle, pgn: newPgn };
                    }
                } else if (plan.mode === "filter") {
                    const extractedPgn = plan.matchedIndices.map(idx => deps.serializeTreeToPgn(trees[idx])).join("\n\n") + "\n";
                    let remainingPgn = "";
                    if (plan.removeOrig) {
                        remainingPgn = plan.remainingIndices.map(idx => deps.serializeTreeToPgn(trees[idx])).join("\n\n") + "\n";
                    }
                    payload = {
                        action: "create_single",
                        title: plan.newTitle,
                        pgn: extractedPgn,
                        remaining_pgn: remainingPgn
                    };
                } else if (plan.mode === "blocks") {
                    const batch = plan.parts.map(p => ({
                        title: p.title,
                        pgn: trees.slice(p.start, p.end).map(deps.serializeTreeToPgn).join("\n\n") + "\n"
                    }));
                    payload = { action: "create_batch", parts: batch };
                }

                const resp = await fetch("/api/study/" + encodeURIComponent(window.study_id) + "/split", {
                    method: "POST",
                    headers: { "Content-Type": "application/json" },
                    body: JSON.stringify(payload)
                });
                if (!resp.ok) {
                    const errTxt = await resp.text();
                    window.alert("Error al separar estudio: " + errTxt);
                    return;
                }
                const resData = await resp.json();
                closeModal();
                if (resData.redirect_url) {
                    window.location.href = resData.redirect_url;
                }
            } catch (err) {
                window.alert("Error: " + err.message);
            } finally {
                confirmBtn.disabled = false;
            }
        };
    }
}

// ============================================================================
// 6. KEYBOARD SHORTCUTS ("ATAJOS DE TECLADO")
// ============================================================================

export function setup_keyboard_shortcuts(actions) {
    const helpBtn = document.getElementById("shortcuts_help_btn");
    const modal = document.getElementById("shortcuts_modal");
    const closeX = document.getElementById("close_shortcuts_modal");

    if (helpBtn && modal) {
        helpBtn.onclick = (e) => {
            e.preventDefault();
            modal.style.display = "block";
        };
    }
    if (closeX && modal) {
        closeX.onclick = () => { modal.style.display = "none"; };
    }

    document.addEventListener("keydown", (e) => {
        if (e.ctrlKey || e.metaKey || e.altKey) return;
        if (e.key === "Escape" && modal && modal.style.display === "block") {
            modal.style.display = "none";
            return;
        }
        const tag = (e.target && e.target.tagName) ? e.target.tagName.toUpperCase() : "";
        const isVisibleField = Boolean(e.target && e.target.offsetParent !== null);
        if (((tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT") && isVisibleField) || (e.target && e.target.isContentEditable)) {
            return;
        }

        switch (e.key) {
            case " ":
            case "h":
            case "H":
                e.preventDefault();
                actions.onHints();
                break;
            case "p":
            case "P":
                e.preventDefault();
                actions.onPlayLine();
                break;
            case "r":
            case "R":
                e.preventDefault();
                actions.onResetLine();
                break;
            case "e":
            case "E":
                e.preventDefault();
                actions.onRepeatError();
                break;
            case "a":
            case "A":
                e.preventDefault();
                actions.onRandomPos();
                break;
            case "f":
            case "F":
                e.preventDefault();
                if (actions.onFlipBoard) actions.onFlipBoard();
                break;
            case "q":
            case "Q":
                e.preventDefault();
                actions.onSmartReview();
                break;
            case "z":
            case "Z":
                e.preventDefault();
                if (actions.onToggleZen) actions.onToggleZen();
                break;
            case "/":
                e.preventDefault();
                if (actions.onSearchChapters) actions.onSearchChapters();
                break;
            case "k":
            case "K":
                e.preventDefault();
                if (actions.onToggleOnlyKeyMoves) actions.onToggleOnlyKeyMoves();
                break;
            case "l":
            case "L":
                e.preventDefault();
                if (actions.onToggleLearnMode) actions.onToggleLearnMode();
                break;
            case "m":
            case "M":
                e.preventDefault();
                actions.onToggleMoveTree();
                break;
            case "s":
            case "S":
                e.preventDefault();
                actions.onToggleStockfish();
                break;
            case "b":
            case "B":
                e.preventDefault();
                if (actions.onToggleBlindfold) actions.onToggleBlindfold();
                break;
            case "v":
            case "V":
                e.preventDefault();
                if (actions.onPeekBlindfold) actions.onPeekBlindfold();
                break;
            case "t":
            case "T":
                e.preventDefault();
                if (actions.onToggleTimer) actions.onToggleTimer();
                break;
            case "n":
            case "N":
                e.preventDefault();
                if (actions.onToggleNotes) actions.onToggleNotes();
                break;
            case "ArrowLeft":
                e.preventDefault();
                actions.onPrevChapter();
                break;
            case "ArrowRight":
                e.preventDefault();
                actions.onNextChapter();
                break;
            case "Escape":
                if (modal && modal.style.display === "block") {
                    modal.style.display = "none";
                } else {
                    const anyModalOpen = Array.from(document.querySelectorAll(".modal")).some(m => m.style.display === "block");
                    if (!anyModalOpen && document.body.classList.contains("zen_mode_active") && actions.onExitZen) {
                        actions.onExitZen();
                    }
                }
                break;
            case "?":
                e.preventDefault();
                if (modal) modal.style.display = modal.style.display === "block" ? "none" : "block";
                break;
        }
    });
}
