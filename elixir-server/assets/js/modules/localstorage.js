function is_tree(key) {
    let s = key.split("_");
    if (s.length != 2) {
        return false;
    }

    return s[1] == "tree";
}

function tree_last_access(tree) {
    let dates = tree.map(x => x.root[0].updated);
    // console.log(Math.max(dates)) for some reason Math.max returns NaN so we do it by hand
    let max = 0;
    for (let d of dates) {
        if (d > max) {
            max = d;
        }
    }
    return max;
}

function compare_trees(a,b) {
    let tree_a = JSON.parse(localStorage.getItem(a));
    let tree_b = JSON.parse(localStorage.getItem(b));
    return tree_last_access(tree_b) - tree_last_access(tree_a);
}

function remove_tree(key) {
    let id = key.split("_")[0];
    let hash_key = id + "_hash";
    localStorage.removeItem(key);
    localStorage.removeItem(hash_key);
}

/*
 * Removes the oldest trees to make place for new trees (raised from 10 to 10000 for local unlimited usage)
 */
function clear_local_storage() {
    const limit = 10000;
    let tree_keys = Object.keys(localStorage).filter(is_tree);
    if (tree_keys.length < limit) {
        return;
    }
    tree_keys.sort(compare_trees);
    let to_remove = tree_keys.slice(limit);
    to_remove.forEach(remove_tree);
}

const IDB_NAME = "listudy_unlimited_db";
const IDB_STORE = "study_trees";

function open_trees_idb() {
    return new Promise((resolve, reject) => {
        if (typeof indexedDB === "undefined") {
            reject(new Error("IndexedDB unavailable"));
            return;
        }
        const req = indexedDB.open(IDB_NAME, 1);
        req.onupgradeneeded = function(event) {
            const db = event.target.result;
            if (!db.objectStoreNames.contains(IDB_STORE)) {
                db.createObjectStore(IDB_STORE);
            }
        };
        req.onsuccess = function(event) {
            resolve(event.target.result);
        };
        req.onerror = function(event) {
            reject(event.target.error);
        };
    });
}

async function idb_get_tree(study_id) {
    try {
        const db = await open_trees_idb();
        return await new Promise((resolve, reject) => {
            const tx = db.transaction(IDB_STORE, "readonly");
            const store = tx.objectStore(IDB_STORE);
            const req = store.get(study_id);
            req.onsuccess = () => resolve(req.result || null);
            req.onerror = () => reject(req.error);
        });
    } catch (_e) {
        return null;
    }
}

async function idb_set_tree(study_id, record) {
    try {
        const db = await open_trees_idb();
        await new Promise((resolve, reject) => {
            const tx = db.transaction(IDB_STORE, "readwrite");
            const store = tx.objectStore(IDB_STORE);
            const req = store.put(record, study_id);
            req.onsuccess = () => resolve();
            req.onerror = () => reject(req.error);
        });
    } catch (e) {
        console.log("IndexedDB save warning:", e);
    }
}

async function load_saved_trees(study_id, curr_hash, legacy_hash = null) {
    const hashMatches = (h) => h !== null && h !== undefined && (
        String(h) === String(curr_hash) ||
        (legacy_hash !== null && legacy_hash !== undefined && String(h) === String(legacy_hash))
    );

    // 1. Portable desktop server disk persistence (if running under listudy-portable.exe)
    if (typeof window !== "undefined" && window.LISTUDY_PORTABLE) {
        try {
            const resp = await fetch("/api/progress/" + encodeURIComponent(study_id), { cache: "no-store" });
            if (resp.ok) {
                const data = await resp.json();
                if (data && hashMatches(data.hash) && Array.isArray(data.trees) && data.trees.length > 0) {
                    return data.trees;
                }
            }
        } catch (_e) {
            // fall through to IndexedDB / localStorage
        }
    }

    // 2. IndexedDB (supports gigabytes — no 5MB localStorage cap)
    const idbRecord = await idb_get_tree(study_id);
    if (idbRecord && hashMatches(idbRecord.hash) && Array.isArray(idbRecord.trees) && idbRecord.trees.length > 0) {
        return idbRecord.trees;
    }

    // 3. Legacy localStorage fallback
    try {
        const hash_key = study_id + "_hash";
        const tree_key = study_id + "_tree";
        const last_hash = localStorage.getItem(hash_key);
        if (hashMatches(last_hash)) {
            const raw = localStorage.getItem(tree_key);
            if (raw) {
                const parsed = JSON.parse(raw);
                if (Array.isArray(parsed) && parsed.length > 0) {
                    return parsed;
                }
            }
        }
    } catch (_e) {
        // ignore
    }

    return null;
}

let save_timer = null;
let save_in_flight = false;
let pending_save_fn = null;

async function run_coalesced_save(saveFn) {
    if (save_in_flight) {
        pending_save_fn = saveFn;
        return;
    }
    save_in_flight = true;
    let next = saveFn;
    try {
        while (next) {
            pending_save_fn = null;
            await next();
            next = pending_save_fn;
        }
    } finally {
        save_in_flight = false;
    }
}

function save_trees_storage(study_id, curr_hash, trees, immediate = false, summary = null) {
    const doSave = async () => {
        const record = { hash: String(curr_hash), trees: trees, updated_at: Date.now() };
        await idb_set_tree(study_id, record);

        const canSyncLs = Array.isArray(trees) && trees.length <= 150;

        if (typeof window !== "undefined" && window.LISTUDY_PORTABLE) {
            try {
                const headers = { "Content-Type": "application/json" };
                if (summary) {
                    if (typeof summary.due_count === "number") headers["X-SRS-Due"] = String(summary.due_count);
                    if (typeof summary.mastery_pct === "number") headers["X-SRS-Pct"] = String(summary.mastery_pct);
                }
                await fetch("/api/progress/" + encodeURIComponent(study_id), {
                    method: "POST",
                    headers: headers,
                    body: JSON.stringify(record)
                });
            } catch (e) {
                console.log("Disk progress sync warning:", e);
            }
        }

        // Keep localStorage in sync only for small studies (<= 150 chapters & < 1.5MB)
        if (canSyncLs) {
            try {
                const treesJson = JSON.stringify(trees);
                if (treesJson.length < 1500000) {
                    localStorage.setItem(study_id + "_tree", treesJson);
                    localStorage.setItem(study_id + "_hash", String(curr_hash));
                }
            } catch (_e) {
                // Expected for large multi-hundred-game PGNs; IndexedDB + disk handle them
            }
        }
    };

    if (immediate) {
        if (save_timer) {
            clearTimeout(save_timer);
            save_timer = null;
        }
        return run_coalesced_save(doSave);
    }

    if (save_timer) {
        clearTimeout(save_timer);
    }
    const delayMs = (Array.isArray(trees) && trees.length > 200) ? 800 : 250;
    save_timer = setTimeout(() => {
        save_timer = null;
        run_coalesced_save(doSave);
    }, delayMs);
}

/**
 * Gets an option by key from local storage. Also verifies the key is one of the allowed values
 * in case the code has changed since the user used the app last time. In such case it falls back
 * on the default value.
 *
 * Pass a validate function to provide custom validation of the read value from local storage.
 * Pass a transform function to provide custom transformation of the value, such as convering to a number etc.
 */
function get_option_from_localstorage(key, default_value, allowed_values = undefined, {validate=function(){return true;},transform=function(f){return f;}}={
    validate:function(){return true;},
    transform:function(f){return f;}
} ) {

    let ls_value = localStorage.getItem(key);
    let is_allowed_value = allowed_values == undefined || allowed_values.indexOf(ls_value) >= 0;
    let transformed_value = transform(ls_value);
    if (transformed_value && is_allowed_value && validate(transformed_value)) {
        return transformed_value;
    } else {
        return default_value;
    }
}

export { clear_local_storage, get_option_from_localstorage, load_saved_trees, save_trees_storage };
