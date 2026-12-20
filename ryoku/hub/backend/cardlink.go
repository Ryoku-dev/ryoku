package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"net/http"
	"strconv"
	"time"
)

// A link identifies one immutable print. Looking up the latest card by owner
// instead would silently replace previously collected editions.
const (
	sceneLinkDomain = "ryoku-scene-share-v1"
	sceneLinkLimit  = 8 << 20
)

func linkPayload(id, edition, at string, body []byte) ([]byte, string) {
	h := sha256.Sum256(body)
	digest := hex.EncodeToString(h[:])
	return []byte(id + "\n" + edition + "\n" + at + "\n" + digest), digest
}

func shareLinkedPNG(path, dst string) error {
	if dst == "--copy-file" || dst == "" {
		return errors.New("choose a PNG destination or --copy")
	}
	img, err := uploadSceneLink(path, nil)
	if err != nil {
		return err
	}
	return writeCardPixels(img, dst)
}

// Only a successfully rendered scene with the same sticker on the actual
// chat output may be uploaded. Re-encode it to strip container metadata.
func uploadSceneLink(path string, gif []byte) (image.Image, error) {
	raw, err := readPictureFile(path)
	if err != nil {
		return nil, err
	}
	img, err := decodeCardPicture(raw)
	if err != nil {
		return nil, err
	}
	d, edition, err := readEditionSticker(img)
	if err != nil || edition == "" {
		return nil, errors.New("scene upload needs a readable edition sticker")
	}
	inside, scene, _, err := readScenePrint(img)
	if err != nil || scene == nil || inside != d {
		return nil, errScenePrint
	}
	seed, err := badgeExistingDeviceSeed()
	if err != nil {
		return nil, err
	}
	defer clear(seed)
	key := badgeDevicePublic(seed)
	if cardID(key) != d.cardID {
		return nil, errors.New("scene upload belongs to another card")
	}
	if len(gif) > 0 {
		first, err := decodeCardPicture(gif)
		if err != nil {
			return nil, err
		}
		got, locator, err := readEditionSticker(first)
		if err != nil || got != d || locator != edition {
			return nil, errors.New("the moving card's code could not be read back as this edition")
		}
	}
	body, err := pngBytes(img)
	if err != nil || len(body) > sceneLinkLimit {
		return nil, errors.New("scene upload exceeds 8 MiB")
	}
	id := cardIDText(key)
	at := strconv.FormatInt(time.Now().Unix(), 10)
	payload, sha := linkPayload(id, edition, at, body)
	header := make(http.Header)
	header.Set("X-Ryoku-Time", at)
	header.Set("X-Ryoku-Device", base64.StdEncoding.EncodeToString(key))
	header.Set("X-Ryoku-Signature", base64.StdEncoding.EncodeToString(signDomain(seed, sceneLinkDomain, payload)))
	reply, err := cardsExchange(http.MethodPut, "/v1/scenes/"+id+"/"+edition, "application/octet-stream", body, header, 4096)
	if err != nil {
		return nil, fmt.Errorf("scene upload: %w", err)
	}
	switch reply.status {
	case http.StatusOK, http.StatusCreated:
	case http.StatusForbidden, http.StatusUnauthorized:
		return nil, errors.New("scene upload requires an active team badge or Ember subscription on a linked device")
	case http.StatusTooManyRequests:
		return nil, fmt.Errorf("scene limit: %s", teamRefusal(reply))
	default:
		return nil, fmt.Errorf("scene upload: %s", teamRefusal(reply))
	}
	var ack struct{ ID, Edition, SHA string }
	if json.Unmarshal(reply.body, &ack) != nil || ack.ID != id || ack.Edition != edition || ack.SHA != sha {
		return nil, errors.New("scene upload was not confirmed")
	}
	return img, nil
}

func fetchSceneLink(d codedDesign, edition string) (image.Image, *studioScene, []byte, error) {
	id := hex.EncodeToString(d.cardID[:])
	reply, err := cardsExchange(http.MethodGet, "/v1/scenes/"+id+"/"+edition, "", nil, nil, sceneLinkLimit)
	if err != nil || reply.status != http.StatusOK || !bytes.HasPrefix(reply.body, []byte("\x89PNG\r\n\x1a\n")) {
		return nil, nil, nil, errScenePrint
	}
	// The sticker supplies no URL or authority. Check the sender, edition and
	// exact image bytes before sending the PNG to the local media inspector.
	at := reply.header.Get("X-Ryoku-Time")
	stamp, e := strconv.ParseInt(at, 10, 64)
	now := time.Now().Unix()
	if e != nil || stamp > now+300 || stamp < now-30*86400-300 {
		return nil, nil, nil, errScenePrint
	}
	key, e := base64.StdEncoding.DecodeString(reply.header.Get("X-Ryoku-Device"))
	if e != nil || cardID(key) != d.cardID {
		return nil, nil, nil, errScenePrint
	}
	sig, e := base64.StdEncoding.DecodeString(reply.header.Get("X-Ryoku-Signature"))
	payload, _ := linkPayload(id, edition, at, reply.body)
	if e != nil || !verifyDomain(key, sceneLinkDomain, payload, sig) {
		return nil, nil, nil, errScenePrint
	}
	img, err := decodeCardPicture(reply.body)
	if err != nil {
		return nil, nil, nil, err
	}
	visible, locator, err := readEditionSticker(img)
	if err != nil || visible != d || locator != edition {
		return nil, nil, nil, errScenePrint
	}
	embedded, scene, art, err := readScenePrint(img)
	if err != nil || scene == nil || embedded != d {
		return nil, nil, nil, errScenePrint
	}
	return img, scene, art, nil
}
