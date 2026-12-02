package main

// Battlefield emblems are lists of EA's own shapes, which Ryoku cannot ship. Each shape name
// maps to the closest item in the studio's library: plain geometry the library draws the same
// way is exact, everything else is a stand-in the reader can swap. The names are the ones
// emblems shared on emblemsbf.com actually use (testdata/studiopaste/emblemsbf-assets.json).

import "strings"

// studioBFShape is one Battlefield shape's Ryoku twin. Box is where an exact shape sits in its
// 100 unit viewBox, so the layer can be sized for the shape to fill the emblem object's box.
type studioBFShape struct {
	ID    string
	Text  string
	Exact bool
	Box   [4]float64
}

var (
	studioBFCircle   = studioBFShape{ID: "shape/circle", Exact: true, Box: [4]float64{2, 2, 98, 98}}
	studioBFSquare   = studioBFShape{ID: "shape/square", Exact: true, Box: [4]float64{4, 4, 96, 96}}
	studioBFTriangle = studioBFShape{ID: "shape/triangle", Exact: true, Box: [4]float64{3, 6, 97, 88}}
	studioBFStar     = studioBFShape{ID: "shape/star-5", Exact: true, Box: [4]float64{4.35, 2, 95.65, 88.83}}
	studioBFDiamond  = studioBFShape{ID: "shape/diamond", Exact: true, Box: [4]float64{2, 2, 98, 98}}
	studioBFPentagon = studioBFShape{ID: "shape/pentagon", Exact: true, Box: [4]float64{3.4, 4, 96.6, 92.64}}
	studioBFHexagon  = studioBFShape{ID: "shape/hexagon", Exact: true, Box: [4]float64{8.43, 2, 91.57, 98}}
	studioBFOctagon  = studioBFShape{ID: "shape/octagon", Exact: true, Box: [4]float64{3.81, 3.81, 96.19, 96.19}}
)

func studioBFStandIn(id string) studioBFShape { return studioBFShape{ID: id} }
func studioBFText(text string) studioBFShape  { return studioBFShape{Text: text} }

var studioBFShapes = map[string]studioBFShape{
	"Circle":                 studioBFCircle,
	"Square":                 studioBFSquare,
	"Line":                   studioBFSquare,
	"Stroke":                 studioBFSquare,
	"Triangle":               studioBFTriangle,
	"Star":                   studioBFStar,
	"Romb":                   studioBFDiamond,
	"Rhomb":                  studioBFDiamond,
	"Diamond":                studioBFDiamond,
	"Pentagon":               studioBFPentagon,
	"Hexagon":                studioBFHexagon,
	"Octagon":                studioBFOctagon,
	"HalfCircle":             studioBFStandIn("shape/half-ring"),
	"StrokeBent":             studioBFStandIn("shape/half-ring"),
	"RightTriangle":          studioBFStandIn("shape/triangle-right"),
	"Star2":                  studioBFStandIn("shape/star-4"),
	"Star3":                  studioBFStandIn("shape/star-6"),
	"Star4":                  studioBFStandIn("shape/star-8"),
	"Soviet":                 studioBFStandIn("shape/star-5"),
	"Wingpart":               studioBFStandIn("game/feather"),
	"Tailfeathers":           studioBFStandIn("game/feather"),
	"Wing1":                  studioBFStandIn("shape/wing"),
	"Wing2":                  studioBFStandIn("shape/wing"),
	"Wing3":                  studioBFStandIn("shape/wing"),
	"Wing4":                  studioBFStandIn("shape/wing"),
	"Eye":                    studioBFStandIn("tabler/eye-filled"),
	"Eye2":                   studioBFStandIn("tabler/eye-filled"),
	"Dogtag":                 studioBFStandIn("tabler/square-rounded-filled"),
	"Shield":                 studioBFStandIn("shape/shield"),
	"Shield2":                studioBFStandIn("shape/shield"),
	"Shield3":                studioBFStandIn("shape/shield"),
	"Shield4":                studioBFStandIn("shape/shield"),
	"Shield5":                studioBFStandIn("shape/shield"),
	"Shield6":                studioBFStandIn("shape/shield"),
	"Shield7":                studioBFStandIn("shape/shield"),
	"Shield8":                studioBFStandIn("shape/shield"),
	"Sheild9":                studioBFStandIn("shape/shield"),
	"Shield10":               studioBFStandIn("shape/shield"),
	"Heart":                  studioBFStandIn("tabler/heart-filled"),
	"Arrow":                  studioBFStandIn("shape/arrow"),
	"ArrowBent":              studioBFStandIn("tabler/arrow-curve-right"),
	"PlayerMarker":           studioBFStandIn("tabler/triangle-inverted-filled"),
	"Marker":                 studioBFStandIn("tabler/location-filled"),
	"Banner":                 studioBFStandIn("shape/banner"),
	"Flag":                   studioBFStandIn("tabler/flag-filled"),
	"Wreath":                 studioBFStandIn("shape/laurel"),
	"Wreath2":                studioBFStandIn("shape/laurel"),
	"Wreath3":                studioBFStandIn("shape/laurel"),
	"CrescentMoon":           studioBFStandIn("shape/crescent"),
	"MedalPart":              studioBFStandIn("tabler/medal"),
	"MedalPart2":             studioBFStandIn("tabler/medal"),
	"MedalPart3":             studioBFStandIn("tabler/medal"),
	"Medalshape3":            studioBFStandIn("tabler/medal"),
	"MedalFrame":             studioBFStandIn("shape/ring"),
	"MedalRing4":             studioBFStandIn("shape/ring"),
	"Explosion":              studioBFStandIn("game/bright-explosion"),
	"Hooah":                  studioBFStandIn("game/bright-explosion"),
	"Comma":                  studioBFStandIn("game/drop"),
	"Drop":                   studioBFStandIn("tabler/droplet-filled"),
	"Flames":                 studioBFStandIn("shape/flame"),
	"Eagle":                  studioBFStandIn("game/eagle-emblem"),
	"Bolt":                   studioBFStandIn("tabler/bolt-filled"),
	"Lightning":              studioBFStandIn("shape/lightning"),
	"Lightning1":             studioBFStandIn("shape/lightning"),
	"Skull2":                 studioBFStandIn("tabler/skull-filled"),
	"Crown1":                 studioBFStandIn("game/crown"),
	"Crown2":                 studioBFStandIn("game/crown"),
	"Crown3":                 studioBFStandIn("game/crown"),
	"Soundwaves":             studioBFStandIn("tabler/wifi"),
	"Tower":                  studioBFStandIn("tabler/building-castle-filled"),
	"Bullets":                studioBFStandIn("shape/slash-bars"),
	"Wheel2":                 studioBFStandIn("shape/concentric-rings"),
	"Gear":                   studioBFStandIn("shape/burst-12"),
	"Sword":                  studioBFStandIn("tabler/sword"),
	"WeaponKnife":            studioBFStandIn("game/plain-dagger"),
	"Clubs":                  studioBFStandIn("tabler/clubs-filled"),
	"SnakeSticks":            studioBFStandIn("game/snake"),
	"SnakeStickWings":        studioBFStandIn("game/snake"),
	"Time":                   studioBFStandIn("tabler/hourglass-filled"),
	"Lion":                   studioBFStandIn("game/lion"),
	"Spider":                 studioBFStandIn("tabler/spider-filled"),
	"FleurDeLis":             studioBFStandIn("shape/star-4"),
	"Forbidden":              studioBFStandIn("shape/ring"),
	"OpenPill":               studioBFStandIn("game/pill-drop"),
	"Bouy":                   studioBFStandIn("tabler/anchor"),
	"holiday_Christmas_tree": studioBFStandIn("tabler/tree"),
	"Number0":                studioBFText("0"),
	"Number1":                studioBFText("1"),
	"Number2":                studioBFText("2"),
	"Number3":                studioBFText("3"),
	"Number4":                studioBFText("4"),
	"Number5":                studioBFText("5"),
	"Number6":                studioBFText("6"),
	"Number7":                studioBFText("7"),
	"Number8":                studioBFText("8"),
	"Number9":                studioBFText("9"),
	"Questionmark":           studioBFText("?"),
	"Percent":                studioBFText("%"),
	"free_bling_dollar":      studioBFText("$"),
}

// studioBFFamilies catch the names the table doesn't list by how they start; EA numbers
// variants of one shape (Shield11, Emblem131), so a new number lands in its family
var studioBFFamilies = []struct {
	Prefix string
	Shape  studioBFShape
}{
	{"circle", studioBFStandIn("shape/circle")},
	{"square", studioBFStandIn("shape/square")},
	{"triangle", studioBFStandIn("shape/triangle")},
	{"star", studioBFStandIn("shape/star-5")},
	{"shield", studioBFStandIn("shape/shield")},
	{"sheild", studioBFStandIn("shape/shield")},
	{"wing", studioBFStandIn("shape/wing")},
	{"skull", studioBFStandIn("tabler/skull-filled")},
	{"eye", studioBFStandIn("tabler/eye-filled")},
	{"stroke", studioBFStandIn("shape/bar")},
	{"line", studioBFStandIn("shape/bar")},
	{"arrow", studioBFStandIn("shape/arrow")},
	{"flame", studioBFStandIn("shape/flame")},
	{"fire", studioBFStandIn("shape/flame")},
	{"crown", studioBFStandIn("game/crown")},
	{"heart", studioBFStandIn("tabler/heart-filled")},
	{"wreath", studioBFStandIn("shape/laurel")},
	{"medal", studioBFStandIn("tabler/medal")},
	{"lightning", studioBFStandIn("shape/lightning")},
	{"bolt", studioBFStandIn("tabler/bolt-filled")},
	{"crescent", studioBFStandIn("shape/crescent")},
	{"moon", studioBFStandIn("shape/crescent")},
	{"banner", studioBFStandIn("shape/banner")},
	{"flag", studioBFStandIn("tabler/flag-filled")},
	{"ring", studioBFStandIn("shape/ring")},
	{"hexagon", studioBFStandIn("shape/hexagon")},
	{"pentagon", studioBFStandIn("shape/pentagon")},
	{"romb", studioBFStandIn("shape/diamond")},
	{"diamond", studioBFStandIn("shape/diamond")},
	{"cross", studioBFStandIn("shape/cross")},
	{"plus", studioBFStandIn("shape/plus")},
	{"chevron", studioBFStandIn("shape/chevron")},
	{"explosion", studioBFStandIn("game/bright-explosion")},
	{"eagle", studioBFStandIn("game/eagle-emblem")},
	{"sword", studioBFStandIn("tabler/sword")},
	{"knife", studioBFStandIn("game/plain-dagger")},
	{"weapon", studioBFStandIn("tabler/sword")},
	{"kit", studioBFStandIn("shape/chevrons")},
	{"dogtag", studioBFStandIn("tabler/square-rounded-filled")},
	{"drop", studioBFStandIn("tabler/droplet-filled")},
	{"snake", studioBFStandIn("game/snake")},
	{"dino", studioBFStandIn("game/dinosaur-bones")},
	{"air", studioBFStandIn("game/plane-wing")},
	{"water", studioBFStandIn("game/big-wave")},
	{"holiday_", studioBFStandIn("shape/square")},
	{"free_", studioBFStandIn("shape/circle")},
	{"emblem", studioBFStandIn("shape/circle")},
}

// studioBFLookup names a Battlefield shape's Ryoku twin; known says whether the table or a
// family placed it rather than the last-resort circle
func studioBFLookup(asset string) (shape studioBFShape, known bool) {
	if s, ok := studioBFShapes[asset]; ok {
		return s, true
	}
	lower := strings.ToLower(asset)
	for _, f := range studioBFFamilies {
		if strings.HasPrefix(lower, f.Prefix) {
			return f.Shape, true
		}
	}
	return studioBFStandIn("shape/circle"), false
}
