package main

// A card submission is checked here against the card inspector's own input policy
// (release/team-badges/inspector/policy.py, inspect_pack) on the exact bytes that
// will be uploaded, so a pack the inspector would refuse is refused before it leaves
// this computer, with the inspector's reason in plain words. Every check reads
// structure only; pixels are still decoded in the media sandbox, never here.

import "strings"

// The inspector's limits for hosted submissions. Worn and offline pictures keep
// their own, looser limits (wornMovingSeconds, mediaFrameLimit, mediaPixelLimit).
const (
	submissionArchiveLimit = 8 << 20    // archive(): wire budget
	submissionEntryCount   = 24         // archive(): ZIP count
	submissionEntryLimit   = 24 << 20   // archive(): per-file and total unpacked bytes
	submissionRatioLimit   = 50         // archive(): unpacked/compressed ratio
	submissionJSONLimit    = 64 << 10   // inspect_pack(): design.json budget
	submissionCanvasLimit  = 2048       // image_info(): width and height
	submissionFrameLimit   = 96         // image_info(): frames per picture
	submissionMovingMillis = 20_000     // image_info(): animation duration
	submissionPixelLimit   = 64_000_000 // inspect_pack(): every frame of every picture
	submissionStoredLimit  = 8 << 20    // pack(): the lossless archive the inspector keeps
)

// submissionFinding names one refused rule. Reason is policy.py's own reason (or
// the Go name for a failure Python reports as a parser exception), kept so the
// shared-vector test can prove both sides refuse for the same rule.
type submissionFinding struct {
	File   string
	Field  string
	Reason string
	Rule   string
}

type submissionFindings []submissionFinding

func (f submissionFindings) Error() string {
	var b strings.Builder
	b.WriteString("The card inspector would refuse this submission, so it was not sent:")
	for _, x := range f {
		b.WriteString("\n• ")
		if x.File == "" {
			b.WriteString("the archive")
		} else {
			b.WriteString(x.File)
		}
		if x.Field != "" {
			b.WriteString(" (" + x.Field + ")")
		}
		b.WriteString(": " + x.Rule)
	}
	return b.String()
}

func submissionFail(file, field, reason string) submissionFinding {
	return submissionFinding{File: file, Field: field, Reason: reason, Rule: submissionRules[reason]}
}

// submissionPrecheck returns nil, or every finding the inspector's input policy
// would raise for this upload.
func submissionPrecheck(kind string, raw []byte) error {
	if findings := submissionInspect(kind, raw); len(findings) > 0 {
		return findings
	}
	return nil
}

// submissionStoredPrecheck weighs the lossless archive the inspector would keep for a design,
// from this computer's own canonical pack. It can't be exact: the inspector stores a still as PNG,
// about one and a half times our lossless WebP, and an animation as lossless WebP frames close to
// ours. Each factor leans high, so a pack the inspector would refuse for size is refused here.
func submissionStoredPrecheck(canonical designPack) error {
	var stored float64
	for _, name := range canonical.names {
		data := canonical.files[name]
		factor := 1.05
		if strings.HasSuffix(name, ".webp") && !submissionAnimatedWebP(data) {
			factor = 1.6
		}
		stored += float64(len(data))*factor + 128 // each file's ZIP headers
	}
	if stored > submissionStoredLimit {
		return submissionFindings{submissionFail("", "", "canonical archive budget")}
	}
	return nil
}

func submissionAnimatedWebP(data []byte) bool {
	return len(data) > 20 && string(data[12:16]) == "VP8X" && data[20]&0x02 != 0
}

// submissionInspect follows inspect_pack(): archive, then every picture, then the
// pack budgets and design.json. Unlike the inspector it keeps going past a bad
// picture so one attempt shows everything to fix; a bad archive stops it, as no
// entry inside one can be trusted.
func submissionInspect(kind string, raw []byte) submissionFindings {
	if kind != "design" && kind != "hero" {
		return submissionFindings{submissionFail("", "", "submission kind")}
	}
	files, names, bad := submissionArchive(raw)
	if bad != nil {
		return submissionFindings{*bad}
	}
	var findings submissionFindings
	infos := map[string]submissionImage{}
	var pixels int64
	pictures := 0
	for _, name := range names {
		if name == "design.json" {
			continue
		}
		pictures++
		info, reason := submissionImageInfo(files[name], name)
		if reason != "" {
			findings = append(findings, submissionFail(name, "", reason))
			continue
		}
		infos[name] = info
		pixels += info.pixels
	}
	if pixels > submissionPixelLimit {
		findings = append(findings, submissionFail("", "", "total decoded pixel budget"))
	}
	spec, hasSpec := files["design.json"]
	if kind == "hero" {
		if hasSpec || pictures != 1 {
			findings = append(findings, submissionFail("", "", "hero requires exactly one image"))
		}
		return findings
	}
	if !hasSpec || len(spec) > submissionJSONLimit {
		return append(findings, submissionFail("design.json", "", "design JSON missing/budget"))
	}
	return append(findings, submissionSpec(spec, names, infos)...)
}

// Plain words for every reason above, keyed by policy.py's reason text.
var submissionRules = map[string]string{
	"submission kind": "a submission is either a design pack or a hero picture",

	"archive wire budget":         "the archive must be between 1 byte and 8 MB",
	"ZIP prefix/comment/trailer":  "the archive must start with a file and end with its file list, with no comment or bytes after it",
	"ZIP structure":               "the archive's file list is damaged",
	"ZIP count/comment":           "the archive must hold 1 to 24 files and no comment",
	"ZIP central layout":          "the archive's file list must sit right before its end and count every file once",
	"ZIP hidden entry/gap":        "there are hidden bytes or a gap before this file",
	"ZIP local header":            "this file's header is cut short",
	"ZIP local/central mismatch":  "this file's header disagrees with the archive's file list",
	"ZIP extra field":             "this file carries extra ZIP fields; pack it with Ryoku or a plain ZIP tool without extra attributes",
	"ZIP overlapping data":        "this file's data runs into the archive's file list",
	"ZIP descriptor":              "this file's trailing size record disagrees with the archive's file list",
	"ZIP local size/CRC mismatch": "this file's size or checksum disagrees with the archive's file list",
	"ZIP hidden local data":       "there are hidden bytes after the last file",
	"ZIP name/duplicate":          "names must be design.json or up to 32 lowercase letters, digits, - or _ ending in .png, .jpg, .jpeg, .webp or .gif, each used once",
	"ZIP nonregular file":         "only plain files are allowed, not folders or links",
	"ZIP feature":                 "files must be stored or deflated, unencrypted and without comments",
	"ZIP ratio/entry budget":      "each file must be between 1 byte and 24 MB and compress no more than 50 to 1",
	"ZIP decompressed budget":     "all files together must unpack to no more than 24 MB",
	"ZIP length":                  "this file does not unpack to its stated size",
	"ZIP data":                    "this file's compressed data or checksum is damaged",

	"unsupported image magic":   "this is not a PNG, JPEG, GIF or WebP picture",
	"PNG type":                  "a PNG must be named .png and start with its image header",
	"PNG chunk":                 "the PNG is cut short",
	"PNG bounds":                "the PNG is cut short",
	"PNG CRC":                   "the PNG has a damaged checksum",
	"APNG unsupported":          "animated PNG is not accepted; use an animated GIF or WebP",
	"PNG trailer":               "the PNG has bytes after its end",
	"PNG missing end":           "the PNG has no end",
	"GIF type":                  "a GIF must be named .gif",
	"GIF truncated block":       "the GIF is cut short",
	"GIF block bounds":          "the GIF is cut short",
	"GIF missing trailer":       "the GIF has no end",
	"GIF trailer":               "the GIF has bytes after its end",
	"GIF extension":             "the GIF is cut short",
	"GIF control":               "a GIF frame timing block is damaged",
	"GIF frame":                 "the GIF is cut short",
	"GIF frame bounds":          "a GIF frame reaches outside the picture",
	"GIF code size":             "the GIF is cut short",
	"GIF block type":            "the GIF holds a block of an unknown kind",
	"WebP type/length":          "a WebP must be named .webp and its length must match its header",
	"WebP chunk":                "the WebP is cut short",
	"WebP chunk bounds":         "the WebP is cut short",
	"WebP VP8X":                 "the WebP's extended header is damaged",
	"WebP VP8":                  "the WebP's picture header is damaged",
	"WebP VP8L":                 "the WebP's lossless picture header is damaged",
	"WebP frame":                "a WebP frame is damaged or comes before the picture size",
	"WebP frame bounds":         "a WebP frame reaches outside the picture",
	"WebP padding":              "the WebP has bytes after its end",
	"JPEG type/trailer":         "a JPEG must be named .jpg or .jpeg and end with its end marker",
	"JPEG marker":               "the JPEG is damaged",
	"JPEG segment":              "the JPEG is cut short",
	"JPEG segment bounds":       "the JPEG is cut short",
	"JPEG SOF":                  "the JPEG's size header is damaged",
	"frame budget":              "an animation can have at most 96 frames",
	"image/frame budget":        "a picture must be 1 to 2048 pixels wide and high, with 1 to 96 frames",
	"animation duration budget": "an animation can play for at most 20 seconds",
	"finite GIF loop cannot be represented losslessly": "a GIF can repeat forever or up to 65534 times, not 65535",

	"total decoded pixel budget":      "all pictures together, counting every frame, must stay within 64 million pixels",
	"hero requires exactly one image": "a hero submission holds exactly one picture and no design.json",
	"design JSON missing/budget":      "a design needs a design.json of at most 64 KB",
	"canonical archive budget":        "after inspection a design is kept lossless and must fit in 8 MB, where a still picture weighs about one and a half times its lossless WebP: use fewer frames or smaller moving layers, or flatten what Ryoku's plates cover",

	"invalid JSON":                 "design.json must be valid UTF-8 JSON",
	"duplicate JSON key":           "design.json repeats a key",
	"unexpected or missing fields": "design.json has an unknown or missing field",
	"design version":               "version must be the whole number 1",
	"design color":                 "colours must be written #RRGGBB",
	"design contrast":              "ink and plate colours need a contrast of at least 4.5 to 1",
	"missing image":                "it names a picture that is not in the pack",
	"emblem shape":                 "the emblem must be near-square and 256 to 1024 pixels",
	"frame shape":                  "the frame must be at least 630 by 880 pixels in a 630:880 shape",
	"glow shape":                   "the glow must have a 560:390 shape",
	"art count":                    "a card needs 1 to 4 art layers",
	"design unit number":           "depth, strength and speed must be numbers from 0 to 1",
	"blend":                        "art blend must be normal, screen or add",
	"effect count":                 "a card can have at most 6 effects",
	"effect id":                    "effects must be foil, sweep, diamond, hexgrid, circuit, scan, glitch, embers or aurora, each used once",
}
