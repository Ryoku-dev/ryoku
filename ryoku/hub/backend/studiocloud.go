package main

import (
	"encoding/base64"
	"errors"
	"math"
	"path/filepath"
	"strconv"
	"strings"
)

// The only portable representation is exactly six unsigned bytes per point:
// centered, uniformly scaled XYZ followed by sRGB. No paths or PLY metadata.
const studioCloudLimit = 4096

func validateSceneCloud(data string) error {
	if data == "" {
		return nil
	}
	if len(data)%8 == 0 && len(data) <= studioCloudLimit*8 {
		bytes, err := base64.StdEncoding.Strict().DecodeString(data)
		if err == nil && len(bytes) == len(data)/8*6 {
			return nil
		}
	}
	return errors.New("use 1 to 4096 XYZRGB points")
}

func studioCloud(id, path string, patch bool) (any, error) {
	if !strings.EqualFold(filepath.Ext(path), ".ply") {
		return nil, errors.New("choose an ASCII .ply point cloud")
	}
	raw, err := readBoundedFile(path, 1<<20)
	if err != nil {
		return nil, err
	}
	data, err := studioPLY(raw)
	if err != nil {
		return nil, err
	}
	fields := map[string]any{"scene": map[string]string{"preset": "cloud", "cloud": data}}
	_, err = studioEditProject(id, patch, func(doc map[string]any, _ string) error {
		card := doc["card"].(map[string]any)
		scene := card["scene"].(map[string]any)
		scene["preset"], scene["cloud"] = "cloud", data
		sticker := card["sticker"].(map[string]any)
		if sticker["enabled"] != true {
			sticker["enabled"], sticker["back"] = true, true
			fields["sticker"] = map[string]bool{"enabled": true, "back": true}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if patch {
		return map[string]any{"points": len(data) / 8, "card": fields, "layers": []studioLayer{}, "hide": "", "assets": map[string]studioAsset{}}, nil
	}
	return map[string]int{"points": len(data) / 8}, nil
}

func studioPLY(raw []byte) (string, error) {
	malformed := errors.New("expected ASCII PLY 1.0 with float XYZ and optional uchar RGB")
	for _, c := range raw {
		if c > 126 || c < 32 && c != '\n' && c != '\r' && c != '\t' {
			return "", malformed
		}
	}
	var points [][3]float64
	var data []byte
	var fields []string
	seen := map[string]bool{}
	var lo, hi [3]float64
	n, lines, rows := 0, 0, 0
	header := true
	for line := range strings.SplitSeq(string(raw), "\n") {
		lines++
		if len(line) > 512 || header && lines > 64 {
			return "", malformed
		}
		line = strings.TrimSpace(line)
		if lines <= 2 {
			if lines == 1 && line != "ply" || lines == 2 && line != "format ascii 1.0" {
				return "", malformed
			}
			continue
		}
		cols := strings.Fields(line)
		if len(cols) == 0 {
			continue
		}
		if header {
			switch cols[0] {
			case "comment", "obj_info":
				continue
			case "element":
				if len(cols) != 3 || cols[1] != "vertex" || n != 0 {
					return "", errors.New("import vertices only, without faces or other elements")
				}
				count, err := strconv.Atoi(cols[2])
				if err != nil || count < 1 || count > studioCloudLimit {
					return "", errors.New("choose a PLY with 1 to 4096 vertices")
				}
				n = count
			case "property":
				if n == 0 || len(cols) != 3 || seen[cols[2]] {
					return "", malformed
				}
				name := cols[2]
				switch name {
				case "x", "y", "z", "nx", "ny", "nz":
					if cols[1] != "float" && cols[1] != "double" && cols[1] != "float32" && cols[1] != "float64" {
						return "", malformed
					}
				case "red", "green", "blue", "alpha":
					if cols[1] != "uchar" && cols[1] != "uint8" {
						return "", malformed
					}
				default:
					return "", malformed
				}
				seen[name] = true
				fields = append(fields, name)
			case "end_header":
				if len(cols) != 1 || !seen["x"] || !seen["y"] || !seen["z"] || seen["red"] != seen["blue"] || seen["red"] != seen["green"] {
					return "", malformed
				}
				header = false
				points = make([][3]float64, n)
				data = make([]byte, n*6)
			default:
				return "", malformed
			}
			continue
		}
		if rows >= n || len(cols) != len(fields) {
			return "", malformed
		}
		point := data[rows*6 : rows*6+6]
		if !seen["red"] {
			point[3], point[4], point[5] = 112, 207, 255
		}
		for i, field := range fields {
			switch field {
			case "red", "green", "blue", "alpha":
				c, err := strconv.ParseUint(cols[i], 10, 8)
				if err != nil {
					return "", malformed
				}
				switch field {
				case "red":
					point[3] = byte(c)
				case "green":
					point[4] = byte(c)
				case "blue":
					point[5] = byte(c)
				}
			default:
				v, err := strconv.ParseFloat(cols[i], 64)
				if err != nil || !sceneRange(v, -1e9, 1e9) {
					return "", malformed
				}
				if len(field) == 1 {
					axis := field[0] - 'x'
					points[rows][axis] = v
					if rows == 0 || v < lo[axis] {
						lo[axis] = v
					}
					if rows == 0 || v > hi[axis] {
						hi[axis] = v
					}
				}
			}
		}
		rows++
	}
	if header || rows != n {
		return "", malformed
	}
	span := max(hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2], 1e-15)
	for i, point := range points {
		for j, value := range point {
			offset := (value - lo[j]) - (hi[j]-lo[j])*.5
			data[6*i+j] = byte(math.Round((.5 + offset/span) * 255))
		}
	}
	return base64.StdEncoding.EncodeToString(data), nil
}
