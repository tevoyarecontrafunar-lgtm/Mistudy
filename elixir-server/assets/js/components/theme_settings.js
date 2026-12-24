import { sounds, SOUND_EVENTS } from "../modules/sounds.js";

// Theme, Board, Piece Styles, Individual Sounds, SRS Pace, Daily Goal, Backup & Selection Modal

function clearIndexedDBTrees() {
    if (typeof indexedDB === "undefined") return Promise.resolve();
    return new Promise((resolve) => {
        try {
            const req = indexedDB.open("listudy_unlimited_db", 1);
            req.onupgradeneeded = (e) => {
                const d = e.target.result;
                if (!d.objectStoreNames.contains("study_trees")) d.createObjectStore("study_trees");
            };
            req.onsuccess = (e) => {
                try {
                    const db = e.target.result;
                    if (!db.objectStoreNames.contains("study_trees")) {
                        resolve();
                        return;
                    }
                    const tx = db.transaction("study_trees", "readwrite");
                    tx.objectStore("study_trees").clear();
                    tx.oncomplete = () => resolve();
                    tx.onerror = () => resolve();
                } catch (_err) {
                    resolve();
                }
            };
            req.onerror = () => resolve();
        } catch (_err) {
            resolve();
        }
    });
}

function getDailyGoalTarget() {
    const val = parseInt(localStorage.getItem("listudy_daily_goal") || "50", 10);
    if (isNaN(val) || val < 5) return 50;
    return Math.min(1000, val);
}

let cachedTodayMoves = 0;
let cachedStreakDays = 0;

function renderDailyGoalUI() {
    const goal = getDailyGoalTarget();
    const pct = Math.max(0, Math.min(100, Math.round((cachedTodayMoves / goal) * 100)));
    const done = cachedTodayMoves >= goal;
    const loc = window.LISTUDY_LOCALE || "es";
    const doneTxt = (window.i18n && window.i18n.daily_goal_done) || (loc === "en" ? "Goal reached!" : "¡Meta cumplida!");

    const homeTxt = document.getElementById("home_goal_progress_text");
    const homeBar = document.getElementById("home_goal_bar_fill");
    const homeStreak = document.getElementById("home_goal_streak");
    const homeBadge = document.getElementById("home_goal_status_badge");
    if (homeTxt) homeTxt.innerText = `${cachedTodayMoves} / ${goal}`;
    if (homeBar) homeBar.style.width = `${pct}%`;
    if (homeStreak) homeStreak.innerText = String(cachedStreakDays);
    if (homeBadge) {
        homeBadge.innerText = done ? `✓ ${doneTxt}` : `${pct}%`;
        homeBadge.className = done ? "srs_pill" : "";
    }

    const studyTxt = document.getElementById("study_goal_text");
    const studyFill = document.getElementById("study_goal_fill");
    if (studyTxt) studyTxt.innerText = `${cachedTodayMoves}/${goal}`;
    if (studyFill) studyFill.style.width = `${pct}%`;

    const settingsInp = document.getElementById("settings_daily_goal_input");
    if (settingsInp && document.activeElement !== settingsInp) {
        settingsInp.value = String(goal);
    }
    document.querySelectorAll(".daily_goal_preset_btn").forEach(btn => {
        btn.classList.toggle("active", Number(btn.getAttribute("data-goal")) === goal);
    });
}

window.incrementDailyGoalCounter = function() {
    cachedTodayMoves += 1;
    renderDailyGoalUI();
};

function initDailyGoal() {
    const hasHome = Boolean(document.getElementById("home_daily_goal_card"));
    const hasStudy = Boolean(document.getElementById("study_daily_goal_pill"));
    const hasSettings = Boolean(document.getElementById("settings_daily_goal_input"));
    if (!hasHome && !hasStudy && !hasSettings) return;

    const settingsInp = document.getElementById("settings_daily_goal_input");
    if (settingsInp) {
        settingsInp.value = String(getDailyGoalTarget());
        settingsInp.addEventListener("change", () => {
            const v = Math.max(5, Math.min(1000, parseInt(settingsInp.value, 10) || 50));
            localStorage.setItem("listudy_daily_goal", String(v));
            renderDailyGoalUI();
        });
    }

    document.querySelectorAll(".daily_goal_preset_btn").forEach(btn => {
        btn.addEventListener("click", (e) => {
            e.preventDefault();
            const g = Math.max(5, Math.min(1000, parseInt(btn.getAttribute("data-goal"), 10) || 50));
            localStorage.setItem("listudy_daily_goal", String(g));
            renderDailyGoalUI();
        });
    });

    renderDailyGoalUI();
    fetch(`/api/stats/dashboard?locale=${encodeURIComponent(window.LISTUDY_LOCALE || "es")}`, { cache: "no-store" })
        .then(r => r.ok ? r.json() : null)
        .then(data => {
            if (!data || !data.ok) return;
            cachedTodayMoves = Number(data.today_moves || 0);
            cachedStreakDays = Number(data.current_streak || 0);
            renderDailyGoalUI();
        })
        .catch(() => {});
}

function initBackupControls(openModalFn) {
    const exportBtn = document.getElementById("export_backup_btn");
    const homeExportBtn = document.getElementById("home_export_backup_btn");
    const restoreBtn = document.getElementById("restore_backup_btn");
    const homeRestoreBtn = document.getElementById("home_restore_backup_btn");
    const fileInp = document.getElementById("backup_restore_file");
    const modeSel = document.getElementById("backup_restore_mode");
    const statusEl = document.getElementById("backup_status_msg");
    const loc = window.LISTUDY_LOCALE || "es";

    const triggerExport = (e) => {
        if (e) e.preventDefault();
        window.location.href = "/api/backup/export";
    };
    if (exportBtn) exportBtn.addEventListener("click", triggerExport);
    if (homeExportBtn) homeExportBtn.addEventListener("click", triggerExport);

    if (restoreBtn && fileInp) {
        restoreBtn.addEventListener("click", (e) => {
            e.preventDefault();
            fileInp.value = "";
            fileInp.click();
        });
    }
    if (homeRestoreBtn) {
        homeRestoreBtn.addEventListener("click", (e) => {
            e.preventDefault();
            if (openModalFn) {
                openModalFn();
                setTimeout(() => {
                    const bEl = document.getElementById("export_backup_btn");
                    if (bEl) bEl.scrollIntoView({ behavior: "smooth", block: "center" });
                }, 40);
            } else if (fileInp) {
                fileInp.value = "";
                fileInp.click();
            }
        });
    }

    if (fileInp) {
        fileInp.addEventListener("change", async () => {
            if (!fileInp.files || fileInp.files.length === 0) return;
            const file = fileInp.files[0];
            const mode = modeSel ? modeSel.value : "merge";
            const fd = new FormData();
            fd.append("mode", mode);
            fd.append("backup_file", file);

            if (restoreBtn) restoreBtn.disabled = true;
            if (statusEl) statusEl.innerText = loc === "en" ? "Restoring..." : "Restaurando...";
            try {
                const resp = await fetch("/api/backup/restore", { method: "POST", body: fd });
                const res = await resp.json();
                if (!resp.ok || !res.ok) {
                    throw new Error((res && res.error) || `HTTP ${resp.status}`);
                }
                await clearIndexedDBTrees();
                if (statusEl) {
                    statusEl.style.color = "#4ade80";
                    statusEl.innerText = (loc === "en" ? "✓ Backup restored" : "✓ Backup restaurado") + ` (${res.studies_count})`;
                }
                setTimeout(() => { window.location.reload(); }, 450);
            } catch (err) {
                if (statusEl) {
                    statusEl.style.color = "#f87171";
                    statusEl.innerText = "Error: " + err.message;
                }
            } finally {
                if (restoreBtn) restoreBtn.disabled = false;
            }
        });
    }
}

function initThemeSettings() {
    const modal = document.getElementById("theme_settings_modal");
    const quickBtn = document.getElementById("nav_theme_quick_btn");
    const menuBtn = document.getElementById("open_theme_settings");
    const closeX = document.getElementById("close_theme_settings_modal");
    const doneBtn = document.getElementById("done_theme_settings_btn");
    const colorInput = document.getElementById("theme_custom_color_input");
    const hexText = document.getElementById("theme_custom_hex_text");
    const applyCustomBtn = document.getElementById("apply_custom_theme_btn");
    const cards = document.querySelectorAll(".theme_preset_card");
    const boardCards = document.querySelectorAll(".board_preset_card");
    const pieceCards = document.querySelectorAll(".piece_preset_card");
    const srsPaceSel = document.getElementById("srs_pace_select");

    function syncSoundMixerUI() {
        for (const ev of SOUND_EVENTS) {
            const cfg = sounds.getEventConfig(ev);
            const chk = document.getElementById(`snd_enable_${ev}`);
            const vol = document.getElementById(`snd_vol_${ev}`);
            const pct = document.getElementById(`snd_pct_${ev}`);
            if (chk) chk.checked = Boolean(cfg.enabled);
            if (vol && document.activeElement !== vol) vol.value = String(cfg.volume);
            if (pct) pct.innerText = `${Math.round(cfg.volume * 100)}%`;
        }
    }

    function syncThemeModalUI() {
        const cur = localStorage.getItem("data-theme") || "dark";
        const savedHex = localStorage.getItem("listudy_custom_bg") || "#161625";
        cards.forEach(c => {
            c.classList.toggle("active", c.getAttribute("data-theme-choice") === cur);
        });
        if (colorInput) colorInput.value = /^#[0-9a-fA-F]{6}$/.test(savedHex) ? savedHex : "#161625";
        if (hexText) hexText.value = savedHex;

        const curBoard = localStorage.getItem("chessground_background") || "blue";
        const curPiece = localStorage.getItem("chessground_piece") || "cburnett";
        boardCards.forEach(b => {
            b.classList.toggle("active", b.getAttribute("data-board-choice") === curBoard);
        });
        pieceCards.forEach(p => {
            p.classList.toggle("active", p.getAttribute("data-piece-choice") === curPiece);
        });
        const legacyBg = document.getElementById("chessboard_background");
        const legacyPc = document.getElementById("chessboard_pieces");
        if (legacyBg) legacyBg.value = curBoard;
        if (legacyPc) legacyPc.value = curPiece;

        if (srsPaceSel) {
            const curPace = localStorage.getItem("listudy_srs_pace") || "1.0";
            srsPaceSel.value = ["1.5", "1.0", "0.5"].includes(curPace) ? curPace : "1.0";
        }
        const altMoveChk = document.getElementById("alt_move_enabled_checkbox");
        if (altMoveChk) {
            altMoveChk.checked = localStorage.getItem("listudy_alt_move_enabled") !== "false";
        }
        syncSoundMixerUI();
        renderDailyGoalUI();
    }

    function openModal(e) {
        if (e) e.preventDefault();
        if (!modal) return;
        syncThemeModalUI();
        modal.style.display = "block";
    }

    function closeModal() {
        if (modal) modal.style.display = "none";
    }

    if (quickBtn) quickBtn.addEventListener("click", openModal);
    if (menuBtn) menuBtn.addEventListener("click", openModal);
    if (closeX) closeX.addEventListener("click", closeModal);
    if (doneBtn) doneBtn.addEventListener("click", closeModal);

    cards.forEach(card => {
        card.addEventListener("click", () => {
            const choice = card.getAttribute("data-theme-choice") || "dark";
            if (typeof window.applyListudyTheme === "function") {
                window.applyListudyTheme(choice);
            }
            syncThemeModalUI();
        });
    });

    if (colorInput) {
        colorInput.addEventListener("input", () => {
            const hex = colorInput.value;
            if (hexText) hexText.value = hex;
            if (typeof window.applyListudyTheme === "function") {
                window.applyListudyTheme("custom", hex);
            }
            syncThemeModalUI();
        });
    }

    if (applyCustomBtn) {
        applyCustomBtn.addEventListener("click", () => {
            let hex = (hexText ? hexText.value : (colorInput ? colorInput.value : "#161625")).trim();
            if (!hex.startsWith("#")) hex = "#" + hex;
            if (!/^#[0-9a-fA-F]{3}([0-9a-fA-F]{3})?$/.test(hex)) {
                hex = colorInput ? colorInput.value : "#161625";
            }
            if (typeof window.applyListudyTheme === "function") {
                window.applyListudyTheme("custom", hex);
            }
            syncThemeModalUI();
        });
    }

    boardCards.forEach(card => {
        card.addEventListener("click", () => {
            const choice = card.getAttribute("data-board-choice") || "blue";
            if (typeof window.applyBoardAndPieces === "function") {
                window.applyBoardAndPieces(choice, null);
            }
            syncThemeModalUI();
        });
    });

    pieceCards.forEach(card => {
        card.addEventListener("click", () => {
            const choice = card.getAttribute("data-piece-choice") || "cburnett";
            if (typeof window.applyBoardAndPieces === "function") {
                window.applyBoardAndPieces(null, choice);
            }
            syncThemeModalUI();
        });
    });

    function bindGalleryFilter(inputId, gridId, cardSelector) {
        const inp = document.getElementById(inputId);
        const grid = document.getElementById(gridId);
        if (!inp || !grid) return;
        inp.addEventListener("input", () => {
            const q = inp.value.trim().toLowerCase();
            grid.querySelectorAll(cardSelector).forEach(card => {
                const hay = (card.getAttribute("data-filter-text") || card.textContent || "").toLowerCase();
                card.style.display = (!q || hay.includes(q)) ? "" : "none";
            });
        });
    }
    bindGalleryFilter("v55_boards_filter", "v55_board_theme_grid", ".board_preset_card");
    bindGalleryFilter("v55_pieces_filter", "v55_piece_style_grid", ".piece_preset_card");

    // Individual Sound Mixer bindings
    for (const ev of SOUND_EVENTS) {
        const chk = document.getElementById(`snd_enable_${ev}`);
        const vol = document.getElementById(`snd_vol_${ev}`);
        const tst = document.getElementById(`snd_test_${ev}`);
        if (chk) {
            chk.addEventListener("change", () => {
                sounds.setEventConfig(ev, chk.checked, undefined);
                syncSoundMixerUI();
            });
        }
        if (vol) {
            const onVol = () => {
                sounds.setEventConfig(ev, undefined, parseFloat(vol.value));
                const pct = document.getElementById(`snd_pct_${ev}`);
                if (pct) pct.innerText = `${Math.round(parseFloat(vol.value) * 100)}%`;
            };
            vol.addEventListener("input", onVol);
            vol.addEventListener("change", onVol);
        }
        if (tst) {
            tst.addEventListener("click", (e) => {
                e.preventDefault();
                sounds.play(ev, { force: true });
            });
        }
    }
    sounds.onConfigChange(syncSoundMixerUI);

    if (srsPaceSel) {
        const savedPace = localStorage.getItem("listudy_srs_pace") || "1.0";
        if (["1.5", "1.0", "0.5"].includes(savedPace)) srsPaceSel.value = savedPace;
        srsPaceSel.addEventListener("change", () => {
            localStorage.setItem("listudy_srs_pace", srsPaceSel.value);
        });
    }

    const altMoveChk = document.getElementById("alt_move_enabled_checkbox");
    if (altMoveChk) {
        altMoveChk.checked = localStorage.getItem("listudy_alt_move_enabled") !== "false";
        altMoveChk.addEventListener("change", () => {
            localStorage.setItem("listudy_alt_move_enabled", altMoveChk.checked ? "true" : "false");
            try {
                window.dispatchEvent(new CustomEvent("listudy-altmove-sync"));
            } catch (_e) {}
        });
    }

    window.addEventListener("listudy-altmove-sync", syncThemeModalUI);
    window.addEventListener("listudy-appearance-sync", syncThemeModalUI);
    window.addEventListener("click", (ev) => {
        if (ev.target === modal) closeModal();
    });

    initBackupControls(() => openModal());
}

async function readIdbPracticedMap() {
    const out = {};
    if (typeof indexedDB === "undefined") return out;
    try {
        const db = await new Promise((resolve, reject) => {
            const req = indexedDB.open("listudy_unlimited_db", 1);
            req.onupgradeneeded = (e) => {
                const d = e.target.result;
                if (!d.objectStoreNames.contains("study_trees")) d.createObjectStore("study_trees");
            };
            req.onsuccess = (e) => resolve(e.target.result);
            req.onerror = () => reject(req.error);
        });
        await new Promise((resolve) => {
            const tx = db.transaction("study_trees", "readonly");
            const st = tx.objectStore("study_trees");
            const cursorReq = st.openCursor();
            cursorReq.onsuccess = (e) => {
                const cursor = e.target.result;
                if (!cursor) {
                    resolve();
                    return;
                }
                const studyId = cursor.key;
                const rec = cursor.value;
                if (rec && Array.isArray(rec.trees)) {
                    out[studyId] = rec.trees.map(tr => {
                        let prac = false;
                        function walk(nodes) {
                            if (!Array.isArray(nodes)) return;
                            for (const n of nodes) {
                                if (!n) continue;
                                if ((n.value && n.value > 0) || n.due || n.attempts || n.errors) {
                                    prac = true;
                                    return;
                                }
                                if (n.children) walk(n.children);
                            }
                        }
                        if (tr && tr.root) walk(tr.root);
                        return { practiced: prac, paused: Boolean(tr && tr.paused) };
                    });
                }
                cursor.continue();
            };
            cursorReq.onerror = () => resolve();
        });
    } catch (_e) {}
    return out;
}

function initCustomSelectionReviewModal() {
    const openBtn = document.getElementById("home_select_review_btn");
    const modal = document.getElementById("review_selection_modal");
    if (!openBtn || !modal) return;

    const closeX = document.getElementById("close_review_selection_modal");
    const cancelBtn = document.getElementById("cancel_review_selection_btn");
    const launchBtn = document.getElementById("launch_review_selection_btn");
    const searchInput = document.getElementById("sel_review_search");
    const listBox = document.getElementById("sel_review_studies_list");
    const countSummary = document.getElementById("sel_count_summary");
    const loc = window.LISTUDY_LOCALE || "es";

    let catalogStudies = [];
    const selectedSet = new Set();

    function updateSummary() {
        const cnt = selectedSet.size;
        if (countSummary) {
            countSummary.innerText = loc === "en"
                ? `${cnt} chapter(s) selected`
                : `${cnt} capítulo(s) seleccionado(s)`;
        }
        if (launchBtn) launchBtn.disabled = cnt === 0;
    }

    function renderCatalog(query = "") {
        if (!listBox) return;
        listBox.innerHTML = "";
        const q = query.toLowerCase().trim();

        if (catalogStudies.length === 0) {
            listBox.innerHTML = `<p style="opacity:0.8;">${loc === "en" ? "No studies found. Create a study first." : "No hay estudios guardados aún. Crea un estudio primero."}</p>`;
            updateSummary();
            return;
        }

        const frag = document.createDocumentFragment();
        for (const st of catalogStudies) {
            const studyMatch = q === "" ||
                st.title.toLowerCase().includes(q) ||
                (st.eco_code && st.eco_code.toLowerCase().includes(q)) ||
                (st.opening_label && st.opening_label.toLowerCase().includes(q));

            const matchingChs = (st.chapters || []).filter(ch => studyMatch || ch.title.toLowerCase().includes(q));
            if (matchingChs.length === 0) continue;

            const grp = document.createElement("div");
            grp.className = "sel_study_group";

            const hdr = document.createElement("div");
            hdr.className = "sel_study_header";

            const masterLbl = document.createElement("label");
            masterLbl.style.cssText = "display:flex; align-items:center; gap:8px; margin-bottom:0; cursor:pointer;";

            const masterCb = document.createElement("input");
            masterCb.type = "checkbox";
            masterCb.style.marginBottom = "0";
            const allChecked = matchingChs.every(ch => selectedSet.has(`${st.id}:${ch.index}`));
            const someChecked = matchingChs.some(ch => selectedSet.has(`${st.id}:${ch.index}`));
            masterCb.checked = allChecked;
            masterCb.indeterminate = !allChecked && someChecked;

            const titleSpan = document.createElement("span");
            const badge = st.is_tactics ? "🧩" : (st.color === "black" ? "⚫" : "⚪");
            titleSpan.innerHTML = `<b>${badge} ${escapeHtml(st.title)}</b> <span style="opacity:0.75; font-weight:normal; font-size:0.9em;">(${matchingChs.length} caps.${st.eco_code ? " • " + escapeHtml(st.eco_code) : ""})</span>`;

            masterLbl.appendChild(masterCb);
            masterLbl.appendChild(titleSpan);
            hdr.appendChild(masterLbl);
            grp.appendChild(hdr);

            const sub = document.createElement("div");
            sub.className = "sel_chapters_sublist";

            const childCbs = [];
            for (const ch of matchingChs) {
                const key = `${st.id}:${ch.index}`;
                const itemLbl = document.createElement("label");
                itemLbl.className = "sel_chapter_item";

                const cb = document.createElement("input");
                cb.type = "checkbox";
                cb.style.marginBottom = "0";
                cb.checked = selectedSet.has(key);
                cb.addEventListener("change", () => {
                    if (cb.checked) selectedSet.add(key);
                    else selectedSet.delete(key);
                    const nowAll = childCbs.every(x => x.checked);
                    const nowSome = childCbs.some(x => x.checked);
                    masterCb.checked = nowAll;
                    masterCb.indeterminate = !nowAll && nowSome;
                    updateSummary();
                });
                childCbs.push(cb);

                const txt = document.createElement("span");
                txt.style.cssText = "overflow:hidden; text-overflow:ellipsis; white-space:nowrap;";
                const extra = ch.paused ? " ⏸" : (ch.is_due ? " 📅" : (ch.practiced ? ` (${ch.pct}%)` : ""));
                txt.innerText = `${ch.title}${extra}`;
                txt.title = ch.title;

                itemLbl.appendChild(cb);
                itemLbl.appendChild(txt);
                sub.appendChild(itemLbl);
            }

            masterCb.addEventListener("change", () => {
                for (let i = 0; i < matchingChs.length; ++i) {
                    const key = `${st.id}:${matchingChs[i].index}`;
                    childCbs[i].checked = masterCb.checked;
                    if (masterCb.checked) selectedSet.add(key);
                    else selectedSet.delete(key);
                }
                masterCb.indeterminate = false;
                updateSummary();
            });

            grp.appendChild(sub);
            frag.appendChild(grp);
        }

        listBox.appendChild(frag);
        updateSummary();
    }

    function escapeHtml(s) {
        return String(s || "")
            .replace(/&/g, "&amp;")
            .replace(/</g, "&lt;")
            .replace(/>/g, "&gt;")
            .replace(/"/g, "&quot;");
    }

    async function openSelectionModal() {
        modal.style.display = "block";
        if (listBox) listBox.innerHTML = `<p>${loc === "en" ? "Loading studies..." : "Cargando estudios..."}</p>`;
        try {
            const [resp, idbMap] = await Promise.all([
                fetch(`/api/studies/catalog?locale=${encodeURIComponent(loc)}`, { cache: "no-store" }),
                readIdbPracticedMap()
            ]);
            const data = await resp.json();
            catalogStudies = (data && data.studies) || [];
            for (const st of catalogStudies) {
                const idbArr = idbMap[st.id];
                if (Array.isArray(idbArr) && Array.isArray(st.chapters)) {
                    st.chapters.forEach((ch, idx) => {
                        if (idbArr[idx]) {
                            if (idbArr[idx].practiced) ch.practiced = true;
                            if (idbArr[idx].paused) {
                                ch.paused = true;
                                ch.is_due = false;
                            }
                        }
                    });
                }
            }
            if (selectedSet.size === 0) {
                let added = 0;
                for (const st of catalogStudies) {
                    for (const ch of (st.chapters || [])) {
                        if (ch.practiced && !ch.paused) {
                            selectedSet.add(`${st.id}:${ch.index}`);
                            added++;
                        }
                    }
                }
                if (added === 0 && catalogStudies[0] && catalogStudies[0].chapters) {
                    for (const ch of catalogStudies[0].chapters) {
                        selectedSet.add(`${catalogStudies[0].id}:${ch.index}`);
                    }
                }
            }
            renderCatalog(searchInput ? searchInput.value : "");
        } catch (err) {
            if (listBox) listBox.innerHTML = `<p style="color:#ef4444;">Error: ${escapeHtml(err.message)}</p>`;
        }
    }

    const closeModal = () => { modal.style.display = "none"; };
    openBtn.addEventListener("click", openSelectionModal);
    if (closeX) closeX.addEventListener("click", closeModal);
    if (cancelBtn) cancelBtn.addEventListener("click", closeModal);
    window.addEventListener("click", (ev) => {
        if (ev.target === modal) closeModal();
    });

    if (searchInput) {
        searchInput.addEventListener("input", () => renderCatalog(searchInput.value));
    }

    const bindQuick = (id, predicate) => {
        const btn = document.getElementById(id);
        if (!btn) return;
        btn.addEventListener("click", () => {
            selectedSet.clear();
            for (const st of catalogStudies) {
                for (const ch of (st.chapters || [])) {
                    if (predicate(st, ch)) {
                        selectedSet.add(`${st.id}:${ch.index}`);
                    }
                }
            }
            renderCatalog(searchInput ? searchInput.value : "");
        });
    };

    bindQuick("sel_quick_all", () => true);
    bindQuick("sel_quick_none", () => false);
    bindQuick("sel_quick_practiced", (_st, ch) => Boolean(ch.practiced && !ch.paused));
    bindQuick("sel_quick_due", (_st, ch) => Boolean(ch.is_due && !ch.paused));

    if (launchBtn) {
        launchBtn.addEventListener("click", () => {
            if (selectedSet.size === 0) return;
            const items = Array.from(selectedSet).map(k => {
                const [study_id, chStr] = k.split(":");
                return { study_id, chapter_idx: parseInt(chStr, 10) || 0 };
            });
            const start_mode = (document.getElementById("sel_start_mode") || {}).value || "random";
            const order_mode = (document.getElementById("sel_order_mode") || {}).value || "shuffle";
            const cfg = { items, start_mode, order_mode, created_at: Date.now() };
            localStorage.setItem("listudy_custom_review_config", JSON.stringify(cfg));
            window.location.href = `/${loc}/review?mode=custom`;
        });
    }
}

document.addEventListener("DOMContentLoaded", () => {
    initThemeSettings();
    initDailyGoal();
    initCustomSelectionReviewModal();
});
