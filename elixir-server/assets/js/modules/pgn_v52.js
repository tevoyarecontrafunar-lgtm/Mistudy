import { Node, Tree } from "./tree.js";

const _chessPkg = require("chess.js");
const Chess = (_chessPkg && _chessPkg.Chess) ? _chessPkg.Chess : _chessPkg;

const DEFAULT_START_FEN = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1";
const PGN_TAG_HEADER_RE = /^\[\s*([A-Za-z0-9_]+)\s+"((?:[^"\\]|\\.)*)"\s*\]$/;
const SPANISH_PIECE_MAP = { D: "Q", T: "R", A: "B", C: "N", R: "K" };
const FIGURINE_MAP = {
    "\u2654": "K", "\u2655": "Q", "\u2656": "R", "\u2657": "B", "\u2658": "N",
    "\u265A": "K", "\u265B": "Q", "\u265C": "R", "\u265D": "B", "\u265E": "N"
};
const SAN_CORE_RE = /^((O-O-O|O-O)[+#]?|[KQRBN]([a-h][1-8]|[a-h]|[1-8])?x?[a-h][1-8][+#]?|[a-h]([1-8]|x[a-h][1-8])(=[QRBN])?[+#]?)$/;
const STANDALONE_NAG_MAP = {
    "!!": "$3",
    "??": "$4",
    "!?": "$5",
    "?!": "$6",
    "!": "$1",
    "?": "$2"
};

export function flip_fen_turn(fen) {
    const parts = String(fen || DEFAULT_START_FEN).trim().split(/\s+/);
    while (parts.length < 6) {
        parts.push(parts.length === 1 ? "w" : (parts.length === 2 ? "-" : (parts.length === 3 ? "-" : (parts.length === 4 ? "0" : "1"))));
    }
    parts[1] = parts[1] === "w" ? "b" : "w";
    parts[3] = "-";
    return parts.join(" ");
}

export function legacy_clean_pgn(raw) {
    return String(raw || "")
        .replace(/\r\n/g, "\n")
        .replace(/½/g, "1/2")
        .replace(/&gt;/g, ">")
        .replace(/&lt;/g, "<")
        .replace(/&quot;/g, '"')
        .replace(/&#39;/g, "'")
        .replace(/\ufeff/g, "")
        .replace(/\)/g, " ) ")
        .replace(/\(/g, " ( ")
        .replace(/\{/g, " { ")
        .replace(/\}/g, " } ")
        .replace(/0-0-0/g, "O-O-O")
        .replace(/0-0/g, "O-O")
        .replace(/ {2,}/g, " ");
}

export function split_pgn_games_robust(rawPgn) {
    if (!rawPgn) return [];
    const lines = String(rawPgn).replace(/^\ufeff/, "").split(/\r?\n/);
    const games = [];
    let current = [];
    let seenBodyOutsideHeaders = false;
    let inBraceComment = false;

    for (let li = 0; li < lines.length; ++li) {
        const line = lines[li].replace(/\ufeff/g, "");
        const trimmed = line.trim();
        const isHeader = !inBraceComment && PGN_TAG_HEADER_RE.test(trimmed);

        if (isHeader && seenBodyOutsideHeaders) {
            if (current.length > 0) {
                games.push(current.join("\n").trim());
            }
            current = [line];
            seenBodyOutsideHeaders = false;
        } else {
            current.push(line);
            if (!isHeader && trimmed !== "") {
                seenBodyOutsideHeaders = true;
            }
        }

        for (let ci = 0; ci < line.length; ++ci) {
            const ch = line[ci];
            if (!inBraceComment && ch === ";" && !isHeader) {
                break;
            }
            if (ch === "{") {
                inBraceComment = true;
            } else if (ch === "}") {
                inBraceComment = false;
            }
        }
    }

    if (current.length > 0 && current.join("").trim() !== "") {
        games.push(current.join("\n").trim());
    }
    return games;
}

function isValidFenQuick(fen) {
    if (!fen || fen === DEFAULT_START_FEN) return true;
    const parts = String(fen).trim().split(/\s+/);
    if (parts.length < 2) return false;
    const rows = parts[0].split("/");
    if (rows.length !== 8) return false;
    let wK = 0;
    let bK = 0;
    for (let ri = 0; ri < 8; ++ri) {
        const r = rows[ri];
        let sum = 0;
        for (let i = 0; i < r.length; ++i) {
            const c = r[i];
            if (c >= "1" && c <= "8") {
                if (i > 0 && r[i - 1] >= "1" && r[i - 1] <= "8") return false;
                sum += c.charCodeAt(0) - 48;
            } else if ("prnbqkPRNBQK".includes(c)) {
                if (c === "K") wK += 1;
                else if (c === "k") bK += 1;
                sum += 1;
            } else {
                return false;
            }
        }
        if (sum !== 8) return false;
    }
    return wK === 1 && bK === 1 && (parts[1] === "w" || parts[1] === "b");
}

function parseCommentBlock(rawText) {
    let text = String(rawText || "");
    const commands = [];
    if (text.includes("[%")) {
        text = text.replace(/\[%([A-Za-z]+)\s+([^\]]*)\]/g, (_, key, vals) => {
            const values = vals.split(",").map(v => v.trim()).filter(Boolean);
            if (values.length > 0) {
                commands.push({ key, values });
            }
            return " ";
        });
    }
    const cleanText = text.replace(/\s+/g, " ").trim();
    if (!cleanText && commands.length === 0) return null;
    const obj = {};
    if (cleanText) obj.text = cleanText;
    if (commands.length > 0) obj.commands = commands;
    return obj;
}

function appendCommentToHolder(holder, commentObj) {
    if (!holder || !commentObj) return;
    if (!Array.isArray(holder.comments) || holder.comments.length === 0) {
        const copy = {};
        if (commentObj.text) copy.text = commentObj.text;
        if (Array.isArray(commentObj.commands) && commentObj.commands.length > 0) {
            copy.commands = [...commentObj.commands];
        }
        holder.comments = [copy];
        return;
    }
    const first = holder.comments[0];
    if (commentObj.text) {
        first.text = first.text ? `${first.text}\n${commentObj.text}` : commentObj.text;
    }
    if (Array.isArray(commentObj.commands) && commentObj.commands.length > 0) {
        first.commands = Array.isArray(first.commands)
            ? [...first.commands, ...commentObj.commands]
            : [...commentObj.commands];
    }
}

function astItemsToReadableNote(items) {
    const parts = [];
    for (let i = 0; i < items.length; ++i) {
        const it = items[i];
        if (it.type === "word") {
            parts.push(it.val);
        } else if (it.type === "comment") {
            const c = parseCommentBlock(it.text);
            if (c && c.text) parts.push(c.text);
        } else if (it.type === "rav") {
            const sub = astItemsToReadableNote(it.items);
            if (sub) parts.push(`(${sub})`);
        }
    }
    return parts.join(" ").replace(/\s+/g, " ").trim();
}

function parseSanSyntactic(rawTok) {
    if (!rawTok) return null;
    let s = String(rawTok).trim();
    let moveNum = null;
    let dots = 0;
    const numMatch = s.match(/^(\d+)(\.+)(.*)$/);
    if (numMatch) {
        moveNum = parseInt(numMatch[1], 10);
        dots = numMatch[2].length;
        s = numMatch[3];
    }
    if (!s) return { moveNumOnly: true, moveNum, dots };
    if (s === "*" || s === "1-0" || s === "0-1" || s === "1/2-1/2" || s === "½-½") {
        return { result: s };
    }
    if (s[0] === "$" && /^\$\d+$/.test(s)) {
        return { nagOnly: s };
    }
    if (STANDALONE_NAG_MAP[s]) {
        return { nagOnly: STANDALONE_NAG_MAP[s] };
    }
    if (s === "--" || s === "Z0" || s === "0000") {
        return { san: "--", nags: [], isNull: true, moveNum, dots };
    }

    const nags = [];
    if (s.includes("!!")) nags.push("$3");
    else if (s.includes("!?")) nags.push("$5");
    else if (s.includes("?!")) nags.push("$6");
    else if (s.includes("??")) nags.push("$4");
    else if (s.includes("!")) nags.push("$1");
    else if (s.includes("?")) nags.push("$2");

    if (/\+-/.test(s)) nags.push("$18");
    else if (/(-\+|−\+)/.test(s)) nags.push("$19");
    else if (s.includes("±")) nags.push("$16");
    else if (s.includes("∓")) nags.push("$17");
    else if (s.includes("⩲")) nags.push("$14");
    else if (s.includes("⩱")) nags.push("$15");
    else if (s.includes("∞")) nags.push("$13");

    if (FIGURINE_MAP[s[0]]) {
        s = FIGURINE_MAP[s[0]] + s.slice(1);
    }
    s = s.replace(/^0-0-0/, "O-O-O").replace(/^0-0/, "O-O");
    // Strip trailing Informant/Unicode eval marks while keeping promotion =Q/R/B/N/D/T/A/C
    s = s.replace(/(=[QRBNDTCA])[!?+#±∓⩲⩱∞=−\-+↑⭡→⭢⇆⮅□⨀⊕∆⌓ΝN]+$/u, "$1");
    s = s.replace(/[!?±∓⩲⩱∞−↑⭡→⭢⇆⮅□⨀⊕∆⌓Ν]+$/gu, "");
    s = s.replace(/(\+-|-\+|−\+|\+−|=)+$/g, "");
    s = s.replace(/=([DTAC])(?=[+#]?$)/, (_, p) => "=" + SPANISH_PIECE_MAP[p]);

    if (SAN_CORE_RE.test(s)) {
        const res = { san: s, nags, moveNum, dots };
        if (/^R[a-h1-8x]/.test(s)) {
            res.rawAlt = "K" + s.slice(1);
        }
        return res;
    }
    if (s.endsWith("N") && s.length > 2 && SAN_CORE_RE.test(s.slice(0, -1))) {
        const base = s.slice(0, -1);
        const res = { san: base, nags, moveNum, dots };
        if (/^R[a-h1-8x]/.test(base)) {
            res.rawAlt = "K" + base.slice(1);
        }
        return res;
    }
    if (/^[DCAT][a-h1-8x]/.test(s)) {
        const mapped = SPANISH_PIECE_MAP[s[0]] + s.slice(1);
        if (SAN_CORE_RE.test(mapped)) {
            return { san: mapped, nags, moveNum, dots, rawAlt: s };
        }
    }
    return null;
}

function healBrokenFenSyntax(fen, firstMoveSan) {
    if (!fen || fen === DEFAULT_START_FEN) return DEFAULT_START_FEN;
    if (isValidFenQuick(fen)) return fen;
    const c = new Chess();
    if (c.load(fen)) return fen;

    const parts = String(fen).trim().split(/\s+/);
    const rows = (parts[0] || "").split("/");
    if (rows.length === 8) {
        // Fix multi-digit empty-square typo e.g. R1BR14 -> R1BR4
        const fixedRows = rows.map((row) => {
            if (/\d{2,}/.test(row)) {
                const m = row.match(/^(.*?)(\d{2,})(.*)$/);
                if (m) {
                    let used = 0;
                    const rest = m[1] + m[3];
                    for (let i = 0; i < rest.length; ++i) {
                        const ch = rest[i];
                        used += (ch >= "1" && ch <= "8") ? (ch.charCodeAt(0) - 48) : 1;
                    }
                    const rem = 8 - used;
                    if (rem >= 1 && rem <= 8) {
                        return m[1] + String(rem) + m[3];
                    }
                }
            }
            return row;
        });
        const cand1 = [fixedRows.join("/"), ...parts.slice(1)].join(" ");
        if (c.load(cand1)) return cand1;

        // Fix square-coordinate typo embedded in rank e.g. N1Nd4nn1 on rank 4 -> N1Nb1nn1
        for (let rIdx = 0; rIdx < 8; ++rIdx) {
            const rankNum = String(8 - rIdx);
            const sqRe = new RegExp("[a-h]" + rankNum);
            if (sqRe.test(rows[rIdx])) {
                const pieces = ["b", "B", "n", "N", "p", "P", "r", "R", "q", "Q", "k", "K"];
                for (let pi = 0; pi < pieces.length; ++pi) {
                    const prePost = rows[rIdx].split(sqRe);
                    if (prePost.length === 2) {
                        let used = 1;
                        const rest = prePost[0] + prePost[1];
                        for (let i = 0; i < rest.length; ++i) {
                            const ch = rest[i];
                            used += (ch >= "1" && ch <= "8") ? (ch.charCodeAt(0) - 48) : 1;
                        }
                        const rem = 8 - used;
                        if (rem >= 0 && rem <= 7) {
                            const newRow = prePost[0] + pieces[pi] + (rem > 0 ? String(rem) : "") + prePost[1];
                            const testRows = [...rows];
                            testRows[rIdx] = newRow;
                            const cand2 = [testRows.join("/"), ...parts.slice(1)].join(" ");
                            if (c.load(cand2)) {
                                if (!firstMoveSan || c.move(firstMoveSan, { sloppy: true })) {
                                    return cand2;
                                }
                            }
                        }
                    }
                }
            }
        }
    }
    return DEFAULT_START_FEN;
}

function tokenizeAst(body) {
    const root = [];
    const stack = [root];
    let i = 0;
    const len = body.length;
    while (i < len) {
        const ch = body[i];
        if (ch <= " ") {
            i += 1;
            continue;
        }
        if (ch === "{") {
            const end = body.indexOf("}", i + 1);
            stack[stack.length - 1].push({
                type: "comment",
                text: end === -1 ? body.slice(i + 1) : body.slice(i + 1, end)
            });
            if (end === -1) break;
            i = end + 1;
            continue;
        }
        if (ch === ";") {
            const end = body.indexOf("\n", i + 1);
            stack[stack.length - 1].push({
                type: "comment",
                text: end === -1 ? body.slice(i + 1) : body.slice(i + 1, end)
            });
            if (end === -1) break;
            i = end + 1;
            continue;
        }
        if (ch === "(") {
            const rav = [];
            stack[stack.length - 1].push({ type: "rav", items: rav });
            stack.push(rav);
            i += 1;
            continue;
        }
        if (ch === ")") {
            if (stack.length > 1) stack.pop();
            i += 1;
            continue;
        }
        let j = i;
        while (j < len) {
            const c = body[j];
            if (c <= " " || c === "{" || c === "}" || c === "(" || c === ")" || c === ";") break;
            j += 1;
        }
        stack[stack.length - 1].push({ type: "word", val: body.slice(i, j) });
        i = j;
    }
    return root;
}

function buildSyntacticNodes(items, basePly, expectedFullMove, startBlackTurn, rootCommentTarget, isRav, nowTs) {
    let headNodes = null;
    let currentSiblings = null;
    let lastNode = null;
    let ply = basePly;
    let pendingPreComments = [];
    let pendingMoveNum = null;
    let pendingDots = 0;
    let firstVar = -1;

    for (let idx = 0; idx < items.length; ++idx) {
        const it = items[idx];
        if (it.type === "comment") {
            const cObj = parseCommentBlock(it.text);
            if (!cObj) continue;
            if (lastNode) {
                appendCommentToHolder(lastNode, cObj);
            } else if (rootCommentTarget && !isRav) {
                appendCommentToHolder(rootCommentTarget, cObj);
            } else {
                pendingPreComments.push(cObj);
            }
            continue;
        }
        if (it.type === "word") {
            const res = parseSanSyntactic(it.val);
            if (!res) {
                const note = astItemsToReadableNote(items.slice(idx));
                if (note) {
                    const cObj = { text: `[Nota PGN: ${note}]` };
                    if (lastNode) appendCommentToHolder(lastNode, cObj);
                    else if (rootCommentTarget) appendCommentToHolder(rootCommentTarget, cObj);
                }
                break;
            }
            if (res.moveNumOnly) {
                pendingMoveNum = res.moveNum;
                pendingDots = res.dots;
                continue;
            }
            if (res.result) continue;
            if (res.nagOnly) {
                if (lastNode) {
                    lastNode.nags = Array.from(new Set([...(lastNode.nags || []), res.nagOnly]));
                }
                continue;
            }

            const effMoveNum = res.moveNum !== null ? res.moveNum : pendingMoveNum;
            const effDots = res.moveNum !== null ? res.dots : pendingDots;
            pendingMoveNum = null;
            pendingDots = 0;

            const relPly = ply - basePly + (startBlackTurn ? 1 : 0);
            const curFullMove = expectedFullMove + Math.floor(relPly / 2);
            const isBlackNow = (relPly % 2) === 1;

            if (isRav && effMoveNum !== null) {
                if (effMoveNum !== curFullMove || (effDots >= 3 && !isBlackNow)) {
                    if (!headNodes) {
                        return { nodes: [], firstVar: -1, rejectedRav: true };
                    }
                    const note = astItemsToReadableNote(items.slice(idx));
                    if (note && lastNode) {
                        appendCommentToHolder(lastNode, { text: `(${note})` });
                    }
                    break;
                }
            }

            const node = new Node(res.san);
            node.updated = nowTs;
            node.move_index = ply;
            if (res.rawAlt) node._rawAlt = res.rawAlt;
            if (res.nags && res.nags.length > 0) {
                node.nags = Array.from(new Set(res.nags));
            }
            if (pendingPreComments.length > 0) {
                for (let pci = 0; pci < pendingPreComments.length; ++pci) {
                    appendCommentToHolder(node, pendingPreComments[pci]);
                }
                pendingPreComments = [];
            }

            const siblings = [node];
            if (!headNodes) headNodes = siblings;
            else if (lastNode) lastNode.children = siblings;
            currentSiblings = siblings;
            lastNode = node;
            ply += 1;
            continue;
        }
        if (it.type === "rav") {
            if (!lastNode || !currentSiblings) {
                const note = astItemsToReadableNote(it.items);
                if (note && rootCommentTarget) {
                    appendCommentToHolder(rootCommentTarget, { text: `(${note})` });
                }
                continue;
            }
            const lastRelPly = lastNode.move_index - basePly + (startBlackTurn ? 1 : 0);
            const lastFullMove = expectedFullMove + Math.floor(lastRelPly / 2);
            const lastWasBlack = (lastRelPly % 2) === 1;

            const hasNull = it.items.some(x => x.type === "word" && /^(\d+\.+)?(--|Z0|0000)$/.test(x.val));
            let firstMoveParsed = null;
            let firstMoveIdx = -1;
            for (let ri = 0; ri < it.items.length; ++ri) {
                const sub = it.items[ri];
                if (sub.type === "word") {
                    const p = parseSanSyntactic(sub.val);
                    if (!p) break;
                    if (p.moveNumOnly) continue;
                    if (p.san) {
                        firstMoveParsed = p;
                        firstMoveIdx = ri;
                        break;
                    }
                }
            }

            // Also inspect standalone NAG immediately following first move (e.g. `7... O-O ?!`)
            let nextStandaloneDubious = false;
            if (firstMoveIdx >= 0) {
                for (let ri = firstMoveIdx + 1; ri < it.items.length; ++ri) {
                    const nxt = it.items[ri];
                    if (nxt.type === "comment") continue;
                    if (nxt.type === "word") {
                        const np = parseSanSyntactic(nxt.val);
                        if (np && np.nagOnly && (np.nagOnly === "$2" || np.nagOnly === "$4" || np.nagOnly === "$6")) {
                            nextStandaloneDubious = true;
                        }
                    }
                    break;
                }
            }

            const isDubious = nextStandaloneDubious || (
                firstMoveParsed &&
                Array.isArray(firstMoveParsed.nags) &&
                firstMoveParsed.nags.some(n => n === "$2" || n === "$4" || n === "$6")
            );

            let attached = false;
            if (!hasNull && firstMoveParsed && !isDubious && firstMoveParsed.san !== lastNode.move) {
                const subRes = buildSyntacticNodes(it.items, lastNode.move_index, lastFullMove, lastWasBlack, null, true, nowTs);
                if (!subRes.rejectedRav && subRes.nodes && subRes.nodes.length > 0) {
                    for (let si = 0; si < subRes.nodes.length; ++si) {
                        const sn = subRes.nodes[si];
                        if (sn.move !== lastNode.move && !currentSiblings.some(e => e.move === sn.move)) {
                            currentSiblings.push(sn);
                            attached = true;
                        }
                    }
                    if (attached && firstVar === -1) {
                        firstVar = lastNode.move_index;
                    }
                }
            }
            if (!attached) {
                const note = astItemsToReadableNote(it.items);
                if (note) {
                    appendCommentToHolder(lastNode, { text: `(${note})` });
                }
            }
        }
    }

    if (!isRav && headNodes && headNodes.length === 1 && headNodes[0].move === "--" && headNodes[0].children.length === 0) {
        if (headNodes[0].comments && rootCommentTarget) {
            for (let ci = 0; ci < headNodes[0].comments.length; ++ci) {
                appendCommentToHolder(rootCommentTarget, headNodes[0].comments[ci]);
            }
        }
        headNodes = [];
    }

    return {
        nodes: headNodes || [],
        firstVar,
        rejectedRav: false
    };
}

export function parse_pgn_to_trees_robust(rawPgn) {
    const chunks = split_pgn_games_robust(rawPgn);
    const trees = [];
    const nowTs = Date.now();

    for (let gi = 0; gi < chunks.length; ++gi) {
        const lines = chunks[gi].split(/\r?\n/);
        const headers = {};
        const bodyLines = [];
        let inBrace = false;

        for (let li = 0; li < lines.length; ++li) {
            const line = lines[li].replace(/\ufeff/g, "");
            const m = !inBrace && line.trim().match(PGN_TAG_HEADER_RE);
            if (m) {
                headers[m[1]] = m[2].replace(/\\"/g, '"').replace(/\\\\/g, "\\");
                continue;
            }
            bodyLines.push(line);
            for (let ci = 0; ci < line.length; ++ci) {
                if (!inBrace && line[ci] === ";") break;
                if (line[ci] === "{") inBrace = true;
                else if (line[ci] === "}") inBrace = false;
            }
        }

        const ast = tokenizeAst(bodyLines.join("\n"));
        let firstSan = null;
        for (let ai = 0; ai < ast.length; ++ai) {
            if (ast[ai].type === "word") {
                const p = parseSanSyntactic(ast[ai].val);
                if (p && p.san && p.san !== "--") {
                    firstSan = p.san;
                    break;
                }
            }
        }

        const rawFen = headers.FEN;
        const startFen = healBrokenFenSyntax(rawFen, firstSan);
        if (rawFen) {
            headers.FEN = startFen;
        }

        const fenParts = startFen.split(/\s+/);
        const startBlack = fenParts[1] === "b";
        const startFullMove = parseInt(fenParts[5] || "1", 10) || 1;

        const tree = new Tree(0);
        tree.headers = headers;
        tree.comments = [];
        const built = buildSyntacticNodes(ast, 0, startFullMove, startBlack, tree, false, nowTs);
        tree.root = built.nodes;
        tree.first_variation = built.firstVar >= 0 ? built.firstVar : null;

        // Keep game if it has headers, moves, or comments
        const hasMeta = Object.keys(headers).length > 0;
        const hasComments = Array.isArray(tree.comments) && tree.comments.length > 0;
        if (tree.root.length > 0 || hasMeta || hasComments) {
            trees.push(tree);
        }
    }
    return trees;
}

function summarizeSubtreeText(node) {
    if (!node) return "";
    const parts = [node.move];
    if (Array.isArray(node.comments) && node.comments[0] && node.comments[0].text) {
        parts.push(node.comments[0].text);
    }
    if (Array.isArray(node.children) && node.children[0]) {
        parts.push(summarizeSubtreeText(node.children[0]));
    }
    return parts.join(" ");
}

function recomputeFirstVariation(nodes) {
    let minVar = -1;
    function walk(list) {
        if (!Array.isArray(list) || list.length === 0) return;
        if (list.length > 1) {
            const idx = typeof list[0].move_index === "number" ? list[0].move_index : -1;
            if (idx >= 0 && (minVar === -1 || idx < minVar)) {
                minVar = idx;
            }
        }
        for (let i = 0; i < list.length; ++i) {
            if (list[i] && Array.isArray(list[i].children) && list[i].children.length > 0) {
                walk(list[i].children);
            }
        }
    }
    walk(nodes);
    return minVar >= 0 ? minVar : null;
}

export function ensure_chapter_tree_validated(trees, chIdx) {
    if (!Array.isArray(trees) || chIdx < 0 || chIdx >= trees.length) return;
    const tr = trees[chIdx];
    if (!tr || tr._validated) return;
    tr._validated = true;

    let fen = (tr.headers && tr.headers.FEN) || DEFAULT_START_FEN;
    const c = new Chess();
    if (!c.load(fen)) {
        fen = DEFAULT_START_FEN;
        if (tr.headers) tr.headers.FEN = fen;
    }

    // Heal midgame continuation puzzles whose [FEN] has a typo but previous chapter ended cleanly right before it
    if (Array.isArray(tr.root) && tr.root.length > 0 && tr.root[0] && tr.root[0].move && tr.root[0].move !== "--") {
        const cTest = new Chess(fen);
        let firstOk = !!(cTest.move(tr.root[0].move) || cTest.move(tr.root[0].move, { sloppy: true }));
        if (!firstOk && tr.root[0]._rawAlt) {
            firstOk = !!cTest.move(tr.root[0]._rawAlt, { sloppy: true });
        }
        if (!firstOk && chIdx > 0 && trees[chIdx - 1]) {
            ensure_chapter_tree_validated(trees, chIdx - 1);
            const prevTr = trees[chIdx - 1];
            const prevSim = new Chess((prevTr.headers && prevTr.headers.FEN) || DEFAULT_START_FEN);
            let cur = prevTr.root;
            while (cur && cur[0]) {
                if (cur[0].move === "--") {
                    prevSim.load(flip_fen_turn(prevSim.fen()));
                } else {
                    const pm = prevSim.move(cur[0].move) || prevSim.move(cur[0].move, { sloppy: true });
                    if (!pm) break;
                }
                cur = cur[0].children;
            }
            const prevEndFen = prevSim.fen();
            const cPrevTest = new Chess(prevEndFen);
            if (cPrevTest.move(tr.root[0].move) || cPrevTest.move(tr.root[0].move, { sloppy: true })) {
                fen = prevEndFen;
                if (!tr.headers) tr.headers = {};
                tr.headers.FEN = prevEndFen;
            }
        }
    }

    function cleanNodes(nodes, curFen, parentHolder) {
        if (!Array.isArray(nodes) || nodes.length === 0) return [];
        const valid = [];
        for (let i = 0; i < nodes.length; ++i) {
            const n = nodes[i];
            if (!n || !n.move) continue;
            const sim = new Chess(curFen);
            if (n.move === "--") {
                sim.load(flip_fen_turn(curFen));
            } else {
                let mv = sim.move(n.move) || sim.move(n.move, { sloppy: true });
                if (!mv && n._rawAlt) {
                    mv = sim.move(n._rawAlt, { sloppy: true });
                }
                if (!mv) {
                    if (parentHolder) {
                        appendCommentToHolder(parentHolder, { text: `(${summarizeSubtreeText(n)})` });
                    }
                    continue;
                }
                n.move = mv.san;
            }
            delete n._rawAlt;
            if (Array.isArray(n.children) && n.children.length > 0) {
                n.children = cleanNodes(n.children, sim.fen(), n);
            }
            valid.push(n);
        }
        return valid;
    }

    tr.root = cleanNodes(tr.root, fen, tr);
    if (tr.root.length === 1 && tr.root[0].move === "--" && (!tr.root[0].children || tr.root[0].children.length === 0)) {
        if (Array.isArray(tr.root[0].comments)) {
            for (let ci = 0; ci < tr.root[0].comments.length; ++ci) {
                appendCommentToHolder(tr, tr.root[0].comments[ci]);
            }
        }
        tr.root = [];
    }
    tr.first_variation = recomputeFirstVariation(tr.root);
}

export function is_cached_trees_healthy(cachedTrees, rawPgn) {
    if (!Array.isArray(cachedTrees) || cachedTrees.length === 0) return false;
    for (let i = 0; i < cachedTrees.length; ++i) {
        const t = cachedTrees[i];
        if (!t || !Array.isArray(t.root)) return false;
        if (t.root.length === 1 && t.root[0] && t.root[0].move === "--" &&
            (!Array.isArray(t.root[0].children) || t.root[0].children.length === 0)) {
            return false;
        }
    }
    if (rawPgn && typeof rawPgn === "string" && rawPgn.length > 0) {
        const chunks = split_pgn_games_robust(rawPgn);
        if (chunks.length > cachedTrees.length) {
            return false;
        }
    }
    return true;
}
