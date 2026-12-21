package data

import (
	"bufio"
	"bytes"
	"io/fs"
	"regexp"
	"sort"
	"strings"
)

type ECOVariation struct {
	Code    string   `json:"code"`
	NameEN  string   `json:"name_en"`
	NameES  string   `json:"name_es"`
	PGN     string   `json:"pgn"`
	Moves   []string `json:"-"`
}

func (v ECOVariation) Name(locale string) string {
	if locale == "en" {
		return v.NameEN
	}
	return v.NameES
}

type ECOCodeGroup struct {
	Code        string
	PrimaryES   string
	PrimaryEN   string
	SamplePGN   string
	Variations  []ECOVariation
	StudyCount  int
}

func (g ECOCodeGroup) PrimaryName(locale string) string {
	if locale == "en" {
		return g.PrimaryEN
	}
	return g.PrimaryES
}

func (g ECOCodeGroup) FullLabel(locale string) string {
	return g.Code + " — " + g.PrimaryName(locale)
}

type ECOVolume struct {
	Letter     string
	TitleES    string
	TitleEN    string
	SubtitleES string
	SubtitleEN string
	Codes      []ECOCodeGroup
}

func (v ECOVolume) Title(locale string) string {
	if locale == "en" {
		return v.TitleEN
	}
	return v.TitleES
}

func (v ECOVolume) Subtitle(locale string) string {
	if locale == "en" {
		return v.SubtitleEN
	}
	return v.SubtitleES
}

var (
	AllECOVariations []ECOVariation
	ecoCodeMap       = map[string]ECOCodeGroup{}
	ECOVolumes       []ECOVolume
)


var spanishOpeningTerms = [][2]string{
	{"Sicilian Defense", "Defensa Siciliana"},
	{"French Defense", "Defensa Francesa"},
	{"Caro-Kann Defense", "Defensa Caro-Kann"},
	{"Ruy Lopez", "Apertura Española (Ruy López)"},
	{"Italian Game", "Apertura Italiana"},
	{"Scotch Game", "Apertura Escocesa"},
	{"Petrov's Defense", "Defensa Petrov"},
	{"Russian Game", "Defensa Petrov (Rusa)"},
	{"Philidor Defense", "Defensa Philidor"},
	{"King's Gambit Accepted", "Gambito de Rey Aceptado"},
	{"King's Gambit Declined", "Gambito de Rey Rehusado"},
	{"King's Gambit", "Gambito de Rey"},
	{"Vienna Game", "Apertura Vienesa"},
	{"Bishop's Opening", "Apertura del Alfil"},
	{"Four Knights Game", "Apertura de los Cuatro Caballos"},
	{"Three Knights Opening", "Apertura de los Tres Caballos"},
	{"Pirc Defense", "Defensa Pirc"},
	{"Modern Defense", "Defensa Moderna"},
	{"Alekhine Defense", "Defensa Alekhine"},
	{"Scandinavian Defense", "Defensa Escandinava"},
	{"Nimzowitsch Defense", "Defensa Nimzowitsch"},
	{"Owen Defense", "Defensa Owen"},
	{"Queen's Gambit Declined", "Gambito de Dama Rehusado"},
	{"Queen's Gambit Accepted", "Gambito de Dama Aceptado"},
	{"Queen's Gambit", "Gambito de Dama"},
	{"Slav Defense", "Defensa Eslava"},
	{"Semi-Slav Defense", "Defensa Semi-Eslava"},
	{"Grünfeld Defense", "Defensa Grünfeld"},
	{"Neo-Grünfeld Defense", "Defensa Neo-Grünfeld"},
	{"King's Indian Defense", "Defensa India de Rey"},
	{"Nimzo-Indian Defense", "Defensa Nimzoindia"},
	{"Queen's Indian Defense", "Defensa India de Dama"},
	{"Bogo-Indian Defense", "Defensa Bogoindia"},
	{"Old Indian Defense", "Defensa India Antigua"},
	{"Catalan Opening", "Apertura Catalana"},
	{"English Opening", "Apertura Inglesa"},
	{"Réti Opening", "Apertura Réti"},
	{"Zukertort Opening", "Apertura Zukertort"},
	{"Dutch Defense", "Defensa Holandesa"},
	{"Benoni Defense", "Defensa Benoni"},
	{"Benko Gambit", "Gambito Benko (Volga)"},
	{"Budapest Defense", "Gambito Budapest"},
	{"London System", "Sistema Londres"},
	{"Torre Attack", "Ataque Torre"},
	{"Trompowsky Attack", "Ataque Trompowsky"},
	{"Colle System", "Sistema Colle"},
	{"Bird Opening", "Apertura Bird"},
	{"Larsen's Opening", "Apertura Larsen (1.b3)"},
	{"Nimzo-Larsen Attack", "Ataque Nimzo-Larsen"},
	{"Sokolsky Opening", "Apertura Sokolsky (1.b4)"},
	{"King's Indian Attack", "Ataque Indio de Rey"},
	{"Queen's Pawn Game", "Apertura de Peón de Dama"},
	{"King's Pawn Game", "Apertura de Peón de Rey"},
	{"Indian Defense", "Defensa India"},
	{"Dragon Variation", "Variante Dragón"},
	{"Accelerated Dragon", "Dragón Acelerado"},
	{"Yugoslav Attack", "Ataque Yugoslavo"},
	{"Najdorf Variation", "Variante Najdorf"},
	{"Scheveningen Variation", "Variante Scheveningen"},
	{"Sveshnikov Variation", "Variante Sveshnikov"},
	{"Kalashnikov Variation", "Variante Kalashnikov"},
	{"Taimanov Variation", "Variante Taimanov"},
	{"Kan Variation", "Variante Kan"},
	{"Alapin Variation", "Variante Alapin"},
	{"Closed Variation", "Variante Cerrada"},
	{"Open Variation", "Variante Abierta"},
	{"Advance Variation", "Variante del Avance"},
	{"Exchange Variation", "Variante del Cambio"},
	{"Winawer Variation", "Variante Winawer"},
	{"Tarrasch Variation", "Variante Tarrasch"},
	{"Classical Variation", "Variante Clásica"},
	{"Modern Variation", "Variante Moderna"},
	{"Main Line", "Línea Principal"},
	{"Marshall Attack", "Ataque Marshall"},
	{"Berlin Defense", "Defensa Berlinesa"},
	{"Morphy Defense", "Defensa Morphy"},
	{"Two Knights Defense", "Defensa de los Dos Caballos"},
	{"Giuoco Piano", "Giuoco Piano"},
	{"Evans Gambit", "Gambito Evans"},
	{"Panov Attack", "Ataque Panov"},
	{"Fianchetto Variation", "Variante del Fianchetto"},
	{"Sämisch Variation", "Variante Sämisch"},
	{"Four Pawns Attack", "Ataque de los Cuatro Peones"},
	{"Variation", "Variante"},
	{"Defense", "Defensa"},
	{"Attack", "Ataque"},
	{"Gambit", "Gambito"},
	{"System", "Sistema"},
	{"Opening", "Apertura"},
	{"Accepted", "Aceptado"},
	{"Declined", "Rehusado"},
	{"Countergambit", "Contragambito"},
}

func translateOpeningToES(nameEN string) string {
	out := nameEN
	for _, pair := range spanishOpeningTerms {
		if strings.Contains(out, pair[0]) {
			out = strings.ReplaceAll(out, pair[0], pair[1])
		}
	}
	return out
}

func LoadECOFromBytes(tsv []byte) error {
	return loadECOFromScanner(bufio.NewScanner(bytes.NewReader(tsv)))
}

func LoadECO(staticFS fs.FS) error {
	f, err := staticFS.Open("eco.tsv")
	if err != nil {
		f, err = staticFS.Open("eco/eco.tsv")
		if err != nil {
			return err
		}
	}
	defer f.Close()
	return loadECOFromScanner(bufio.NewScanner(f))
}

func loadECOFromScanner(scanner *bufio.Scanner) error {
	AllECOVariations = nil
	ecoCodeMap = map[string]ECOCodeGroup{}
	ECOVolumes = nil
	grouped := map[string]*ECOCodeGroup{}
	var codeOrder []string
	first := true
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if first {
			first = false
			continue
		}
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 3 {
			continue
		}
		code := strings.TrimSpace(parts[0])
		nameEN := strings.TrimSpace(parts[1])
		pgnMoves := strings.TrimSpace(parts[2])
		nameES := translateOpeningToES(nameEN)
		moves := parseMainlineSANMoves(pgnMoves, 40)

		v := ECOVariation{
			Code:   code,
			NameEN: nameEN,
			NameES: nameES,
			PGN:    pgnMoves,
			Moves:  moves,
		}
		AllECOVariations = append(AllECOVariations, v)

		grp, exists := grouped[code]
		if !exists {
			grp = &ECOCodeGroup{
				Code:      code,
				PrimaryEN: nameEN,
				PrimaryES: nameES,
				SamplePGN: pgnMoves,
			}
			grouped[code] = grp
			codeOrder = append(codeOrder, code)
		} else {
			// Prefer shorter base family name as the canonical title for the ECO code
			if !strings.Contains(nameEN, ":") && strings.Contains(grp.PrimaryEN, ":") {
				grp.PrimaryEN = nameEN
				grp.PrimaryES = nameES
				grp.SamplePGN = pgnMoves
			}
		}
		grp.Variations = append(grp.Variations, v)
	}

	sort.Strings(codeOrder)

	volMeta := []struct {
		Letter, TitleES, TitleEN, SubES, SubEN string
	}{
		{"A", "Volumen A (A00–A99)", "Volume A (A00–A99)", "Aperturas de Flanco, Inglesa (1.c4), Réti (1.Cf3), Holandesa, Benoni", "Flank Openings, English (1.c4), Réti (1.Nf3), Dutch, Benoni"},
		{"B", "Volumen B (B00–B99)", "Volume B (B00–B99)", "Semiabiertas: Defensa Siciliana, Caro-Kann, Pirc, Moderna, Alekhine, Escandinava", "Semi-Open Games: Sicilian, Caro-Kann, Pirc, Modern, Alekhine, Scandinavian"},
		{"C", "Volumen C (C00–C99)", "Volume C (C00–C99)", "Abiertas (1.e4 e5) y Defensa Francesa: Española, Italiana, Escocesa, Gambito de Rey", "Open Games (1.e4 e5) & French Defense: Ruy Lopez, Italian, Scotch, King's Gambit"},
		{"D", "Volumen D (D00–D99)", "Volume D (D00–D99)", "Cerradas y Semicerradas: Gambito de Dama, Eslava, Semi-Eslava, Defensa Grünfeld", "Closed & Semi-Closed Games: Queen's Gambit, Slav, Semi-Slav, Grünfeld Defense"},
		{"E", "Volumen E (E00–E99)", "Volume E (E00–E99)", "Defensas Indias: Catalana, India de Dama, Nimzoindia, Defensa India de Rey", "Indian Defenses: Catalan, Queen's Indian, Nimzo-Indian, King's Indian Defense"},
	}

	ECOVolumes = nil
	for _, vm := range volMeta {
		vol := ECOVolume{
			Letter:     vm.Letter,
			TitleES:    vm.TitleES,
			TitleEN:    vm.TitleEN,
			SubtitleES: vm.SubES,
			SubtitleEN: vm.SubEN,
		}
		for _, code := range codeOrder {
			if strings.HasPrefix(code, vm.Letter) {
				g := *grouped[code]
				ecoCodeMap[code] = g
				vol.Codes = append(vol.Codes, g)
			}
		}
		ECOVolumes = append(ECOVolumes, vol)
	}

	return scanner.Err()
}

var (
	ecoHeaderCaptureRe = regexp.MustCompile(`(?m)^\[\s*ECO\s+"([A-E][0-9]{2})"\s*\]`)
	moveNumberTokenRe  = regexp.MustCompile(`^[0-9]+\.+$`)
	leadMoveNumRe      = regexp.MustCompile(`^[0-9]+\.+`)
	cleanSANTrailRe    = regexp.MustCompile(`[!?+#=−±∓⩲⩱∞↑⭡→⭢⇆⮅□⨀⊕∆⌓Ν\-]+$`)
)

func cleanSANToken(tok string) string {
	tok = leadMoveNumRe.ReplaceAllString(strings.TrimSpace(tok), "")
	tok = strings.TrimLeft(tok, ".…")
	if tok == "" || tok == "--" || tok == "Z0" || tok == "0000" {
		return ""
	}
	tok = strings.ReplaceAll(tok, "0-0-0", "O-O-O")
	tok = strings.ReplaceAll(tok, "0-0", "O-O")
	tok = cleanSANTrailRe.ReplaceAllString(tok, "")
	if tok == "" || tok == "--" {
		return ""
	}
	return tok
}

func parseMainlineSANMoves(pgnBody string, maxPlies int) []string {
	// Strip {...} comments, ;... comments, and (...) variations keeping only mainline tokens
	var cleaned strings.Builder
	inBrace := false
	inLineComment := false
	parenDepth := 0

	for i := 0; i < len(pgnBody); i++ {
		ch := pgnBody[i]
		if inLineComment {
			if ch == '\n' {
				inLineComment = false
				cleaned.WriteByte(' ')
			}
			continue
		}
		if inBrace {
			if ch == '}' {
				inBrace = false
				cleaned.WriteByte(' ')
			}
			continue
		}
		if ch == '{' {
			inBrace = true
			continue
		}
		if ch == ';' {
			inLineComment = true
			continue
		}
		if ch == '(' {
			parenDepth++
			continue
		}
		if ch == ')' {
			if parenDepth > 0 {
				parenDepth--
			}
			continue
		}
		if parenDepth == 0 {
			if ch == '.' {
				cleaned.WriteString(". ")
			} else {
				cleaned.WriteByte(ch)
			}
		}
	}

	fields := strings.Fields(cleaned.String())
	var moves []string
	for _, f := range fields {
		if moveNumberTokenRe.MatchString(f) {
			continue
		}
		if strings.HasPrefix(f, "$") {
			continue
		}
		if f == "1-0" || f == "0-1" || f == "1/2-1/2" || f == "½-½" || f == "*" {
			break
		}
		san := cleanSANToken(f)
		if san == "" {
			continue
		}
		moves = append(moves, san)
		if len(moves) >= maxPlies {
			break
		}
	}
	return moves
}

// DetectECOFromPGN inspects up to the first 60 playable opening games of a PGN, matching their opening moves
// against all 3,865 official ECO variations (longest move prefix wins) or falling back to [ECO "..."].
func DetectECOFromPGN(pgnBytes []byte) (code string, labelES string, labelEN string) {
	pgnBytes = NormalizePGNBytes(pgnBytes)
	raw := string(pgnBytes)
	games := extractSampleGameBodies(raw, 160)

	type candidate struct {
		v     ECOVariation
		depth int
		count int
	}
	bestByCode := map[string]*candidate{}
	sampledOpenings := 0

	for _, gBody := range games {
		if strings.Contains(gBody, `[FEN "`) && !strings.Contains(gBody, "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR") {
			continue // custom midgame FEN
		}
		// Strip header lines
		var moveLines []string
		for _, ln := range strings.Split(gBody, "\n") {
			t := strings.TrimSpace(strings.TrimPrefix(ln, "\ufeff"))
			if strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") && strings.Contains(t, `"`) {
				continue
			}
			moveLines = append(moveLines, ln)
		}
		moves := parseMainlineSANMoves(strings.Join(moveLines, "\n"), 36)
		if len(moves) == 0 {
			continue
		}
		sampledOpenings++
		if sampledOpenings > 60 {
			break
		}

		var bestMatch *ECOVariation
		bestLen := 0
		for i := range AllECOVariations {
			ev := &AllECOVariations[i]
			if len(ev.Moves) == 0 || len(ev.Moves) > len(moves) || len(ev.Moves) <= bestLen {
				continue
			}
			match := true
			for k := 0; k < len(ev.Moves); k++ {
				if cleanSANToken(ev.Moves[k]) != moves[k] {
					match = false
					break
				}
			}
			if match {
				bestLen = len(ev.Moves)
				bestMatch = ev
			}
		}

		if bestMatch != nil {
			c, ok := bestByCode[bestMatch.Code]
			if !ok {
				bestByCode[bestMatch.Code] = &candidate{v: *bestMatch, depth: bestLen, count: 1}
			} else {
				c.count++
				if bestLen > c.depth {
					c.depth = bestLen
					c.v = *bestMatch
				}
			}
		}
	}

	// Pick dominant ECO code (highest frequency, tie-broken by deepest ply match)
	var winner *candidate
	for _, c := range bestByCode {
		if winner == nil || c.count > winner.count || (c.count == winner.count && c.depth > winner.depth) {
			winner = c
		}
	}
	if winner != nil {
		return winner.v.Code,
			winner.v.Code + " — " + winner.v.NameES,
			winner.v.Code + " — " + winner.v.NameEN
	}

	// Fallback: check [ECO "B76"] tag header in PGN
	if m := ecoHeaderCaptureRe.FindStringSubmatch(raw); len(m) == 2 {
		c := m[1]
		if grp, ok := ecoCodeMap[c]; ok {
			return c, c + " — " + grp.PrimaryES, c + " — " + grp.PrimaryEN
		}
	}

	return "", "", ""
}

func extractSampleGameBodies(raw string, maxGames int) []string {
	lines := strings.Split(strings.TrimPrefix(raw, "\ufeff"), "\n")
	var games []string
	var cur []string
	seenBody := false
	inBrace := false

	for _, rawLine := range lines {
		t := strings.TrimSpace(strings.TrimPrefix(rawLine, "\ufeff"))
		isHeader := !inBrace && pgnTagHeaderRe.MatchString(t)
		if isHeader && seenBody {
			games = append(games, strings.Join(cur, "\n"))
			if len(games) >= maxGames {
				return games
			}
			cur = []string{rawLine}
			seenBody = false
		} else {
			cur = append(cur, rawLine)
			if !isHeader && t != "" {
				seenBody = true
			}
		}
		for i := 0; i < len(rawLine); i++ {
			if !inBrace && rawLine[i] == ';' && !isHeader {
				break
			}
			if rawLine[i] == '{' {
				inBrace = true
			} else if rawLine[i] == '}' {
				inBrace = false
			}
		}
	}
	if len(cur) > 0 && seenBody && len(games) < maxGames {
		games = append(games, strings.Join(cur, "\n"))
	}
	return games
}

func ResolveECOLabel(code string, locale string) string {
	if grp, ok := ecoCodeMap[strings.ToUpper(strings.TrimSpace(code))]; ok {
		return grp.FullLabel(locale)
	}
	return ""
}

func LookupECO(code string) (ECOCodeGroup, bool) {
	g, ok := ecoCodeMap[strings.ToUpper(strings.TrimSpace(code))]
	return g, ok
}
