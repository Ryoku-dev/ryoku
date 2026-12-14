package wm

import (
	"slices"
	"strings"
)

// numberRows is what the keys 1 to 0 send unshifted, for every xkb layout whose
// row is not digits; "." leaves a key alone (a letter, or no symbol). An
// eleventh name is the key right of 0, listed where minus sits on the row. Read
// from xkeyboard-config with `xkbcli compile-keymap`. A layout that has a digit
// unshifted anywhere, like hu or the us Dvorak variants, keeps that key for it.
const numberRows = `
ampersand eacute quotedbl apostrophe parenleft minus egrave underscore ccedilla agrave parenright < ma ml dz fr tg sn ara:azerty ara:azerty_digits ma:french ml:fr-oss dz:ber dz:azerty-deadkeys dz:ar cm:french cm:azerty fr:nodeadkeys fr:oss fr:oss_nodeadkeys fr:oss_latin9 fr:latin9 fr:latin9_nodeadkeys fr:azerty fr:bre fr:oci ru:phonetic_azerty
Arabic_1 Arabic_2 Arabic_3 Arabic_4 Arabic_5 Arabic_6 Arabic_7 Arabic_8 Arabic_9 Arabic_0 < my tz ara:digits ara:buckwalter ara:mac ara:mac-phonetic ara:olpc iq:ku_ara id:melayu-phonetic id:melayu-phoneticx id:pegon-phonetic my:phonetic ir:ku_ara
Farsi_1 Farsi_2 Farsi_3 Farsi_4 Farsi_5 Farsi_6 Farsi_7 Farsi_8 Farsi_9 Farsi_0 < af ir af:ps af:uz af:fa-olpc af:ps-olpc af:uz-olpc in:urd-phonetic3 ir:pes_keypad ir:azb pk:urd-crulp pk:ara
. . . . . . . . . odiaeresis < hu:qwerty hu:101_qwertz_comma_dead hu:101_qwertz_comma_nodead hu:101_qwertz_dot_dead hu:101_qwertz_dot_nodead hu:101_qwerty_comma_dead hu:101_qwerty_comma_nodead hu:101_qwerty_dot_dead hu:101_qwerty_dot_nodead
U09E7 U09E8 U09E9 U09EA U09EB U09EC U09ED U09EE U09EF U09E6 < bd bd:probhat in:ben in:ben_probhat in:ben_baishakhi in:ben_bornona in:ben_gitanjali in:ben_inscript
ampersand eacute quotedbl apostrophe parenleft section egrave exclam ccedilla agrave < be be:oss be:oss_latin9 be:iso-alternate be:nodeadkeys be:wang fr:mac
plus ecaron scaron ccaron rcaron zcaron yacute aacute iacute eacute < cz cz:bksl cz:qwerty cz:qwerty_bksl cz:winkeys cz:winkeys-qwerty cz:qwerty-mac
U1041 U1042 U1043 U1044 U1045 U1046 U1047 U1048 U1049 U1040 < mm mm:zawgyi mm:mnw mm:mnw-a1 mm:zgt
U0967 U0968 U0969 U096A U096B U096C U096D U096E U096F U0966 < in np in:hin-wx in:marathi
plus lcaron scaron ccaron tcaron zcaron yacute aacute iacute eacute < sk sk:bksl sk:qwerty sk:qwerty_bksl
Armenian_full_stop Armenian_dza Armenian_hi Armenian_accent comma minus period guillemotleft guillemotright Armenian_o Armenian_ra < am:eastern am:eastern-alt am:western
quotedbl guillemotleft guillemotright parenleft parenright at plus minus slash asterisk < fr:bepo fr:bepo_latin9 fr:bepo_afnor
U0B67 U0B68 U0B69 U0B6A U0B6B U0B6C U0B6D U0B6E U0B6F U0B66 < in:ori in:ori-bolnagri in:ori-wx
U0F21 U0F22 U0F23 U0F24 U0F25 U0F26 U0F27 U0F28 U0F29 U0F20 < bt cn:tib
U1811 U1812 U1813 U1814 U1815 U1816 U1817 U1818 U1819 U1810 < cn:mon_trad_galik cn:mon_todo_galik
U0D67 U0D68 U0D69 U0D6A U0D6B U0D6C U0D6D U0D6E U0D6F U0D66 < in:mal in:mal_enhanced
kana_NU kana_FU kana_A kana_U kana_E kana_O kana_YA kana_YU kana_YO kana_WA < jp:kana jp:mac
quotedbl Cyrillic_schwa Ukrainian_i Cyrillic_en_descender Cyrillic_ghe_bar comma period Cyrillic_u_straight Cyrillic_u_straight_bar Cyrillic_ka_descender < kz kz:ext
U0EA2 U0E9F U0EC2 U0E96 U0EB8 U0EB9 U0E84 U0E95 U0E88 U0E82 < la la:stea
aogonek ccaron eogonek eabovedot iogonek scaron uogonek umacron doublelowquotemark leftdoublequotemark < lt lt:sgs
slash backslash period comma . exclam . uogonek iogonek parenleft < lt:lekp lt:lekpa
ampersand . quotedbl apostrophe parenleft minus . underscore . . parenright < ma:tifinagh ma:tifinagh-phonetic
ampersand asciitilde quotedbl apostrophe parenleft minus grave underscore asciicircum at parenright < ma:tifinagh-alt ma:tifinagh-alt-phonetic
ampersand U2D52 quotedbl apostrophe parenleft minus U2D64 underscore U2014 U200D parenright < ma:tifinagh-extended ma:tifinagh-extended-phonetic
exclam numerosign slash semicolon colon comma period underscore question percent < ru:typewriter-legacy ua:typewriter
ampersand bracketleft braceleft braceright parenleft equal asterisk parenright plus bracketright < us:dvp pl:dvp
Armenian_fe Armenian_dza Armenian_hyphen comma Armenian_full_stop Armenian_question U2024 Armenian_accent parenright Armenian_o < am
Armenian_e Armenian_to Armenian_pyur Armenian_dza Armenian_je Armenian_vyun Armenian_ligature_ew Armenian_ra Armenian_cha Armenian_tche < am:phonetic
Armenian_e Armenian_to Armenian_pyur Armenian_dza Armenian_je Armenian_vyun Armenian_ligature_ew Armenian_re Armenian_cha Armenian_tche < am:phonetic-alt
U1595 U1449 U1550 U1483 U1466 U1585 U14BB U14D0 U14EA U153E < ca:ike
ampersand combining_acute combining_grave parenleft braceleft braceright parenright U0302 U030C U0308 < cd
plus Cyrillic_hardsign Cyrillic_sha Cyrillic_che Cyrillic_shcha Cyrillic_zhe quotedbl section dollar equal < cz:rus
U1369 U136A U136B U136C U136D U136E U136F U1370 U1371 U137B < et
agrave eacute egrave ecircumflex parenleft parenright leftsinglequotemark rightsinglequotemark guillemotleft guillemotright < fr:afnor
equal slash minus egrave backslash dead_circumflex parenleft . parenright quotedbl < fr:dvorak
U201E U2116 percent parenleft colon semicolon question U2116 degree parenright < fr:geo
exclam U2116 comma semicolon percent colon question period parenleft parenright < ge:ergonomic
U07F1 U07EB U07F5 U07F4 parenleft minus U07EC U07FA U07ED U07EE parenright < gn
UA9D1 UA9D2 UA9D3 UA9D4 UA9D5 UA9D6 UA9D7 UA9D8 UA9D9 UA9D0 < id:javanese
U0AE7 U0AE8 U0AE9 U0AEA U0AEB U0AEC U0AED U0AEE U0AEF U0AE6 < in:guj
U0A67 U0A68 U0A69 U0A6A U0A6B U0A6C U0A6D U0A6E U0A6F U0A66 < in:guru
U0CE7 U0CE8 U0CE9 U0CEA U0CEB U0CEC U0CED U0CEE U0CEF U0CE6 < in:kan
UABF1 UABF2 UABF3 UABF4 UABF5 UABF6 UABF7 UABF8 UABF9 UABF0 < in:mni
U1C51 U1C52 U1C53 U1C54 U1C55 U1C56 U1C57 U1C58 U1C59 U1C50 < in:sat
U0BE7 U0BE8 U0BE9 U0BEA U0BEB U0BEC U0BED U0BEE U0BEF U0BF0 < in:tam_tamilnumbers
U0BE7 U0BE8 U0BE9 U0BEA U0BEB U0BEC U0BED U0BEE U0BEF U0BE6 < in:tamilnet_tamilnumbers
U0C67 U0C68 U0C69 U0C6A U0C6B U0C6C U0C6D U0C6E U0C6F U0C66 < in:tel
ampersand quotedbl apostrophe parenleft ccedilla egrave parenright sterling agrave eacute < it:mac
U17E1 U17E2 U17E3 U17E4 U17E5 U17E6 U17E7 U17E8 U17E9 U17E0 < kh
quotedbl aacute iacute nacute U01F5 comma period uacute yacute oacute < kz:latin
exclam quotedbl slash semicolon colon comma period question parenleft parenright < lt:ibm
exclam colon period asterisk underscore emdash equal comma semicolon slash < lt:ratise
exclam minus slash semicolon colon comma period equal parenleft parenright question < lt:std
exclam Cyrillic_o_bar U04A1 Cyrillic_ghe_bar U04AB colon U0499 Cyrillic_shha question numerosign < ru:bak
numerosign minus slash quotedbl colon comma period underscore question percent exclam < ru:typewriter
question parenleft parenright colon asterisk U04DD U04E7 U04F5 U04E5 U04DF < ru:udm
question numerosign Cyrillic_u_straight Cyrillic_schwa asterisk Cyrillic_en_descender Cyrillic_o_bar Cyrillic_shha Cyrillic_zhe_descender semicolon < ru:xal
U10C953 U10C954 U10C934 U10C955 U10C935 U10C956 U10C960 U10C97C U10C97B U10C974 < se:swl
Thai_lakkhangyao slash minus Thai_phosamphao Thai_thothung Thai_sarau Thai_saraue Thai_khokhwai Thai_totao Thai_chochan Thai_khokhai < th
equal Thai_leksong Thai_leksam Thai_leksi Thai_lekha Thai_sarauu Thai_lekchet Thai_lekpaet Thai_lekkao Thai_leksun < th:pat
Thai_baht slash minus Thai_phosamphao Thai_thothung Thai_sarau Thai_saraue Thai_khokhwai Thai_totao Thai_chochan Thai_khokhai < th:tis
. . . U13D9 U13E6 U13DC U13CB U13D6 U13D2 U13C4 < us:chr
abreve acircumflex ecircumflex ocircumflex combining_grave combining_hook combining_tilde combining_acute combining_belowdot dstroke < vn
ampersand dead_tilde quotedbl dead_acute parenleft minus dead_grave underscore ccedilla agrave parenright < vn:fr
`

// NumberRow spells the digits of a chord the way a keyboard layout sends them.
// Every compositor matches a shortcut by the key's unshifted symbol, so on
// AZERTY SUPER + 1 is never seen: that key says ampersand.
type NumberRow struct{ rows [][]string }

// NumberRowFor reads the row of each layout in an xkb layout list; variant
// aligns with it by position.
func NumberRowFor(layout, variant string) NumberRow {
	variants := strings.Split(variant, ",")
	var out NumberRow
	for i, name := range strings.Split(layout, ",") {
		name = strings.TrimSpace(name)
		if i < len(variants) && strings.TrimSpace(variants[i]) != "" {
			name += ":" + strings.TrimSpace(variants[i])
		}
		var row []string
		for _, line := range strings.Split(numberRows, "\n") {
			keys, layouts, _ := strings.Cut(line, " < ")
			if slices.Contains(strings.Fields(layouts), name) {
				row = strings.Fields(keys)
				break
			}
		}
		out.rows = append(out.rows, row)
	}
	return out
}

func swapDigit(row []string, chord string) string {
	key := chord[strings.LastIndex(chord, " ")+1:]
	at := strings.Index("1234567890", key)
	if len(key) != 1 || at < 0 || len(row) == 0 || row[at] == "." {
		return ""
	}
	return strings.TrimSuffix(chord, key) + row[at]
}

// Aliases are the chords that press the same digit key on each layout in use,
// the main one first. A symbol the main row gives to another digit stays there.
func (r NumberRow) Aliases(chord string) []string {
	var out []string
	for i, row := range r.rows {
		c := swapDigit(row, chord)
		if c != "" && !slices.Contains(out, c) && (i == 0 || !slices.Contains(r.rows[0], c[strings.LastIndex(c, " ")+1:])) {
			out = append(out, c)
		}
	}
	return out
}

// Main is chord as the main layout sends it, for a compositor that resolves
// every shortcut against that one.
func (r NumberRow) Main(chord string) string {
	if c := swapDigit(r.rows[0], chord); c != "" {
		return c
	}
	return chord
}

// Shipped is where a shipped default sits on the main layout. Only minus can
// share a key with a digit, as 6 does on AZERTY; it yields to the workspace and
// moves to the key right of 0, where it is on a US keyboard.
func (r NumberRow) Shipped(chord string) string {
	if chord == "SUPER + minus" && len(r.rows[0]) > 10 {
		return strings.TrimSuffix(chord, "minus") + r.rows[0][10]
	}
	return chord
}
