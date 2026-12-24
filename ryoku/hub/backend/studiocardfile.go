package main

// ryoku-hub studio card-file <project> <out.ryocard>: a Studio project as a card folder, made into
// a sealed card file by the same path as `cardfile make`. A project's own QML face goes in as the
// author wrote it. Layers, scenes and pictures go in through what studio already bakes, under a
// small Card.qml this file writes.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// studioCardFileBake is replaced in tests; it bakes the planes the way `studio pack` does.
var studioCardFileBake = func(id string) (studioBakeResult, error) { return studioPack(id) }

const studioQSB = "/usr/lib/qt6/bin/qsb"

// studioQSBPath is replaced in tests.
var studioQSBPath = studioQSB

// studioCardQML is the card of a project that has no face of its own. Its text is part of every
// card file sent before designs travelled along, so a receiver still knows those by it: never edit it.
// It holds no file or network names, so the receiver's word scan has nothing to flag.
const studioCardQML = `import QtQuick

// Made by Card Studio from the baked planes of the project.
Item {
    id: root
    property real time: 0
    property real loop: 2
    property bool playing: false
    property var colors: ({})
    property var planes: ({})
    property var card: ({})
    width: 630
    height: 880

    Rectangle {
        anchors.fill: parent
        color: root.colors.plate || "#14110f"
    }
    component Plane: ShaderEffectSource {
        property string plane
        sourceItem: root.planes[plane] || null
        visible: sourceItem !== null
    }
    Plane { plane: "background"; width: 630; height: 880 }
    Repeater {
        model: ["art0", "art1", "art2", "art3"]
        Plane { required property string modelData; plane: modelData; x: 35; y: 112; width: 560; height: 390 }
    }
    Plane { plane: "frame"; width: 630; height: 880 }
    Text {
        x: 40
        y: 530
        width: 550
        elide: Text.ElideRight
        textFormat: Text.PlainText
        text: root.card.name || ""
        color: root.colors.ink || "#f5efe6"
        font.pixelSize: 44
        font.bold: true
    }
    Text {
        x: 40
        y: 600
        width: 550
        elide: Text.ElideRight
        textFormat: Text.PlainText
        text: root.card.tagline || ""
        color: root.colors.accent || "#ff7a1a"
        font.pixelSize: 24
    }
    Text {
        x: 40
        y: 640
        width: 550
        elide: Text.ElideRight
        textFormat: Text.PlainText
        text: root.card.epithet || ""
        color: root.colors.ink || "#f5efe6"
        opacity: 0.7
        font.pixelSize: 20
    }
}
`

// studioCardBareQML is the same card without the three lines of words. A full-art design and a
// video show none, so none are written across the artwork.
var studioCardBareQML = studioCardQML[:strings.Index(studioCardQML, "    Text {\n")] + "}\n"

func studioCardFile(id, outPath string, out io.Writer) error {
	p, dir, err := studioLoad(id)
	if err != nil {
		return err
	}
	video, clip, err := readStudioVideo(filepath.Join(dir, "video"))
	if err != nil {
		return err
	}
	stage, err := os.MkdirTemp("", "ryoku-cardfile-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	planes, posterMS := filepath.Join(stage, "planes"), 0
	if video != nil {
		posterMS = video.PosterMS
		err = studioCardCover(video.Poster, planes)
	} else {
		err = studioCardBaked(id, planes)
	}
	if err != nil {
		return err
	}
	face := studioCardQML
	if video != nil || p.Card.Sticker.Enabled {
		face = studioCardBareQML
	}
	if p.Face != "" && video == nil {
		if err = studioCardFace(dir, stage, p.Face); err != nil {
			return err
		}
	} else if err = os.WriteFile(filepath.Join(stage, "Card.qml"), []byte(face), 0600); err != nil {
		return err
	}
	if err = studioCardDesign(p, dir, stage, clip, posterMS); err != nil {
		return err
	}
	data := cardStudioData{Loop: p.Loop, Tagline: p.Card.Words.Tagline, Epithet: p.Card.Words.Epithet}
	data.Palette.Ink, data.Palette.Accent, data.Palette.Plate, data.Palette.Rim = p.Card.Palette.Ink, p.Card.Palette.Accent, p.Card.Palette.Plate, p.Card.Palette.Rim
	raw, _ := json.Marshal(data)
	if err = os.WriteFile(filepath.Join(stage, "studio.json"), raw, 0600); err != nil {
		return err
	}
	if music, e := readBoundedFile(filepath.Join(dir, "music.opus"), maxMusicBytes); e == nil && video == nil {
		if err = os.WriteFile(filepath.Join(stage, "music.opus"), music, 0600); err != nil {
			return err
		}
	}
	if b, e := badgeActive(); e == nil {
		if err = os.WriteFile(filepath.Join(stage, "badge.txt"), []byte(b.Code), 0600); err != nil {
			return err
		}
	}
	return cardfileMakeNamed(stage, p.Name, outPath, out)
}

func studioCardBaked(id, planes string) error {
	res, err := studioCardFileBake(id)
	if err != nil {
		return err
	}
	if !res.OK {
		msg := res.Error
		switch msg {
		case "":
			msg = "the design could not be baked"
		case "busy":
			msg = "Card Studio is baking this design already; try again in a moment"
		case "changed":
			msg = "the design changed while it was baked; try again"
		}
		return errors.New(msg)
	}
	return studioCardPlanes(res.Pack, planes)
}

// studioCardPlanes copies the baked plane pictures. The pack's design.json and glow mask stay behind.
func studioCardPlanes(pack, to string) error {
	if err := os.Mkdir(to, 0700); err != nil {
		return err
	}
	files, err := os.ReadDir(pack)
	if err != nil {
		return err
	}
	for _, f := range files {
		m := cardboxPlaneFile.FindStringSubmatch(f.Name())
		if m == nil || !cardboxPlaneNames[m[1]] || !f.Type().IsRegular() {
			continue
		}
		raw, e := readBoundedFile(filepath.Join(pack, f.Name()), 32<<20)
		if e != nil {
			return e
		}
		if e = os.WriteFile(filepath.Join(to, f.Name()), raw, 0600); e != nil {
			return e
		}
	}
	return nil
}

// studioCardFace puts the project's QML in as written: the face becomes Card.qml, the other
// files keep their names beside it. Shaders (.frag and .vert) are compiled with qsb.
func studioCardFace(dir, stage, face string) error {
	files, err := os.ReadDir(filepath.Join(dir, "qml"))
	if err != nil {
		return err
	}
	for _, f := range files {
		name := f.Name()
		if !f.Type().IsRegular() {
			continue
		}
		path := filepath.Join(dir, "qml", name)
		switch ext := strings.ToLower(filepath.Ext(name)); {
		case ext == ".frag" || ext == ".vert":
			if err = studioCompileShader(path, filepath.Join(stage, name+".qsb")); err != nil {
				return err
			}
		case cardfileAllowedExt[ext]:
			raw, e := readBoundedFile(path, studioQMLLimit)
			if e != nil {
				return e
			}
			if err = os.WriteFile(filepath.Join(stage, name), raw, 0600); err != nil {
				return err
			}
		}
	}
	raw, err := readBoundedFile(filepath.Join(dir, "qml", face), studioQMLLimit)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(stage, "Card.qml"), raw, 0600)
}

func studioCompileShader(src, to string) error {
	if _, err := os.Stat(studioQSBPath); err != nil {
		return fmt.Errorf("the card has shader files, and Qt's shader compiler is not at %s. Install qt6-shadertools, then try again", studioQSBPath)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, studioQSBPath, "--glsl", "100 es,120,150", "--hlsl", "50", "--msl", "12", "-o", to, src)
	var msg bytes.Buffer
	cmd.Stderr, cmd.Stdout = &msg, &msg
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("the shader %s did not compile: %s", filepath.Base(src), cardfileOneLine(msg.String()))
	}
	return nil
}
