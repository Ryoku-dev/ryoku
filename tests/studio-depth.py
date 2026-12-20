"""Run with python3 tests/studio-depth.py. No model downloads or GPU needed."""
from pathlib import Path
from runpy import run_path
import unittest

import numpy as np

repair = run_path(str(Path(__file__).resolve().parents[1] /
                      "ryoku/hub/backend/studiodepth.py"))["repair_backdrop"]


class StudioDepth(unittest.TestCase):
    def test_subject_is_removed_even_beyond_the_rim(self):
        for alpha in (255, 0):
            with self.subTest(alpha=alpha):
                pixels = np.full((880, 630, 4), [4, 32, 50, alpha], np.uint8)
                mask = np.zeros(pixels.shape[:2], np.float32)
                mask[140:740, 218:412] = 1
                pixels[mask > 0] = [255, 20, 0, 255]
                pixels[30, 20] = [1, 2, 3, 255]
                back = repair(pixels, mask)
                # A full tilt exposes more than the old 23-pixel repair strip.
                self.assertLess(int(back[440, 264, 0]), 16)
                self.assertLess(int(back[440, 315, 0]), 16)
                self.assertEqual(int(back[440, 315, 3]), alpha)
                self.assertTrue(np.array_equal(back[30, 20], pixels[30, 20]))
                self.assertEqual(int(pixels[440, 315, 0]), 255)

    def test_no_background_to_sample(self):
        pixels = np.full((160, 160, 4), 255, np.uint8)
        self.assertFalse(repair(pixels, np.ones((160, 160), np.float32)).any())


if __name__ == "__main__":
    unittest.main()
