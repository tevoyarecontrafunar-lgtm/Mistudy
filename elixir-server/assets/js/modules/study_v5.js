const _chessPkg = require("chess.js");
const Chess = (_chessPkg && _chessPkg.Chess) ? _chessPkg.Chess : _chessPkg;
import { tree_children } from "./tree_utils.js";
import { generate_move_trees, annotate_pgn } from "./tree_from_pgn.js";
import { ground_move, ground_set_moves } from "./ground.js";
import { set_text, clear_all_text, info_div, success_div } from "./info_boxes.js";
import { sounds } from "./sounds.js";
import { parse_pgn_to_trees_robust, flip_fen_turn } from "./pgn_v52.js";

const DEFAULT_START_FEN = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1";
const PGN_HEADER_RE = /^\[\s*([A-Za-z0-9_]+)\s+"((?:[^"\\]|\\.)*)"\s*\]\s*$/;

// ============================================================================
// 1. NON-DESTRUCTIVE NAG HYDRATION FOR CACHED TREES
// ============================================================================

function splitPgnGamesLocal(rawPgn) {
    if (!rawPgn) return [];
    const lines = String(rawPgn).split(/\r?\n/);
    const games = [];
    let cur = [];
    let seenBody = false;
    let inBrace = false;

    for (const line of lines) {
        const trimmed = line.trim();
        const isHeader = !inBrace && PGN_HEADER_RE.test(trimmed);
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

function copyNagsRecursive(cachedNodes, freshNodes) {
    if (!Array.isArray(cachedNodes) || !Array.isArray(freshNodes)) return;
    for (const cNode of cachedNodes) {
        if (!cNode) continue;
        const fNode = freshNodes.find(n => n && n.move === cNode.move);
        if (fNode) {
            if (Array.isArray(fNode.nags) && fNode.nags.length > 0 && (!Array.isArray(cNode.nags) || cNode.nags.length === 0)) {
                cNode.nags = [...fNode.nags];
            }
            if (Array.isArray(cNode.children) && Array.isArray(fNode.children)) {
                copyNagsRecursive(cNode.children, fNode.children);
            }
        }
    }
}

export function hydrate_trees_nags_from_raw_pgn(trees, rawPgn, _cleanerFn) {
    if (!Array.isArray(trees) || trees.length === 0 || !rawPgn || !/[!$]/.test(rawPgn)) {
        return;
    }
    const freshTrees = parse_pgn_to_trees_robust(rawPgn);
    if (!freshTrees || freshTrees.length === 0) return;

    const count = Math.min(trees.length, freshTrees.length);
    for (let i = 0; i < count; ++i) {
        if (trees[i] && freshTrees[i] && trees[i].root && freshTrees[i].root) {
            copyNagsRecursive(trees[i].root, freshTrees[i].root);
        }
    }
}

// ============================================================================
// 2. PROGRESSIVE DEPTH TRAINER ("DEPTH TRAINER")
// ============================================================================

let depth_limit = 0;

function depthStorageKey() {
    return "v5_depth_limit_" + (window.study_id || "default");
}

export function get_v5_depth_limit() {
    return depth_limit;
}

export function has_reached_v5_depth_limit(currMoveAccess) {
    if (depth_limit <= 0 || !Array.isArray(currMoveAccess)) return false;
    return Math.ceil((currMoveAccess.length - 1) / 2) >= depth_limit;
}

export function init_depth_trainer_controls(onChangeCb) {
    const sel = document.getElementById("depth_trainer_select");
    const saved = parseInt(localStorage.getItem(depthStorageKey()) || "0", 10);
    depth_limit = (!isNaN(saved) && [0, 6, 8, 10, 12, 16].includes(saved)) ? saved : 0;

    if (sel) {
        sel.value = String(depth_limit);
        sel.onchange = () => {
            const val = parseInt(sel.value, 10);
            depth_limit = (!isNaN(val) && val > 0) ? val : 0;
            localStorage.setItem(depthStorageKey(), String(depth_limit));
            if (typeof onChangeCb === "function") onChangeCb(depth_limit);
        };
    }
}

// ============================================================================
// 3. ONLY KEY MOVES MODE ("🔑 SOLO JUGADAS CLAVE")
// ============================================================================

let only_key_moves_active = false;

function keyMovesStorageKey() {
    return "v5_only_key_moves_" + (window.study_id || "default");
}

export function is_only_key_moves_active() {
    return only_key_moves_active;
}

export function set_only_key_moves_silent(val) {
    only_key_moves_active = Boolean(val);
    localStorage.setItem(keyMovesStorageKey(), String(only_key_moves_active));
    sync_only_key_moves_ui();
}

export function is_key_move_node(node) {
    if (!node) return false;
    if (Array.isArray(node.nags) && node.nags.some(n => n === "$1" || n === "$3" || n === "$5")) {
        return true;
    }
    if (Array.isArray(node.comments)) {
        for (const c of node.comments) {
            if (!c) continue;
            if (c.text && c.text.trim().length > 0) return true;
            if (Array.isArray(c.commands) && c.commands.some(cmd =>
                (cmd.key === "cal" || cmd.key === "csl") && Array.isArray(cmd.values) && cmd.values.length > 0
            )) {
                return true;
            }
        }
    }
    return false;
}

function subtreeHasUserKeyMove(nodes, sideToMove, userColor) {
    if (!Array.isArray(nodes) || nodes.length === 0) return false;
    const nextSide = sideToMove === "white" ? "black" : "white";
    for (const n of nodes) {
        if (!n) continue;
        if (sideToMove === userColor && is_key_move_node(n)) {
            return true;
        }
        if (Array.isArray(n.children) && subtreeHasUserKeyMove(n.children, nextSide, userColor)) {
            return true;
        }
    }
    return false;
}

export function chapter_has_user_key_moves(tree, userColor) {
    if (!tree || !Array.isArray(tree.root) || tree.root.length === 0) return false;
    const fen = (tree.headers && tree.headers.FEN) || DEFAULT_START_FEN;
    const startSide = (fen.split(" ")[1] === "b") ? "black" : "white";
    return subtreeHasUserKeyMove(tree.root, startSide, userColor);
}

export function sync_only_key_moves_ui() {
    const btn = document.getElementById("only_key_moves_btn");
    if (btn) {
        btn.classList.toggle("active", only_key_moves_active);
    }
}

export function toggle_only_key_moves(onRestartCb) {
    only_key_moves_active = !only_key_moves_active;
    localStorage.setItem(keyMovesStorageKey(), String(only_key_moves_active));
    if (only_key_moves_active && learn_active) {
        stop_learn_mode(true);
    }
    sync_only_key_moves_ui();
    if (typeof onRestartCb === "function") {
        onRestartCb();
    }
}

export function init_only_key_moves_controls(onRestartCb) {
    only_key_moves_active = localStorage.getItem(keyMovesStorageKey()) === "true";
    sync_only_key_moves_ui();
    const btn = document.getElementById("only_key_moves_btn");
    if (btn) {
        btn.onclick = (e) => {
            e.preventDefault();
            e.stopPropagation();
            toggle_only_key_moves(onRestartCb);
        };
    }
}

// ============================================================================
// 4. SMART TRANSPOSITION & ALT MOVE DETECTOR ("ALT MOVE")
// ============================================================================

const ALT_MOVE_LS_KEY = "listudy_alt_move_enabled";

export function is_alt_move_enabled() {
    try {
        return localStorage.getItem(ALT_MOVE_LS_KEY) !== "false";
    } catch (_e) {
        return true;
    }
}

export function set_alt_move_enabled(enabled) {
    const val = Boolean(enabled);
    try {
        localStorage.setItem(ALT_MOVE_LS_KEY, val ? "true" : "false");
    } catch (_e) {}
    sync_alt_move_ui();
    try {
        window.dispatchEvent(new CustomEvent("listudy-altmove-sync"));
    } catch (_e) {}
    return val;
}

function sync_alt_move_ui() {
    const enabled = is_alt_move_enabled();
    const btn = document.getElementById("toggle_alt_move_btn");
    if (btn) {
        btn.classList.toggle("active", enabled);
        btn.setAttribute("aria-pressed", enabled ? "true" : "false");
    }
    const chk = document.getElementById("alt_move_enabled_checkbox");
    if (chk) {
        chk.checked = enabled;
    }
}

export function toggle_alt_move_detector() {
    const next = !is_alt_move_enabled();
    set_alt_move_enabled(next);
    const msg = next
        ? ((window.i18n && window.i18n.alt_move_on_msg) || "🔄 Detector de alternativas y transposiciones activado.")
        : ((window.i18n && window.i18n.alt_move_off_msg) || "🔄 Detector de alternativas y transposiciones desactivado (modo estricto).");
    set_text(info_div, msg);
}

export function init_alt_move_controls() {
    sync_alt_move_ui();
    const btn = document.getElementById("toggle_alt_move_btn");
    if (btn) {
        btn.onclick = (e) => {
            e.preventDefault();
            e.stopPropagation();
            toggle_alt_move_detector();
        };
    }
    window.addEventListener("listudy-altmove-sync", sync_alt_move_ui);
}

export function invalidate_alt_move_index() {
    // Kept for caller compatibility; detector inspects live trees lazily with bounded work.
}

function hasAdjacentEpPawn(boardPart, side, ep) {
    if (!ep || ep === "-" || ep.length !== 2) return false;
    const epFile = ep.charCodeAt(0) - 97;
    const pawnRankIdx = ep[1] === "3" ? 4 : (ep[1] === "6" ? 3 : -1);
    if (pawnRankIdx < 0 || epFile < 0 || epFile > 7) return false;
    const row = String(boardPart || "").split("/")[pawnRankIdx];
    if (!row) return false;
    const wantedPawn = side === "b" ? "p" : "P";
    let col = 0;
    for (let i = 0; i < row.length; ++i) {
        const ch = row[i];
        if (ch >= "1" && ch <= "8") {
            col += ch.charCodeAt(0) - 48;
        } else {
            if (ch === wantedPawn && (col === epFile - 1 || col === epFile + 1)) {
                return true;
            }
            col += 1;
        }
    }
    return false;
}

function normFen4(fen) {
    const parts = String(fen || DEFAULT_START_FEN).split(" ");
    const board = parts[0] || "";
    const side = parts[1] || "w";
    const castling = parts[2] || "-";
    const ep = hasAdjacentEpPawn(board, side, parts[3]) ? parts[3] : "-";
    return `${board} ${side} ${castling} ${ep}`;
}

function defaultChTitle(tree, idx, getChapterNameFn, isDirectStudy) {
    if (isDirectStudy && typeof getChapterNameFn === "function") {
        return getChapterNameFn(idx);
    }
    const ev = tree && tree.headers && tree.headers.Event && tree.headers.Event !== "?"
        ? tree.headers.Event.trim()
        : "";
    return ev || `Cap. ${idx + 1}`;
}

function treeHasSanPrefixAndMove(nodes, hist, depth, targetSan) {
    if (!Array.isArray(nodes) || nodes.length === 0) return false;
    if (depth >= hist.length) {
        for (let i = 0; i < nodes.length; ++i) {
            if (nodes[i] && nodes[i].move === targetSan) return true;
        }
        return false;
    }
    const wanted = hist[depth];
    for (let i = 0; i < nodes.length; ++i) {
        const n = nodes[i];
        if (n && n.move === wanted && Array.isArray(n.children)) {
            if (treeHasSanPrefixAndMove(n.children, hist, depth + 1, targetSan)) return true;
        }
    }
    return false;
}

function scoreChapterForTransposition(nodes, targetMoveSet, targetSan, maxPly) {
    let foundSan = false;
    let bestOverlap = 0;
    let visited = 0;
    const MAX_SCAN = 120;

    function scan(curNodes, ply, overlapCount) {
        if (!Array.isArray(curNodes) || curNodes.length === 0 || ply > maxPly || visited >= MAX_SCAN) return;
        for (let i = 0; i < curNodes.length && visited < MAX_SCAN; ++i) {
            const n = curNodes[i];
            if (!n || !n.move) continue;
            visited += 1;
            if (n.move === targetSan) foundSan = true;
            const nextOverlap = overlapCount + (targetMoveSet.has(n.move) ? 1 : 0);
            if (nextOverlap > bestOverlap) bestOverlap = nextOverlap;
            if (ply + 1 <= maxPly && Array.isArray(n.children) && n.children.length > 0) {
                scan(n.children, ply + 1, nextOverlap);
            }
        }
    }

    scan(nodes, 0, 0);
    return { foundSan, bestOverlap };
}

export function find_alt_move_in_study(fenBefore, playedSan, currentChIdx, trees, getChapterNameFn) {
    try {
        if (!is_alt_move_enabled()) return null;
        if (!Array.isArray(trees) || trees.length === 0 || !playedSan) return null;

        let searchTrees = trees;
        let isDirectStudy = true;
        let effectiveChIdx = Number(currentChIdx);

        if (typeof window !== "undefined" && window.MIXED_SESSION_MODE && trees[effectiveChIdx] && trees[effectiveChIdx]._source &&
            trees[effectiveChIdx]._source.bundle_ref && Array.isArray(trees[effectiveChIdx]._source.bundle_ref.trees)) {
            searchTrees = trees[effectiveChIdx]._source.bundle_ref.trees;
            effectiveChIdx = Number(trees[effectiveChIdx]._source.orig_chapter_idx || 0);
            isDirectStudy = false;
        }

        const hist = (typeof window !== "undefined" && window.chess && typeof window.chess.history === "function")
            ? window.chess.history()
            : null;
        const curTree = searchTrees[effectiveChIdx];
        const curStartFen = (curTree && curTree.headers && curTree.headers.FEN) || DEFAULT_START_FEN;
        const curStartFen4 = normFen4(curStartFen);

        const cleanInputSan = String(playedSan);

        // Phase 1: Instant O(chapters * currPly) string-prefix lookup (zero Chess instantiations, < 1ms)
        let sameChFallback = null;
        if (Array.isArray(hist)) {
            for (let chIdx = 0; chIdx < searchTrees.length; ++chIdx) {
                const tr = searchTrees[chIdx];
                if (!tr || !Array.isArray(tr.root) || tr.root.length === 0) continue;
                const chStartFen4 = normFen4((tr.headers && tr.headers.FEN) || DEFAULT_START_FEN);
                if (chStartFen4 !== curStartFen4) continue;
                if (treeHasSanPrefixAndMove(tr.root, hist, 0, cleanInputSan)) {
                    const hit = {
                        san: cleanInputSan,
                        chIdx,
                        chName: defaultChTitle(tr, chIdx, getChapterNameFn, isDirectStudy),
                        kind: "alt"
                    };
                    if (chIdx !== effectiveChIdx) return hit;
                    if (!sameChFallback) sameChFallback = hit;
                }
            }
        }

        // Phase 2: Move-order transposition check — only runs for plies 2..20 with tight overlap & 10ms cap
        const currPly = Array.isArray(hist) ? hist.length : -1;
        if (currPly < 2 || currPly > 20) {
            return sameChFallback;
        }

        const testChess = new Chess(fenBefore);
        const mv = testChess.move(cleanInputSan);
        if (!mv) return sameChFallback;

        const cleanSan = mv.san;
        const preFen4 = normFen4(fenBefore);
        const postFen4 = normFen4(testChess.fen());

        const maxPly = Math.min(currPly + 1, 20);
        const targetMoveSet = new Set([...hist, cleanSan]);
        const minOverlap = Math.max(2, targetMoveSet.size - (currPly >= 5 ? 2 : 1));

        // Prioritize top transposition candidates with zero Chess calls
        const candidates = [];
        for (let offset = 1; offset <= searchTrees.length; ++offset) {
            const chIdx = (effectiveChIdx + offset) % searchTrees.length;
            const tr = searchTrees[chIdx];
            if (!tr || !Array.isArray(tr.root) || tr.root.length === 0) continue;
            const sc = scoreChapterForTransposition(tr.root, targetMoveSet, cleanSan, maxPly);
            if (sc.bestOverlap < minOverlap) continue;
            const isOther = chIdx !== effectiveChIdx;
            candidates.push({
                chIdx,
                tr,
                priority: (isOther ? 1000 : 0) + (sc.bestOverlap * 10) + (sc.foundSan ? 5 : 0)
            });
        }
        if (candidates.length === 0) {
            return sameChFallback;
        }
        candidates.sort((a, b) => b.priority - a.priority);
        const topCandidates = candidates.slice(0, 8);

        const deadline = Date.now() + 10;
        const MAX_STEPS = 180;
        let steps = 0;
        let timedOut = false;
        let postMatchFallback = null;

        for (let ci = 0; ci < topCandidates.length && !timedOut; ++ci) {
            const { chIdx, tr } = topCandidates[ci];
            const startFen = (tr.headers && tr.headers.FEN) || DEFAULT_START_FEN;
            steps += 3;
            if (steps >= MAX_STEPS || Date.now() > deadline) break;
            let sim;
            try {
                sim = new Chess(startFen);
            } catch (_e) {
                continue;
            }
            const chName = defaultChTitle(tr, chIdx, getChapterNameFn, isDirectStudy);
            let directHit = null;

            function dfs(nodes, ply) {
                if (timedOut || directHit || !Array.isArray(nodes) || nodes.length === 0 || ply > maxPly) {
                    return;
                }
                if (normFen4(sim.fen()) === preFen4) {
                    for (let i = 0; i < nodes.length; ++i) {
                        if (nodes[i] && nodes[i].move === cleanSan) {
                            directHit = { san: cleanSan, chIdx, chName, kind: "alt" };
                            return;
                        }
                    }
                }
                for (let i = 0; i < nodes.length; ++i) {
                    if (timedOut || directHit) return;
                    const n = nodes[i];
                    if (!n || !n.move) continue;
                    steps += 1;
                    if (steps >= MAX_STEPS || ((steps & 7) === 0 && Date.now() > deadline)) {
                        timedOut = true;
                        return;
                    }
                    let played = null;
                    try {
                        played = sim.move(n.move);
                    } catch (_e) {
                        played = null;
                    }
                    if (!played) continue;

                    if (normFen4(sim.fen()) === postFen4 && chIdx !== effectiveChIdx && !postMatchFallback) {
                        postMatchFallback = { san: cleanSan, chIdx, chName, kind: "transposition" };
                    }
                    if (ply + 1 <= maxPly && Array.isArray(n.children) && n.children.length > 0 && !directHit && !timedOut) {
                        dfs(n.children, ply + 1);
                    }
                    sim.undo();
                }
            }

            dfs(tr.root, 0);
            if (directHit) {
                if (chIdx !== effectiveChIdx) return directHit;
                if (!sameChFallback) sameChFallback = directHit;
            }
            if (postMatchFallback && chIdx !== effectiveChIdx) {
                return postMatchFallback;
            }
        }

        return sameChFallback || postMatchFallback || null;
    } catch (_e) {
        return null;
    }
}

// ============================================================================
// 5. LEARN MODE BY PROGRESSIVE BLOCKS ("📖 MODO LEARN")
// ============================================================================

const LEARN_BLOCK_SIZE = 4;

let learn_active = false;
let learn_stage = 1;
let learn_phase = "demo"; // "demo" | "test"
let learn_user_moves_in_attempt = 0;
let learn_attempt_had_error = false;
let learn_demo_token = 0;
let learn_hooks = null;

export function is_learn_mode_active() {
    return learn_active;
}

export function is_learn_test_phase() {
    return learn_active && learn_phase === "test";
}

export function is_learn_demo_phase() {
    return learn_active && learn_phase === "demo";
}

export function sync_learn_ui() {
    const btn = document.getElementById("toggle_learn_mode_btn");
    const bar = document.getElementById("study_learn_bar");
    const stageBadge = document.getElementById("learn_stage_badge");
    const phaseTxt = document.getElementById("learn_phase_text");
    const skipBtn = document.getElementById("learn_skip_demo_btn");

    if (btn) btn.classList.toggle("active", learn_active);
    if (bar) bar.classList.toggle("hidden", !learn_active);
    if (!learn_active) return;

    const targetMoves = learn_stage * LEARN_BLOCK_SIZE;
    if (stageBadge) {
        stageBadge.innerText = `Tramo ${learn_stage} (${targetMoves} jug.)`;
    }
    if (phaseTxt) {
        if (learn_phase === "demo") {
            phaseTxt.innerText = (window.i18n && window.i18n.learn_stage_demo) ||
                "👁 Demostración — Observa el tramo antes de repetirlo";
        } else {
            phaseTxt.innerText = (window.i18n && window.i18n.learn_stage_test) ||
                "✍️ Tu turno — Repite el tramo sin pistas";
        }
    }
    if (skipBtn) {
        skipBtn.classList.toggle("hidden", learn_phase !== "demo");
    }
}

export function stop_learn_mode(silent = true) {
    learn_demo_token += 1;
    const wasActive = learn_active;
    learn_active = false;
    learn_phase = "demo";
    learn_stage = 1;
    learn_user_moves_in_attempt = 0;
    learn_attempt_had_error = false;
    sync_learn_ui();
    if (!silent && wasActive) {
        set_text(info_div, (window.i18n && window.i18n.learn_completed_msg) || "📖 Modo Learn desactivado.");
    }
}

export function reset_learn_for_new_chapter() {
    if (!learn_active) return;
    learn_demo_token += 1;
    learn_stage = 1;
    learn_phase = "demo";
    learn_user_moves_in_attempt = 0;
    learn_attempt_had_error = false;
    sync_learn_ui();
}

async function run_learn_demo_async() {
    if (!learn_hooks || !learn_active || learn_phase !== "demo") return;
    learn_demo_token += 1;
    const myToken = learn_demo_token;
    const maxUserMoves = learn_stage * LEARN_BLOCK_SIZE;
    let demoUserMoves = 0;

    // Disable board moves during demonstration to avoid accidental error scoring
    if (window.ground) {
        try { window.ground.set({ movable: { dests: new Map() } }); } catch (_e) {}
    }

    sync_learn_ui();
    while (learn_active && learn_phase === "demo" && myToken === learn_demo_token) {
        learn_hooks.displayArrows(true);
        learn_hooks.displayComments(true);

        const children = tree_children(window.curr_move);
        if (!children || children.length === 0) break;

        const isUserTurn = learn_hooks.turnColorFn(window.chess) === window.color;
        if (isUserTurn && demoUserMoves >= maxUserMoves) {
            break;
        }

        const baseDelay = Math.max(700, learn_hooks.getMoveDelay ? learn_hooks.getMoveDelay() : 700);
        await new Promise(r => setTimeout(r, baseDelay));
        if (!learn_active || learn_phase !== "demo" || myToken !== learn_demo_token) {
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
        if (isUserTurn) {
            demoUserMoves += 1;
        }
    }

    if (learn_active && learn_phase === "demo" && myToken === learn_demo_token) {
        learn_hooks.displayArrows(true);
        learn_hooks.displayComments(true);
        await new Promise(r => setTimeout(r, 650));
        if (!learn_active || learn_phase !== "demo" || myToken !== learn_demo_token) {
            return;
        }
        learn_phase = "test";
        sync_learn_ui();
        learn_hooks.startTraining(true);
    }
}

export function on_learn_start_training() {
    if (!learn_active) return;
    learn_user_moves_in_attempt = 0;
    learn_attempt_had_error = false;
    sync_learn_ui();
    if (learn_phase === "demo") {
        run_learn_demo_async();
    }
}

export function on_learn_wrong_move() {
    if (learn_active && learn_phase === "test") {
        learn_attempt_had_error = true;
    }
}

export function on_learn_user_move_correct(trueEndOfLine) {
    if (!learn_active || learn_phase !== "test") {
        return { endStage: false, outcome: "none" };
    }
    learn_user_moves_in_attempt += 1;
    const hitChunkLimit = learn_user_moves_in_attempt >= (learn_stage * LEARN_BLOCK_SIZE);

    if (trueEndOfLine) {
        if (!learn_attempt_had_error) {
            return { endStage: true, outcome: "completed_all" };
        }
        return { endStage: true, outcome: "repeat_stage" };
    }

    if (hitChunkLimit) {
        if (!learn_attempt_had_error) {
            return { endStage: true, outcome: "advance_stage" };
        }
        return { endStage: true, outcome: "repeat_stage" };
    }

    return { endStage: false, outcome: "continue" };
}

export function apply_learn_stage_outcome(outcome) {
    if (!learn_active) return;
    if (outcome === "completed_all") {
        learn_demo_token += 1;
        learn_active = false;
        learn_phase = "demo";
        learn_stage = 1;
        learn_user_moves_in_attempt = 0;
        learn_attempt_had_error = false;
        sync_learn_ui();
        try { sounds.play("success"); } catch (_e) {}
        set_text(success_div, (window.i18n && window.i18n.learn_completed_msg) ||
            "📖 ¡Modo Learn completado! Pasando a repaso libre SRS.");
        if (learn_hooks) learn_hooks.startTraining(true);
        return;
    }

    if (outcome === "advance_stage") {
        learn_stage += 1;
        learn_phase = "demo";
        learn_user_moves_in_attempt = 0;
        learn_attempt_had_error = false;
        sync_learn_ui();
        if (learn_hooks) learn_hooks.startTraining(true);
        return;
    }

    if (outcome === "repeat_stage") {
        learn_phase = "test";
        learn_user_moves_in_attempt = 0;
        learn_attempt_had_error = false;
        sync_learn_ui();
        if (learn_hooks) learn_hooks.startTraining(true);
    }
}

export function toggle_learn_mode() {
    if (learn_active) {
        stop_learn_mode(false);
        if (learn_hooks) learn_hooks.startTraining(true);
        return;
    }
    if (only_key_moves_active) {
        set_only_key_moves_silent(false);
    }
    learn_demo_token += 1;
    learn_active = true;
    learn_stage = 1;
    learn_phase = "demo";
    learn_user_moves_in_attempt = 0;
    learn_attempt_had_error = false;
    clear_all_text();
    sync_learn_ui();
    if (learn_hooks) {
        learn_hooks.startTraining(true);
    }
}

export function init_learn_mode_controls(hooks) {
    learn_hooks = hooks;
    const toggleBtn = document.getElementById("toggle_learn_mode_btn");
    const skipBtn = document.getElementById("learn_skip_demo_btn");

    if (toggleBtn) {
        toggleBtn.onclick = (e) => {
            e.preventDefault();
            e.stopPropagation();
            toggle_learn_mode();
        };
    }

    if (skipBtn) {
        skipBtn.onclick = (e) => {
            e.preventDefault();
            e.stopPropagation();
            if (!learn_active) return;
            learn_demo_token += 1;
            learn_phase = "test";
            sync_learn_ui();
            try { ground_set_moves(); } catch (_e) {}
            if (learn_hooks) learn_hooks.startTraining(true);
        };
    }

    sync_learn_ui();
}

// ============================================================================
// 6. PAUSE / MASTER CHAPTER ("⏸ PAUSAR / ✓ DOMINADO")
// ============================================================================

export function sync_pause_chapter_ui(trees, chapterIdx) {
    const btn = document.getElementById("pause_chapter_btn");
    if (!btn || !Array.isArray(trees) || !trees[chapterIdx]) return;
    const isPaused = Boolean(trees[chapterIdx].paused);
    const activeTxt = (window.i18n && window.i18n.paused_chapter_btn) || "✓ Pausado / Dominado";
    const normalTxt = (window.i18n && window.i18n.pause_chapter_btn) || "⏸ Pausar";
    btn.innerText = isPaused ? activeTxt : normalTxt;
    btn.classList.toggle("active", isPaused);
}

export function init_pause_chapter_controls(onTogglePauseCb) {
    const btn = document.getElementById("pause_chapter_btn");
    if (!btn) return;
    btn.onclick = (e) => {
        e.preventDefault();
        e.stopPropagation();
        if (typeof onTogglePauseCb === "function") onTogglePauseCb();
    };
}

// ============================================================================
// 7. ZEN / FOCUS MODE ("🧘 MODO ZEN", ATAJO Z)
// ============================================================================

let zen_resize_fn = null;

function sync_zen_feedback_strip() {
    const strip = document.getElementById("zen_feedback_strip");
    if (!strip) return;
    if (!document.body.classList.contains("zen_mode_active")) {
        strip.classList.add("hidden");
        strip.innerText = "";
        return;
    }
    const order = [
        { id: "error", sym: "✕" },
        { id: "warning_box", sym: "⚠️" },
        { id: "success", sym: "✓" },
        { id: "info", sym: "🛈" }
    ];
    for (const item of order) {
        const box = document.getElementById(item.id);
        const txt = document.getElementById(item.id + "_text");
        if (box && !box.classList.contains("hidden") && txt && txt.textContent.trim()) {
            strip.innerText = `${item.sym} ${txt.textContent.trim()}`;
            strip.className = `zen_feedback_strip zen_fb_${item.id}`;
            return;
        }
    }
    strip.classList.add("hidden");
    strip.innerText = "";
}

export function set_zen_mode(enable) {
    const active = Boolean(enable);
    document.body.classList.toggle("zen_mode_active", active);
    const btn1 = document.getElementById("toggle_zen_mode_btn");
    const btn2 = document.getElementById("quick_zen_btn");
    if (btn1) btn1.classList.toggle("active", active);
    if (btn2) btn2.classList.toggle("active", active);
    sync_zen_feedback_strip();

    if (typeof zen_resize_fn === "function") {
        requestAnimationFrame(() => {
            zen_resize_fn();
            if (window.overlay_manager && typeof window.overlay_manager.on_resize === "function") {
                try { window.overlay_manager.on_resize(); } catch (_e) {}
            }
        });
        setTimeout(() => {
            try { zen_resize_fn(); } catch (_e) {}
        }, 65);
    }
}

export function toggle_zen_mode() {
    set_zen_mode(!document.body.classList.contains("zen_mode_active"));
}

export function init_zen_mode_controls(resizeGroundFn) {
    zen_resize_fn = resizeGroundFn;
    const toggleBtn = document.getElementById("toggle_zen_mode_btn");
    const quickBtn = document.getElementById("quick_zen_btn");
    const exitFloating = document.getElementById("exit_zen_floating_btn");

    if (toggleBtn) {
        toggleBtn.onclick = (e) => {
            e.preventDefault();
            e.stopPropagation();
            toggle_zen_mode();
        };
    }
    if (quickBtn) {
        quickBtn.onclick = (e) => {
            e.preventDefault();
            e.stopPropagation();
            toggle_zen_mode();
        };
    }
    if (exitFloating) {
        exitFloating.onclick = (e) => {
            e.preventDefault();
            e.stopPropagation();
            set_zen_mode(false);
        };
    }
    window.addEventListener("listudy-infobox-updated", sync_zen_feedback_strip);
}

// ============================================================================
// 8. QUICK UNDER-BOARD UTILITIES & DIRECT PGN DOWNLOAD
// ============================================================================

function copyTextToClipboard(text) {
    if (navigator.clipboard && typeof navigator.clipboard.writeText === "function") {
        return navigator.clipboard.writeText(text).catch(() => fallbackCopyText(text));
    }
    fallbackCopyText(text);
    return Promise.resolve();
}

function fallbackCopyText(text) {
    const ta = document.createElement("textarea");
    ta.value = text;
    ta.style.cssText = "position:fixed; left:-9999px; top:-9999px; opacity:0;";
    document.body.appendChild(ta);
    ta.focus();
    ta.select();
    try { document.execCommand("copy"); } catch (_e) {}
    document.body.removeChild(ta);
}

export function init_quick_utils_and_download(deps) {
    // deps: { onHint, onReset, onSearchChapters, onOpenShortcuts, flushPendingNotes }
    const copyFenBtn = document.getElementById("quick_copy_fen_btn");
    const flipBtn = document.getElementById("quick_flip_board_btn");
    const hintBtn = document.getElementById("quick_hint_btn");
    const resetBtn = document.getElementById("quick_reset_btn");
    const chSearchBtn = document.getElementById("quick_chapter_search_btn");
    const shortcutsBtn = document.getElementById("quick_shortcuts_btn");
    const dlPgnBtn = document.getElementById("download_study_pgn_btn");

    if (copyFenBtn) {
        copyFenBtn.onclick = async (e) => {
            e.preventDefault();
            e.stopPropagation();
            const fen = window.chess ? window.chess.fen() : DEFAULT_START_FEN;
            await copyTextToClipboard(fen);
            const baseLbl = copyFenBtn.getAttribute("data-base-label") || "📋 FEN";
            const copiedLbl = (window.i18n && window.i18n.quick_fen_copied) || "✓ FEN copiado";
            copyFenBtn.innerText = copiedLbl;
            setTimeout(() => {
                copyFenBtn.innerText = baseLbl;
            }, 1600);
        };
    }

    if (flipBtn) {
        flipBtn.onclick = (e) => {
            e.preventDefault();
            e.stopPropagation();
            if (window.ground && typeof window.ground.toggleOrientation === "function") {
                window.ground.toggleOrientation();
            }
        };
    }

    if (hintBtn) {
        hintBtn.onclick = (e) => {
            e.preventDefault();
            e.stopPropagation();
            if (deps.onHint) deps.onHint();
        };
    }

    if (resetBtn) {
        resetBtn.onclick = (e) => {
            e.preventDefault();
            e.stopPropagation();
            if (deps.onReset) deps.onReset();
        };
    }

    if (chSearchBtn) {
        chSearchBtn.onclick = (e) => {
            e.preventDefault();
            e.stopPropagation();
            if (deps.onSearchChapters) deps.onSearchChapters();
        };
    }

    if (shortcutsBtn) {
        shortcutsBtn.onclick = (e) => {
            e.preventDefault();
            e.stopPropagation();
            if (deps.onOpenShortcuts) deps.onOpenShortcuts();
        };
    }

    if (dlPgnBtn) {
        dlPgnBtn.onclick = async (e) => {
            e.preventDefault();
            e.stopPropagation();
            if (window.MIXED_SESSION_MODE) return;
            dlPgnBtn.disabled = true;
            try {
                if (typeof deps.flushPendingNotes === "function") {
                    await deps.flushPendingNotes();
                }
            } catch (_err) {
                // Still trigger download of server copy if flush failed
            } finally {
                dlPgnBtn.disabled = false;
            }
            const slug = (window.study_slug || window.study_id || "study") + ".pgn";
            const url = `/study_pgn/${encodeURIComponent(window.study_id)}.pgn?download=${encodeURIComponent(slug)}&v=${Date.now()}`;
            const a = document.createElement("a");
            a.href = url;
            a.download = slug;
            document.body.appendChild(a);
            a.click();
            document.body.removeChild(a);
        };
    }
}
