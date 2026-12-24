"""Tests for link_audit.py: python3 -m unittest discover -s scripts"""
import contextlib
import io
import os
import tempfile
import unittest
from unittest import mock

import link_audit

BOOK = """\
<!-- @type: chapter | @id: classes -->
# Classes
[Rapid Fire](scc.v1:mcdm.heroes.v1/kit/rapid-fire) is linked.
<!-- @type: class | @id: fury -->
## Fury
The Rapid-Fire kit and two criminals.
<!-- Criminal -->
### Criminal
> ######## Criminal
A [Devil](scc.v1:mcdm.heroes.v1/ancestry/devil) Bargain.
<!-- @type: chapter | @id: kits -->
# Kits
A criminal is prone.
"""

ENTRIES = {
    "kit/rapid-fire": "Rapid Fire",
    "career/criminal": "Criminal",
    "ancestry/devil": "Devil",
    "title/devil-bargain": "'Devil Bargain'",
    "condition/prone": "Prone",
    "religion.god/kit": "Kit",
}


class LinkAuditTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.data = os.path.join(temp.name, "md")
        os.mkdir(self.data)
        for number, (body, name) in enumerate(ENTRIES.items()):
            self.write(os.path.join(self.data, f"{number}.md"),
                       f"---\nname: {name}\nscc: mcdm.heroes.v1/{body}\n---\n")
        self.book = os.path.join(temp.name, "book.md")
        self.write(self.book, BOOK)
        patch = mock.patch.dict(link_audit.BOOKS, {"heroes": self.book})
        patch.start()
        self.addCleanup(patch.stop)

    def write(self, path, text):
        with open(path, "w", encoding="utf-8") as f:
            f.write(text)

    def audit(self, *args, data=True):
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            link_audit.main([*(["--data", self.data] if data else []), *args])
        return out.getvalue()

    def error(self, *args, **kwargs):
        with self.assertRaises(SystemExit) as stop:
            self.audit(*args, **kwargs)
        message = str(stop.exception.code)
        self.assertNotIn("\n", message)
        return message

    def test_default_report(self):
        out = self.audit()
        self.assertIn("### 'Rapid-Fire' -> mcdm.heroes.v1/kit/rapid-fire  (1 occ)", out)
        self.assertIn("### 'Criminals' -> mcdm.heroes.v1/career/criminal  (1 occ)", out)
        # line 13 only: not the comment on 7 or the headings on 8 and 9
        self.assertIn("### 'Criminal' -> mcdm.heroes.v1/career/criminal  (1 occ)", out)
        self.assertIn("Unlinked: 3 occurrences.", out)
        self.assertIn("L10: [Devil] (-> mcdm.heroes.v1/ancestry/devil)  "
                      "SHOULD BE [Devil Bargain]", out)
        self.assertNotIn("condition/prone", out)

    def test_type_takes_types_outside_the_default(self):
        out = self.audit("--type", "condition")
        self.assertIn("### Prone  ->  mcdm.heroes.v1/condition/prone   (1)", out)
        self.assertNotIn("career/criminal", out)

    def test_type_leaves_out_short_names(self):
        self.assertIn("no terms", self.error("--type", "religion.god"))

    def test_term_needs_no_data(self):
        out = self.audit("--term", "kit", data=False)
        self.assertIn("TERM 'kit'  (1 unlinked occ)", out)

    def test_by_section_and_skip_section(self):
        out = self.audit("--term", "criminal", "--by-section", data=False)
        self.assertIn("  [fury] (1)\n   L6:", out)
        self.assertIn("  [kits] (1)\n   L13:", out)
        out = self.audit("--term", "criminal", "--skip-section", "fury", data=False)
        self.assertIn("Unlinked: 1 occurrences. Left out: 1 in fury.", out)
        self.assertNotIn("L6:", out)

    def test_sections_end_at_a_heading_as_high_as_their_own(self):
        lines = ["<!-- @type: chapter | @id: a -->", "# A",
                 "<!-- @type: class | @id: b -->", "## B", "### inside",
                 "## after the class", "# after the chapter"]
        self.assertEqual(link_audit.sections(lines)[3:], ["b", "b", "a", None])

    def test_broken_input_is_an_error(self):
        self.assertIn("unknown category", self.error("--type", "nonesuch"))
        self.assertIn("unknown section", self.error("--skip-section", "nonesuch"))
        self.assertIn("no monsters codes", self.error("--terms-from", "monsters"))
        missing = os.path.join(self.data, "missing")
        self.assertIn("is not a folder", self.error("--data", missing, data=False))
        self.write(self.book, "A criminal with no links.\n")
        self.assertIn("no scc links", self.error())


if __name__ == "__main__":
    unittest.main()
