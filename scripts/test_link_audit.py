"""Tests for link_audit.py: python3 -m unittest discover -s scripts"""
import contextlib
import io
import os
import subprocess
import sys
import tempfile
import unittest
from unittest import mock

import link_audit

BOOK = """\
---
title: The Criminal Book
---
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

# names of the entries, text, what matches in it
MATCHES = [
    (["Devil", "Devil Bargain"], "a Devil Bargain", ["Devil Bargain"]),
    (["Devil", "Devil Bargain"], "a devil barge", ["devil"]),
    (["Devil"], "daredevil, half-devil, devilish, devil-may-care", []),
    (["Devil"], "the Devil's due, the devil’s own", ["Devil's", "devil’s"]),
    (["Fury"], "two Furies", ["Furies"]),
    (["Rapid-Fire"], "a rapid fire", ["rapid fire"]),
    (["Rapid Fire"], "a Rapid-Fire", ["Rapid-Fire"]),
    (["Werewolf"], "the werewolves", ["werewolves"]),
    (["Lich", "Fox", "Marsh", "Walrus"], "liches, foxes, marshes, walruses",
     ["liches", "foxes", "marshes", "walruses"]),
    (["Elves, High"], "the High Elves and high-elves",
     ["High Elves", "high-elves"]),
]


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

    def entry(self, code, name):
        self.write(os.path.join(self.data, code.replace("/", "-") + ".md"),
                   f"---\nname: {name}\nscc: {code}\n---\n")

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

    def audit_status(self, *args):
        with self.assertRaises(SystemExit) as stop:
            self.audit(*args)
        return stop.exception.code

    def test_default_report(self):
        out = self.audit()
        self.assertIn("### 'Rapid-Fire' -> mcdm.heroes.v1/kit/rapid-fire  (1 occ)", out)
        self.assertIn("### 'Criminals' -> mcdm.heroes.v1/career/criminal  (1 occ)", out)
        # line 16 only: not the comment on 10 or the headings on 11 and 12
        self.assertIn("### 'Criminal' -> mcdm.heroes.v1/career/criminal  (1 occ)", out)
        self.assertIn("Unlinked: 3 occurrences.", out)
        self.assertIn("L13: [Devil] (-> mcdm.heroes.v1/ancestry/devil)  "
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
        self.assertIn("  [fury] (1)\n   L9:", out)
        self.assertIn("  [kits] (1)\n   L16:", out)
        out = self.audit("--term", "criminal", "--skip-section", "fury", data=False)
        self.assertIn("Unlinked: 1 occurrences. Left out: 1 in fury.", out)
        self.assertNotIn("L9:", out)

    def test_sections_end_at_a_heading_as_high_as_their_own(self):
        lines = ["<!-- @type: chapter | @id: a -->", "# A",
                 "<!-- @type: class | @id: b -->", "## B", "### inside",
                 "## after the class", "# after the chapter"]
        self.assertEqual(link_audit.sections(lines)[3:], ["b", "b", "a", None])

    def test_matching_rules(self):
        for names, text, want in MATCHES:
            with self.subTest(text=text):
                rx = link_audit.pattern(
                    form for name in names for form in link_audit.variants(name))
                self.assertEqual([m[0] for m in rx.finditer(text)], want)

    def test_another_book_with_every_books_terms(self):
        self.write(self.book, "Orcs serve Strike.\n"
                   "[x](scc.v1:mcdm.heroes.v1/kit/rapid-fire)\n")
        self.entry("mcdm.monsters.v1/monster.group/orc", "Orc")
        self.entry("mcdm.heroes.v1/religion.god/strike", "Strike")
        self.entry("mcdm.beastheart.v1/kit/boar", "Boar")
        self.entry("mcdm.summoner.v1/kit/husk", "Husk")
        other = os.path.join(os.path.dirname(self.book), "other.md")
        self.write(other, "[x](scc.v1:mcdm.heroes.v1/kit/rapid-fire)\n")
        # only the monsters source has the terms, so ignoring --book fails
        books = dict.fromkeys(link_audit.BOOKS, other) | {"monsters": self.book}
        with mock.patch.dict(link_audit.BOOKS, books):
            out = self.audit("--book", "monsters", "--terms-from", "all")
        self.assertIn("Book: monsters", out)
        self.assertIn("### 'Orcs' -> mcdm.monsters.v1/monster.group/orc", out)
        self.assertIn("### 'Strike' -> mcdm.heroes.v1/religion.god/strike  "
                      "(1 occ) [COMMON-WORD", out)
        self.assertIn("Not searched (under 4 characters): Kit, Orc; use --term",
                      out)

    def test_short_names_are_listed(self):
        self.entry("mcdm.heroes.v1/religion.god/cavall", "Cavall")
        out = self.audit("--type", "religion.god")
        self.assertIn("Not searched (under 4 characters): Kit; use --term", out)

    def test_data_without_a_linked_name_is_an_error(self):
        self.write(self.book, BOOK + "[g](scc.v1:mcdm.heroes.v1/condition/gone#md)\n")
        message = self.error()
        self.assertIn("1 linked heroes codes have no name", message)
        self.assertIn("mcdm.heroes.v1/condition/gone", message)

    def test_a_terms_book_with_incomplete_data_is_an_error(self):
        other = os.path.join(os.path.dirname(self.book), "other.md")
        self.write(other, "[g](scc.v1:mcdm.monsters.v1/monster.group/gone)\n")
        self.entry("mcdm.monsters.v1/monster.group/orc", "Orc")
        with mock.patch.dict(link_audit.BOOKS, {"monsters": other}):
            message = self.error("--terms-from", "monsters")
        self.assertIn("1 linked monsters codes have no name", message)

    def test_one_unreadable_link_is_an_error(self):
        self.write(self.book, BOOK + "[x](scc.v1.1:mcdm.heroes.v1/kit/x)\n")
        self.assertIn("1 scc links", self.error())
        self.assertIn("first on line 17", self.error("--term", "x", data=False))

    def test_a_closed_pipe_is_quiet(self):
        with subprocess.Popen(
                [sys.executable, "-B", link_audit.__file__, "--term", "the"],
                stdout=subprocess.PIPE, stderr=subprocess.PIPE) as run:
            run.stdout.readline()
            run.stdout.close()
            self.assertEqual(run.stderr.read(), b"")

    def test_broken_input_is_an_error(self):
        self.assertIn("unknown category", self.error("--type", "nonesuch"))
        with contextlib.redirect_stderr(io.StringIO()):
            self.assertEqual(self.audit_status("--type", ""), 2)
        self.assertIn("unknown section", self.error("--skip-section", "nonesuch"))
        self.assertIn("no monsters codes", self.error("--terms-from", "monsters"))
        missing = os.path.join(self.data, "missing")
        self.assertIn("is not a folder", self.error("--data", missing, data=False))
        self.write(self.book, "A criminal with no links.\n")
        self.assertIn("no scc links", self.error())


if __name__ == "__main__":
    unittest.main()
