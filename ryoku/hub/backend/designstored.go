package main

import (
	"errors"
	"strings"
)

// designStoredLimit is the most a design pack may weigh stored losslessly.
const designStoredLimit = 8 << 20

// designStoredPrecheck weighs a design pack's lossless archive from this computer's own
// canonical pack. It can't be exact: a still is kept as PNG, about one and a half times our
// lossless WebP, and an animation as lossless WebP frames close to ours. Each factor leans high,
// so a pack that would not fit is refused here.
func designStoredPrecheck(canonical designPack) error {
	var stored float64
	for _, name := range canonical.names {
		data := canonical.files[name]
		factor := 1.05
		if strings.HasSuffix(name, ".webp") && !designAnimatedWebP(data) {
			factor = 1.6
		}
		stored += float64(len(data))*factor + 128 // each file's ZIP headers
	}
	if stored > designStoredLimit {
		return errors.New("the pack must fit in 8 MB once stored lossless")
	}
	return nil
}

func designAnimatedWebP(data []byte) bool {
	return len(data) > 20 && string(data[12:16]) == "VP8X" && data[20]&0x02 != 0
}
