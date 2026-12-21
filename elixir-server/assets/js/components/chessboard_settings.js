document.addEventListener('DOMContentLoaded', function () {
    const background_localStorageKey = "chessground_background";
    const bg_selector = document.getElementById("chessboard_background");
    const chessboard_background = localStorage.getItem(background_localStorageKey) || "blue";
    if (bg_selector) {
        bg_selector.value = chessboard_background;
        bg_selector.onchange = function() {
            const new_background = bg_selector.value;
            if (typeof window.applyBoardAndPieces === "function") {
                window.applyBoardAndPieces(new_background, null);
            } else {
                const old_background = localStorage.getItem(background_localStorageKey) || "blue";
                localStorage.setItem(background_localStorageKey, new_background);
                document.documentElement.classList.remove(old_background);
                document.documentElement.classList.add(new_background);
            }
            window.dispatchEvent(new Event("listudy-appearance-sync"));
        };
    }

    const piece_localStorageKey = "chessground_piece";
    const piece_selector = document.getElementById("chessboard_pieces");
    const chessboard_piece = localStorage.getItem(piece_localStorageKey) || "cburnett";
    if (piece_selector) {
        piece_selector.value = chessboard_piece;
        piece_selector.onchange = function() {
            const new_piece = piece_selector.value;
            if (typeof window.applyBoardAndPieces === "function") {
                window.applyBoardAndPieces(null, new_piece);
            } else {
                const old_piece = localStorage.getItem(piece_localStorageKey) || "cburnett";
                localStorage.setItem(piece_localStorageKey, new_piece);
                document.documentElement.classList.remove(old_piece);
                document.documentElement.classList.add(new_piece);
            }
            window.dispatchEvent(new Event("listudy-appearance-sync"));
        };
    }
});
