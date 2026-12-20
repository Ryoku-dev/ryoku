"""Studio's opt-in, local CPU worker. The input is a single canonical PNG."""
import hashlib
import os
from pathlib import Path
import sys
import tempfile

sam = "Xenova/slimsam-77-uniform/resolve/5850ab45f587c112167512ffef949107115e26a0/onnx/"
models = [
    ("onnx-community/depth-anything-v2-small/resolve/4472b7362082ad9968fee890ca0f1e5aca36b93d/onnx/",
     "model_int8.onnx", "01aa7a23de3f4a0ee1a2bb9997e6918104c85a9f95dea46d27b9b3fb0c6b9001"),
    (sam, "vision_encoder_quantized.onnx", "cce23c7b2e5d4f330932738fb67ba518e04b0d99ccdd1cccd22a7da4e01f2971"),
    (sam, "prompt_encoder_mask_decoder_quantized.onnx", "cb90b279f549d2cab7fd6e20c38522438c65d84bdcca3d2a764cff7d857fdce2"),
]


def model(index, install=False):
    cache = Path(sys.argv[1])
    repo, name, expected = models[index]
    dest = cache / name
    limit = 32 << 20
    if dest.is_file() and dest.stat().st_size <= limit:
        data = dest.read_bytes()
        if hashlib.sha256(data).hexdigest() == expected:
            return data
    if not install:
        sys.exit("Run ryoku-hub studio depth install to download or repair the two local models.")
    import urllib.request
    cache.mkdir(parents=True, exist_ok=True, mode=0o700)
    with urllib.request.urlopen("https://huggingface.co/" + repo + name, timeout=90) as stream:
        data = stream.read(limit + 1)
    if hashlib.sha256(data).hexdigest() != expected:
        sys.exit("The model download failed its checksum. Try the download again.")
    with tempfile.NamedTemporaryFile(dir=cache, delete=False) as f:
        f.write(data)
    os.replace(f.name, dest)


try:
    import numpy as np
    import cv2
    if __name__ == "__main__":
        import onnxruntime as ort
except ImportError:
    sys.exit("Depth needs Python with numpy, opencv-python-headless and onnxruntime.")


def run(index, **inputs):
    engine = ort.InferenceSession(model(index), options, providers=["CPUExecutionProvider"])
    return dict(zip([out.name for out in engine.get_outputs()], engine.run(None, inputs)))


def rgb(width, height):
    pixels = cv2.resize(image[:, :, 2::-1], (width, height), interpolation=cv2.INTER_LINEAR)
    return ((pixels / 255.0 - [.485, .456, .406]) / [.229, .224, .225]).astype(np.float32)


def tensor(pixels):
    return np.ascontiguousarray(pixels.transpose(2, 0, 1)[None])


def depth():
    ratio = 518 / max(w, h)
    pixels = rgb(max(56, round(w * ratio / 14) * 14), max(56, round(h * ratio / 14) * 14))
    raw = run(0, pixel_values=tensor(pixels))["predicted_depth"][0]
    low, high = np.percentile(raw, [3, 97])
    return np.clip((cv2.resize(raw, (w, h)) - low) / max(high - low, 1e-6), 0, 1)


def subject(prompts):
    ratio = 1024 / max(w, h)
    sw, sh = max(1, round(w * ratio)), max(1, round(h * ratio))
    pixels = np.zeros((1024, 1024, 3), dtype=np.float32)
    pixels[:sh, :sw] = rgb(sw, sh)
    points = [[x * sw, y * sh] for x, y, _ in prompts] + [[0, 0]]
    labels = [int(sign) for _, _, sign in prompts] + [-1]
    outputs = run(2, **run(1, pixel_values=tensor(pixels)),
                  input_points=np.array([[points]], dtype=np.float32),
                  input_labels=np.array([[labels]], dtype=np.int64))
    masks = outputs["pred_masks"][0, 0]
    scores = outputs["iou_scores"][0, 0].copy()
    for (x, y), sign in zip(points[:-1], labels[:-1]):
        scores -= .6 * ((masks[:, min(255, int(y / 4)), min(255, int(x / 4))] > 0) != sign)
    mask = cv2.resize(masks[scores.argmax()], (1024, 1024))[:sh, :sw]
    mask = cv2.resize(mask, (w, h))
    return np.clip(mask * 1.4 + .5, 0, 1)


def repair_backdrop(image, mask):
    # At full tilt the subject can move by 8% of the card width. Fill its
    # entire footprint, including the feathered edge, to avoid a second copy.
    # Bound the inpainting cost and keep original pixels outside the repair.
    h, w = mask.shape
    scale = min(1, 768 / max(w, h))
    size = (max(1, round(w * scale)), max(1, round(h * scale)))
    hole = cv2.dilate((mask > .05).astype(np.uint8), np.ones((9, 9), np.uint8))
    small = cv2.resize(image, size, interpolation=cv2.INTER_AREA)
    # Pixels touching the subject must not feed its colour back into the fill.
    missing = cv2.resize(hole * 255, size, interpolation=cv2.INTER_AREA)
    missing = cv2.dilate(missing, np.ones((3, 3), np.uint8))
    if missing.all():
        return np.zeros_like(image)
    small[:, :, :3] = cv2.inpaint(small[:, :, :3], missing, 3, cv2.INPAINT_NS)
    if small[:, :, 3].min() < 255:
        small[:, :, 3] = cv2.inpaint(small[:, :, 3], missing, 3, cv2.INPAINT_NS)
    back = image.copy()
    cv2.copyTo(cv2.resize(small, (w, h)), hole, back)
    back[back[:, :, 3] == 0] = 0
    return back


if __name__ == "__main__":
    if sys.argv[2] == "install":
        for i in range(len(models)):
            model(i, True)
        sys.exit(0)

    cv2.setNumThreads(2)
    options = ort.SessionOptions()
    options.intra_op_num_threads = min(4, os.cpu_count() or 1)
    options.inter_op_num_threads = 1
    options.log_severity_level = 3

    image = cv2.imdecode(np.frombuffer(sys.stdin.buffer.read(), dtype=np.uint8), cv2.IMREAD_UNCHANGED)
    if image.ndim == 2:
        image = cv2.cvtColor(image, cv2.COLOR_GRAY2BGRA)
    if image.shape[2] == 3:
        image = cv2.cvtColor(image, cv2.COLOR_BGR2BGRA)
    if image.dtype == np.uint16:
        image = (image >> 8).astype(np.uint8)
    h, w = image.shape[:2]
    mode = sys.argv[2]
    if mode == "map":
        image[:, :, :3] = (depth() * 255).astype(np.uint8)[:, :, None]
    else:
        prompts = [tuple(map(float, p.split(","))) for p in sys.argv[3:]]
        mask = subject(prompts)
        # Discard unrelated islands when tapping a foreground object. Keep every
        # component the artist selected, including isolated details.
        _, groups = cv2.connectedComponents((mask > .25).astype(np.uint8))
        chosen = {int(groups[min(h - 1, int(y * h)), min(w - 1, int(x * w))])
                  for x, y, keep in prompts if keep} - {0}
        if chosen:
            mask *= cv2.dilate(np.isin(groups, list(chosen)).astype(np.uint8), np.ones((3, 3), np.uint8))
        if mode == "parallax":
            # Use depth to recover near details separated from the subject.
            d = depth()
            near = np.median(d[mask > .5]) if mask.max() > .5 else .5
            rim = cv2.dilate(mask, np.ones((11, 11), np.uint8))
            mask = np.maximum(mask, rim * np.clip((d - near) * 12., 0, 1))
            back = repair_backdrop(image, mask)
            import struct
            png = cv2.imencode(".png", back)[1].tobytes()
            sys.stdout.buffer.write(struct.pack(">I", len(png)) + png)
        image[:, :, 3] = (image[:, :, 3] * mask).astype(np.uint8)
        image[image[:, :, 3] == 0] = 0
    sys.stdout.buffer.write(cv2.imencode(".png", image)[1].tobytes())
