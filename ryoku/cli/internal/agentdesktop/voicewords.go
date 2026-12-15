package agentdesktop

import (
	"regexp"
	"slices"
	"strings"
)

// Commands said in German, French, Spanish or Italian, as easyspeak takes
// them, become the English words the rules know. This runs only when the
// English reading matched nothing, so an English command never changes.
// Words are as normalizeSpeech leaves them: lower case, and "a", "an" and
// "the" already gone, so "vete a dormir" arrives as "vete dormir".
var foreignWords = map[string]string{
	// German
	"öffne": "open", "öffnen": "open", "starte": "open", "starten": "open", "zeige": "open",
	"schließe": "close", "schließen": "close", "beende": "close", "beenden": "close",
	"sehr laut": "very loud", "sehr leise": "very quiet", "lauter": "louder", "leiser": "quieter",
	"lautstärke": "volume", "auf": "to", "stumm": "mute", "stummschalten": "mute", "ton aus": "mute",
	"ton an": "unmute", "heller": "brighter", "dunkler": "dimmer", "wlan": "wi-fi",
	"flugmodus": "airplane mode", "nicht stören": "do not disturb", "einschalten": "on", "ein": "on",
	"an": "on", "ausschalten": "off", "aus": "off", "abspielen": "play", "fortsetzen": "play",
	"pausieren": "pause", "anhalten": "pause", "stopp": "pause", "nächstes lied": "next song",
	"nächster titel": "next song", "nächstes": "next", "vorheriges lied": "previous song",
	"vorheriger titel": "previous song", "vorheriges": "previous", "geh schlafen": "go to sleep",
	"schlafen gehen": "go to sleep", "hilfe": "help", "abbrechen": "cancel",
	"bildschirm sperren": "lock screen", "sperre bildschirm": "lock screen", "dokumente": "documents",
	"bilder": "pictures", "musik": "music", "schreibtisch": "desktop", "papierkorb": "trash",
	"einstellungen": "settings", "nach oben": "up", "nach unten": "down", "scrollen": "scroll",
	"scrolle": "scroll", "der": "", "die": "", "das": "", "den": "", "dem": "", "bitte": "", "mal": "",
	"eins": "1", "zwei": "2", "drei": "3", "vier": "4", "fünf": "5", "sechs": "6", "sieben": "7",
	"acht": "8", "neun": "9", "zehn": "10", "zwanzig": "20", "dreißig": "30", "vierzig": "40",
	"fünfzig": "50", "sechzig": "60", "siebzig": "70", "achtzig": "80", "neunzig": "90", "hundert": "100",
	// French
	"ouvre": "open", "ouvrir": "open", "lance": "open", "lancer": "open", "ferme": "close",
	"fermer": "close", "quitte": "close", "très fort": "very loud", "très bas": "very quiet",
	"plus fort": "louder", "monte son": "louder", "moins fort": "quieter", "baisse son": "quieter",
	"à": "to", "muet": "mute", "coupe son": "mute", "sourdine": "mute", "remets son": "unmute",
	"plus lumineux": "brighter", "plus sombre": "dimmer", "mode avion": "airplane mode",
	"ne pas déranger": "do not disturb", "active": "turn on", "allume": "turn on",
	"désactive": "turn off", "éteins": "turn off", "activé": "on", "désactivé": "off",
	"lecture": "play", "joue": "play", "reprends": "play", "suivant": "next", "chanson suivante": "next song",
	"précédent": "previous", "chanson précédente": "previous song", "va dormir": "go to sleep",
	"dors": "go to sleep", "aide": "help", "annule": "cancel", "verrouille l'écran": "lock screen",
	"téléchargements": "downloads", "images": "pictures", "musique": "music", "vidéos": "videos",
	"bureau": "desktop", "corbeille": "trash", "paramètres": "settings", "réglages": "settings",
	"vers bas": "down", "vers haut": "up", "défile": "scroll", "le": "", "les": "", "du": "",
	"des": "", "deux": "2", "trois": "3", "quatre": "4", "cinq": "5", "sept": "7", "huit": "8",
	"neuf": "9", "dix": "10", "vingt": "20", "trente": "30", "quarante": "40", "cinquante": "50",
	"soixante": "60", "cent": "100",
	// Spanish
	"abre": "open", "abrir": "open", "inicia": "open", "cierra": "close", "cerrar": "close",
	"muy alto": "very loud", "muy bajo": "very quiet", "más alto": "louder", "sube volumen": "louder",
	"más bajo": "quieter", "baja volumen": "quieter", "volumen": "volume", "al": "to",
	"silencio": "mute", "silenciar": "mute", "quitar silencio": "unmute", "más brillo": "brighter",
	"menos brillo": "dimmer", "modo avión": "airplane mode", "no molestar": "do not disturb",
	"activa": "turn on", "enciende": "turn on", "desactiva": "turn off", "apaga": "turn off",
	"encendido": "on", "apagado": "off", "reproduce": "play", "continúa": "play", "pausa": "pause",
	"siguiente canción": "next song", "siguiente": "next", "canción anterior": "previous song",
	"anterior": "previous", "vete dormir": "go to sleep", "duérmete": "go to sleep", "ayuda": "help",
	"cancela": "cancel", "bloquea pantalla": "lock screen", "descargas": "downloads",
	"documentos": "documents", "imágenes": "pictures", "música": "music", "vídeos": "videos",
	"escritorio": "desktop", "papelera": "trash", "ajustes": "settings", "configuración": "settings",
	"hacia abajo": "down", "hacia arriba": "up", "desplázate": "scroll", "el": "", "los": "",
	"las": "", "por favor": "", "dos": "2", "tres": "3", "cuatro": "4", "cinco": "5", "seis": "6",
	"siete": "7", "ocho": "8", "nueve": "9", "diez": "10", "veinte": "20", "treinta": "30",
	"cuarenta": "40", "cincuenta": "50", "sesenta": "60", "setenta": "70", "ochenta": "80",
	"noventa": "90", "cien": "100",
	// Italian
	"apri": "open", "avvia": "open", "chiudi": "close", "molto forte": "very loud",
	"molto piano": "very quiet", "più forte": "louder", "alza volume": "louder", "più piano": "quieter",
	"abbassa volume": "quieter", "muto": "mute", "silenzia": "mute", "riattiva audio": "unmute",
	"più luminoso": "brighter", "più scuro": "dimmer", "modalità aereo": "airplane mode",
	"non disturbare": "do not disturb", "attiva": "turn on", "accendi": "turn on",
	"disattiva": "turn off", "spegni": "turn off", "acceso": "on", "spento": "off", "riproduci": "play",
	"continua": "play", "successivo": "next", "prossima canzone": "next song", "precedente": "previous",
	"vai dormire": "go to sleep", "dormi": "go to sleep", "aiuto": "help", "annulla": "cancel",
	"blocca schermo": "lock screen", "scaricati": "downloads", "documenti": "documents",
	"immagini": "pictures", "musica": "music", "video": "videos", "scrivania": "desktop",
	"cestino": "trash", "impostazioni": "settings", "il": "", "lo": "", "gli": "", "per favore": "",
	"tre": "3", "quattro": "4", "cinque": "5", "sei": "6", "sette": "7", "otto": "8", "nove": "9",
	"dieci": "10", "venti": "20", "trenta": "30", "quaranta": "40", "cinquanta": "50", "cento": "100",
}

// articles go first, so "baisse le son" is read as "baisse son"; then the
// longest phrase, so "ton aus" is read before "aus"
var foreignOrder = func() []string {
	keys := make([]string, 0, len(foreignWords))
	for k := range foreignWords {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b string) int {
		if (foreignWords[a] == "") != (foreignWords[b] == "") {
			if foreignWords[a] == "" {
				return -1
			}
			return 1
		}
		return len(b) - len(a)
	})
	return keys
}()

// German puts the verb last: "Firefox öffnen" is "open firefox"
var verbLast = regexp.MustCompile(`^(.+) (open|close|scroll)$`)

func fromForeign(words string) string {
	text := " " + words + " "
	for _, k := range foreignOrder {
		for strings.Contains(text, " "+k+" ") {
			text = " " + strings.Join(strings.Fields(strings.Replace(text, " "+k+" ", " "+foreignWords[k]+" ", 1)), " ") + " "
		}
	}
	return verbLast.ReplaceAllString(strings.TrimSpace(text), "$2 $1")
}
