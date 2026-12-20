package main

import (
	"bytes"
	"errors"
	"image"
	"image/png"
)

// Two visible planes of still artwork. Studio crops both to their possible
// camera travel before exporting. The hidden photo and model inputs stay local.
type sceneParallax struct {
	Back  float64 `json:"back"`
	Front float64 `json:"front"`
	Blend string  `json:"blend"`
	Plate string  `json:"plate,omitempty"`
}

func (p sceneParallax) validate(s studioScene) error {
	if s.LoopMS != 0 || s.Builtin != "" || !sceneRange(p.Back, 0, 1) || !sceneRange(p.Front, 0, 1) || p.Back == p.Front {
		return errors.New("parallax needs two still planes at different depths")
	}
	if (p.Blend != "normal" && p.Blend != "add" && p.Blend != "screen") || (s.Preset == "print" && designColor(&p.Plate) != nil) || (s.Preset != "print" && p.Plate != "") {
		return errors.New("invalid parallax blend or backdrop")
	}
	return nil
}

// Two 63:88 tiles, no video decoder or third-party scene data. At the
// smallest size even a full palette and uncompressible indices fit 224 KiB.
var depthSheets = []image.Point{{1260, 880}, {1008, 704}, {756, 528}, {504, 352}}

func publicDepthPair(path string) ([]byte, error) {
	raw, err := readPictureFile(path)
	if err != nil {
		return nil, err
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || !sceneCaptureSize(cfg.Width, cfg.Height, depthSheets[0]) {
		return nil, errors.New("invalid parallax capture")
	}
	img, err := decodePicture(raw)
	if err != nil {
		return nil, err
	}
	source := studioNRGBA(img)
	for _, size := range depthSheets {
		sheet := studioScale(source, size.X, size.Y)
		data, err := pngBytes(sheet)
		if err != nil || len(data) <= maxSceneArtBytes {
			return data, err
		}
		data, err = pngBytes(scenePalette(sheet))
		if err != nil || len(data) <= maxSceneArtBytes {
			return data, err
		}
	}
	return nil, errScenePrint
}
