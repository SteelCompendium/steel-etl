"""Tests for link_apply.py: python3 -m unittest discover -s scripts"""
import os
import shutil
import subprocess
import sys
import tempfile
import unittest

SCRIPT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "link_apply.py")


class LinkApplyTest(unittest.TestCase):
    def test_headings_past_h6_are_left_alone(self):
        headings = "####### Cavall\n> ######## Cavall\n"
        with tempfile.TemporaryDirectory() as temp:
            os.makedirs(os.path.join(temp, "scripts"))
            os.makedirs(os.path.join(temp, "input", "heroes"))
            script = shutil.copy(SCRIPT, os.path.join(temp, "scripts"))
            book = os.path.join(temp, "input", "heroes", "Draw Steel Heroes.md")
            with open(book, "w", encoding="utf-8") as f:
                f.write(headings + "Pray to Cavall.\n")
            subprocess.run(
                [sys.executable, "-B", script, r"\b(Cavall)\b", "x/y", "--apply"],
                check=True, capture_output=True)
            with open(book, encoding="utf-8") as f:
                self.assertEqual(f.read(),
                                 headings + "Pray to [Cavall](scc.v1:x/y).\n")


if __name__ == "__main__":
    unittest.main()
