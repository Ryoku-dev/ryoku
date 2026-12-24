package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Rev changes with the picture's content: the file is rewritten in place when a friend's newer
// card replaces it, and Settings would otherwise keep showing the picture it loaded first
type cardHero struct {
	Kind   string `json:"kind"`
	Source string `json:"source"`
	File   string `json:"file"`
	Rev    string `json:"rev,omitempty"`
	// Only independently verified, locally canonicalized approved publications
	// populate these whole-stream playback fields.
	MotionFile string `json:"motionFile,omitempty"`
	MotionSHA  string `json:"motionSha,omitempty"`
}

func pictureRev(picture []byte) string {
	sum := sha256.Sum256(picture)
	return hex.EncodeToString(sum[:6])
}

func validPictureRev(rev string) bool {
	_, err := hex.DecodeString(rev)
	return len(rev) == 12 && err == nil && strings.ToLower(rev) == rev
}

type cardHardware struct {
	Threads  int    `json:"threads"`
	RamGb    int    `json:"ramGb"`
	Refresh  int    `json:"refresh"`
	Width    int    `json:"width"`
	GPUClass int    `json:"gpuClass"`
	IGPU     bool   `json:"igpu"`
	GPU      string `json:"gpu"`
	Distro   string `json:"distro"`
	WM       string `json:"wm"`
}

type binderCard struct {
	// A sealed card file from cardfile accept: its pictures are the box's own, never a picture it holds.
	Sealed      bool     `json:"sealed,omitempty"`
	Poster      string   `json:"poster,omitempty"`
	Loop        string   `json:"loop,omitempty"`
	AuthorKey   string   `json:"authorKey,omitempty"`
	RenderError string   `json:"renderError,omitempty"`
	By          string   `json:"by,omitempty"`      // the maker's name, as they wrote it
	From        string   `json:"from,omitempty"`    // who passed it on, when that is not the maker
	Program     bool     `json:"program,omitempty"` // holds code of the maker's own
	Design      bool     `json:"usable,omitempty"`  // its design came with it, to draw and to use; old saved cards hold another "design"
	Editions    []string `json:"editions,omitempty"`
	// Full artwork from the shared picture, always separate from signed data.
	Scene         *studioScene `json:"scene,omitempty"`
	StickerProof  []byte       `json:"stickerProof,omitempty"`
	SceneSticker  bool         `json:"sceneSticker,omitempty"`
	SceneOriginal bool         `json:"sceneOriginal,omitempty"`
	SceneCreator  string       `json:"sceneCreator,omitempty"`
	SceneSigned   bool         `json:"sceneSigned,omitempty"`
	ScenePin      *badgeView   `json:"scenePin,omitempty"`
	SceneArtRev   string       `json:"sceneArtRev,omitempty"`
	SceneLevels   [][]int      `json:"sceneLevels,omitempty"`
	PrintRev      string       `json:"printRev,omitempty"`
	VideoRev      string       `json:"videoRev,omitempty"`
	MusicRev      string       `json:"musicRev,omitempty"`
	ID            string       `json:"id"`
	Added         time.Time    `json:"added"`
	Name          string       `json:"name"`
	Tagline       string       `json:"tagline"`
	Epithet       string       `json:"epithet"`
	Hero          cardHero     `json:"hero"`
	HW            cardHardware `json:"hw"`
	Levels        [][]int      `json:"levels"`
	Badge         *badgeView   `json:"badge"`
	Verified      bool         `json:"verified"`
	BadgeCheck    string       `json:"badgeCheck"`
}

func cardsDir() string {
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		base = filepath.Join(os.Getenv("HOME"), ".local", "share")
	}
	return filepath.Join(base, "ryoku", "cards")
}

func validCardID(id string) bool {
	if len(id) != 16 || id != strings.ToLower(id) {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

func cardPicture(path string) ([]byte, error) {
	if path != "--clipboard" {
		return readPictureFile(path)
	}
	// A file manager can offer the signed attachment alongside a re-encoded
	// preview. Only accept one local file, never a network URL.
	list, err := readLimitedCommand(exec.Command("wl-paste", "--no-newline", "--type", "text/uri-list"), 64<<10)
	if err == nil {
		if path, ok := clipboardFile(string(list)); ok {
			return readPictureFile(path)
		}
	}
	// Prefer the full GIF over an application's flattened PNG preview.
	for _, kind := range []string{"image/gif", "image/png", "image/jpeg"} {
		raw, err := readLimitedCommand(exec.Command("wl-paste", "--no-newline", "--type", kind), maxPictureBytes)
		if err == nil && len(raw) > 0 {
			return raw, nil
		}
		if errors.Is(err, errPictureTooLarge) {
			return nil, err
		}
	}
	return nil, fmt.Errorf("the clipboard holds no picture: %w", errNoCardCode)
}

// clipboardFile is the one local file a copied text/uri-list names
func clipboardFile(list string) (string, bool) {
	var files []string
	for _, line := range strings.Split(list, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		u, err := url.Parse(line)
		if err != nil || u.Scheme != "file" || (u.Host != "" && u.Host != "localhost") || !filepath.IsAbs(u.Path) {
			return "", false
		}
		files = append(files, filepath.Clean(u.Path))
	}
	if len(files) != 1 {
		return "", false
	}
	return files[0], true
}

// cardPeek is what a picture is before anything is done with it, so a friend's card can go to the
// binder with their name on it instead of becoming a picture of the person's own.
type cardPeek struct {
	Card bool   `json:"card"`
	Name string `json:"name,omitempty"`
	Own  bool   `json:"own,omitempty"`
}

func peekCard(path string) (cardPeek, error) {
	raw, err := readPictureFile(path)
	if err != nil {
		return cardPeek{}, err
	}
	img, err := decodeCardPicture(raw)
	if err != nil {
		return cardPeek{}, nil
	}
	gift, err := readCardImage(raw, img, false)
	if err != nil {
		// a card whose proof was lost on the way still belongs to whoever made it
		if errors.Is(err, errOriginalRequired) || errors.Is(err, errStickerSignature) || errors.Is(err, errMultipleCards) {
			return cardPeek{Card: true}, nil
		}
		return cardPeek{}, nil
	}
	owner, err := ownCardID()
	return cardPeek{Card: true, Name: gift.design.name, Own: err == nil && gift.design.cardID == owner}, nil
}

func addCard(path string) (binderCard, error) {
	return importCard(path, false)
}

func importCard(path string, scan bool) (binderCard, error) {
	return collectCard(path, scan, editionChoice{})
}

func collectCard(path string, scan bool, choice editionChoice) (binderCard, error) {
	var entry binderCard
	raw, err := cardPicture(path)
	if err != nil {
		return entry, err
	}
	img, err := decodeCardPicture(raw)
	if err != nil {
		return entry, errors.Join(errNoCardCode, err)
	}
	gift, err := readCardImage(raw, img, choice.id != "")
	if gift.img == nil {
		return entry, err
	}
	img, d, sticker, scene, art := gift.img, gift.design, gift.sticker, gift.scene, gift.art
	if scan && (errors.Is(err, errNoCardCode) || errors.Is(err, errSmallCardCode)) {
		img, d, err = scanCard(img)
	}
	if err != nil {
		return entry, err
	}
	owner, err := ownCardID()
	if err != nil {
		return entry, err
	}
	if d.cardID == owner {
		return entry, fmt.Errorf("you cannot add your own card to the binder")
	}
	levels, err := encodeLevels(d)
	if err != nil {
		return entry, err
	}
	entry = entryForDesign(d, levels)
	entry.Added = time.Now().UTC().Truncate(time.Second)
	dir, err := filepath.Abs(cardsDir())
	if err != nil {
		return binderCard{}, err
	}
	jsonPath := filepath.Join(dir, entry.ID+".json")
	imagePath := filepath.Join(dir, entry.ID+".png")
	artPath := filepath.Join(dir, entry.ID+".scene.png")
	var previous binderCard
	if old, err := readBoundedFile(jsonPath, 96<<10); err == nil {
		if err := json.Unmarshal(old, &previous); err != nil {
			return binderCard{}, err
		}
		// Keep old Ryoku formats readable, but don't let an unsigned print
		// impersonate a device and displace its authenticated edition.
		if previous.SceneSticker && len(gift.packet) == 0 && choice.id == "" {
			return binderCard{}, errStickerSignature
		}
		entry.Added = previous.Added
	} else if !os.IsNotExist(err) {
		return binderCard{}, err
	}
	// Upgrade an old frame-only collection to its full original in place.
	if choice.id == "" && previous.SceneSticker && entry.ID == previous.ID && bytes.Equal(gift.packet, previous.StickerProof) && len(gift.packet) > 0 {
		if old, ok := previousSticker(imagePath, previous.PrintRev, gift.packet); ok && !old.full {
			previous.PrintRev = ""
		}
	}
	var picture []byte
	switch {
	case sticker:
		print, err := pngBytes(img)
		if err != nil {
			return binderCard{}, err
		}
		picture = gift.media.embed(print)
		if len(picture) > maxPictureBytes {
			return binderCard{}, errPictureTooLarge
		}
		switch gift.media.kind {
		case videoChunk:
			entry.VideoRev = pictureRev(gift.media.body)
		case musicChunk:
			entry.MusicRev = pictureRev(gift.media.body)
		}
		entry.PrintRev = pictureRev(picture)
		entry.Scene = scene
		entry.creditSticker(gift.packet)
		entry.StickerProof = gift.packet
		if len(art) > 0 {
			entry.SceneArtRev = pictureRev(art)
		}
	case d.kind == 1:
		entry.Hero = cardHero{Kind: "gallery", Source: d.gallerySrc + ".png"}
	case d.kind == 2:
		// Only the visible window travels with the card, never the original photo.
		s := float64(img.Bounds().Dx()) / cardW
		r := image.Rect(int(float64(windowRect.Min.X)*s), int(float64(windowRect.Min.Y)*s),
			int(float64(windowRect.Max.X)*s), int(float64(windowRect.Max.Y)*s)).Add(img.Bounds().Min)
		sub, ok := img.(interface {
			SubImage(image.Rectangle) image.Image
		})
		if !ok {
			return binderCard{}, errNoCardCode
		}
		picture, err = pngBytes(sub.SubImage(r))
		if err != nil {
			return binderCard{}, err
		}
		entry.Hero = cardHero{Kind: "custom", File: imagePath, Rev: pictureRev(picture)}
	}
	if choice.id != "" && (entry.ID != choice.id || entry.PrintRev != choice.rev || pictureRev(raw) != choice.rev || previous.ID != entry.ID || !validPictureRev(previous.PrintRev) || choice.discard != "" && previous.PrintRev != choice.discard) {
		return binderCard{}, errors.New("edition does not match this card")
	}
	encoded, err := json.Marshal(entry)
	if err != nil {
		return binderCard{}, err
	}
	if info, e := os.Lstat(artPath); e == nil && (!info.Mode().IsRegular() || info.Size() > maxSceneArtBytes) {
		return binderCard{}, errScenePrint
	} else if e != nil && !os.IsNotExist(e) {
		return binderCard{}, e
	}
	before, err := snapshotFiles(jsonPath, imagePath, artPath)
	if err != nil {
		return binderCard{}, err
	}
	backup, err := retainPrint(&entry, previous, choice)
	if err != nil {
		return binderCard{}, err
	}
	if entry.PrintRev != "" || entry.Hero.Kind == "custom" {
		err = atomicWrite(imagePath, picture, 0o644)
	} else {
		err = os.Remove(imagePath)
		if os.IsNotExist(err) {
			err = nil
		}
	}
	if err == nil {
		if len(art) > 0 {
			err = atomicWrite(artPath, art, 0o644)
		} else {
			err = removeIfPresent(artPath)
		}
	}
	if err == nil {
		err = atomicWrite(jsonPath, encoded, 0o644)
	}
	if err != nil {
		// If restoring the active files fails, retain the recoverable print.
		restoreErr := before.restore()
		if backup != "" && restoreErr == nil {
			err = errors.Join(err, removeIfPresent(backup))
		}
		return binderCard{}, errors.Join(err, restoreErr)
	}
	if entry.PrintRev != "" {
		_ = removeIfPresent(editionPath(entry.ID, entry.PrintRev))
		if choice.discard != "" {
			_ = removeIfPresent(editionPath(entry.ID, choice.discard))
		}
	}
	list, ok := binderBadges()
	result := binderEnrichCard(entry, list, ok)
	result.StickerProof = nil
	return result, nil
}

// Capture the signed name before a newer record can replace the display
// name. Rebuild credit from the verified packet on every Binder read.
func (entry *binderCard) creditSticker(packet []byte) {
	if len(packet) != 0 {
		entry.SceneSticker = true
		entry.SceneOriginal = bytes.HasPrefix(packet, []byte(playableMagic))
		entry.SceneCreator = entry.Name
	}
}

func entryForDesign(d codedDesign, levels [][]int) binderCard {
	return binderCard{
		ID:   hex.EncodeToString(d.cardID[:]),
		Name: d.name, Tagline: d.tagline, Epithet: d.epithet,
		Hero: cardHero{Kind: "default"},
		HW: cardHardware{Threads: d.threads, RamGb: d.ramGb, Refresh: d.refresh, Width: d.width,
			GPUClass: d.gpuClass, IGPU: d.igpu, GPU: d.gpu,
			Distro: []string{"", "Arch Linux", "CachyOS", "Fedora", "Void", "NixOS"}[d.distro],
			WM:     []string{"", "Hyprland", "Niri", ""}[d.wm]},
		Levels:     levels,
		BadgeCheck: "none",
	}
}

// storedCards reads the binder as shared, before the team badge list is applied
func storedCards() ([]binderCard, error) {
	cards := []binderCard{}
	files, err := os.ReadDir(cardsDir())
	if os.IsNotExist(err) {
		return cards, nil
	}
	if err != nil {
		return nil, err
	}
	editions := editionIndex(files)
	// a saved card that can't be trusted is left out on its own: the rest of the binder still opens
	for _, file := range files {
		if !file.Type().IsRegular() || !strings.HasSuffix(file.Name(), ".json") || !validCardID(strings.TrimSuffix(file.Name(), ".json")) {
			continue
		}
		raw, err := readBoundedFile(filepath.Join(cardsDir(), file.Name()), 96<<10)
		if err != nil {
			continue
		}
		var entry binderCard
		if err := json.Unmarshal(raw, &entry); err != nil {
			continue
		}
		d, err := decodeLevels(entry.Levels)
		if err != nil || entry.ID != strings.TrimSuffix(file.Name(), ".json") || entry.ID != hex.EncodeToString(d.cardID[:]) {
			continue
		}
		safe := entryForDesign(d, entry.Levels)
		safe.Added = entry.Added
		if entry.PrintRev == "" && d.kind == 1 {
			safe.Hero = cardHero{Kind: "gallery", Source: d.gallerySrc + ".png"}
		}
		if d.kind == 2 || entry.PrintRev != "" {
			expected, err := filepath.Abs(filepath.Join(cardsDir(), entry.ID+".png"))
			if err != nil || (entry.PrintRev == "" && entry.Hero.File != expected) {
				continue
			}
			info, err := os.Lstat(expected)
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			if entry.PrintRev != "" {
				if !validPictureRev(entry.PrintRev) {
					continue
				}
				safe.PrintRev = entry.PrintRev
				safe.Editions = printRevisions(editions[entry.ID], entry.PrintRev)
				safe.Scene, safe.SceneArtRev = storedScene(entry)
				if safe.Scene != nil {
					safe.creditSticker(entry.StickerProof)
					if safe.SceneOriginal && validPictureRev(entry.VideoRev) {
						safe.VideoRev = entry.VideoRev
					} else if safe.SceneOriginal && validPictureRev(entry.MusicRev) {
						safe.MusicRev = entry.MusicRev
					}
				}
			} else {
				safe.Hero = cardHero{Kind: "custom", File: expected}
				if validPictureRev(entry.Hero.Rev) {
					safe.Hero.Rev = entry.Hero.Rev
				}
			}
		}
		cards = append(cards, safe)
	}
	return cards, nil
}

// A missing or changed overlay should leave the complete still on display.
func storedScene(entry binderCard) (*studioScene, string) {
	if entry.Scene == nil || entry.Scene.Preset == "" || !entry.Scene.Sticker.Enabled || validateStudioScene(*entry.Scene) != nil {
		return nil, ""
	}
	if (entry.Scene.LoopMS != 0 || entry.Scene.Parallax != nil) && entry.SceneArtRev == "" && !(entry.SceneSticker && entry.Scene.Builtin != "" && entry.Scene.Parallax == nil) {
		return nil, ""
	}
	var art []byte
	if entry.SceneArtRev != "" {
		var err error
		art, err = readBoundedFile(filepath.Join(cardsDir(), entry.ID+".scene.png"), maxSceneArtBytes)
		if err != nil || !validPictureRev(entry.SceneArtRev) || pictureRev(art) != entry.SceneArtRev {
			return nil, ""
		}
	}
	if (entry.SceneSticker || len(entry.StickerProof) > 0) && !storedStickerMatches(entry, art) {
		return nil, ""
	}
	return entry.Scene, entry.SceneArtRev
}

func removeCard(id string) error {
	if !validCardID(id) {
		return fmt.Errorf("invalid card id: %s", id)
	}
	if err := removePrefixed(cardsDir(), id+"-edition-"); err != nil {
		return err
	}
	// the approved animation's hero files carry their digest, so every one of them goes
	if err := removePrefixed(cardsDir(), id+"-approved-"); err != nil {
		return err
	}
	for _, ext := range []string{".json", ".png", ".scene.png", "-record.png", "-record.sha"} {
		if err := os.Remove(filepath.Join(cardsDir(), id+ext)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	// the friend's record, picture and approved animation leave with their card
	cache, err := teamCacheDir()
	if err != nil {
		return err
	}
	if err := removePrefixed(cache, "animation-"+id+"-"); err != nil {
		return err
	}
	if err := removePrefixed(cache, "card-video-"+id+"-"); err != nil {
		return err
	}
	if err := removePrefixed(cache, "card-audio-"+id+"-"); err != nil {
		return err
	}
	for _, ext := range []string{".json", ".jpg"} {
		if err := os.Remove(filepath.Join(cache, "record-"+id+ext)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

// copyCard hands a card file this machine already made to the clipboard without touching its
// bytes: cards copy <file>. A GIF, a .ryokucard and a PNG carrying a proof go out as one
// persistent file offered as text/uri-list, because a chat app plays an attachment and Binder
// reads the proof off the exact file. A plain PNG has no proof to lose, so its pixels go to the
// clipboard as image/png.
func copyCard(args []string) error {
	if len(args) != 2 {
		return errors.New("cards copy needs one card file")
	}
	raw, err := readPictureFile(args[1])
	if err != nil {
		return err
	}
	switch ext := strings.ToLower(filepath.Ext(args[1])); ext {
	case ".gif", ".ryokucard", ".png":
		if ext != ".png" || hasPNGProof(raw) {
			err = copyCardFile(cardShareName(strings.TrimSuffix(filepath.Base(args[1]), filepath.Ext(args[1])), ext), raw)
		} else {
			cmd := exec.Command("wl-copy", "--type", "image/png")
			cmd.Stdin = bytes.NewReader(raw)
			var out []byte
			if out, err = readLimitedCommand(cmd, 64<<10); err != nil {
				err = fmt.Errorf("wl-copy: %v: %s", err, bytes.TrimSpace(out))
			}
		}
	default:
		err = errors.New("cards copy takes a .png, a .gif or a .ryokucard")
	}
	if err != nil {
		return err
	}
	return printJSON(map[string]bool{"copied": true})
}

// removePrefixed deletes the files in dir whose names start with prefix
func removePrefixed(dir, prefix string) error {
	files, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, file := range files {
		if !strings.HasPrefix(file.Name(), prefix) {
			continue
		}
		if err := os.Remove(filepath.Join(dir, file.Name())); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func runCards(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("cards needs add|scan|peek|render|list|refresh|edition|music|video|copy|remove")
	}
	switch args[0] {
	case "copy":
		return copyCard(args)
	case "video", "music":
		if len(args) != 3 {
			return errors.New("card playback needs a card id and media revision")
		}
		path, err := playCardMedia(args[1], args[2], args[0] == "video")
		if err != nil {
			return err
		}
		return printJSON(map[string]string{"source": path})
	case "add", "scan":
		if len(args) != 2 {
			return fmt.Errorf("cards %s needs a picture path or --clipboard", args[0])
		}
		entry, err := importCard(args[1], args[0] == "scan")
		if err != nil {
			return err
		}
		return printJSON(entry)
	case "peek":
		if len(args) != 2 {
			return errors.New("cards peek needs a picture path")
		}
		seen, err := peekCard(args[1])
		if err != nil {
			return err
		}
		return printJSON(seen)
	case "list":
		if len(args) != 1 {
			return fmt.Errorf("cards list takes no arguments")
		}
		view, err := listCards()
		if err != nil {
			return err
		}
		return printJSON(view)
	case "edition":
		discard := ""
		if len(args) == 5 && args[3] == "--discard-current" && validPictureRev(args[4]) {
			discard = args[4]
		} else if len(args) != 3 {
			return errors.New("cards edition needs a card id and print revision [--discard-current REV]")
		}
		entry, err := chooseEdition(args[1], args[2], discard)
		if err != nil {
			return err
		}
		return printJSON(entry)
	case "render":
		return renderCard(args[1:])
	case "remove":
		if len(args) == 3 && args[2] == "--sealed" {
			return removeSealedCard(args[1])
		}
		if len(args) != 2 {
			return fmt.Errorf("cards remove needs a card id, and --sealed for a card file")
		}
		return removeCard(args[1])
	default:
		return fmt.Errorf("unknown cards subcommand: %s", args[0])
	}
}
