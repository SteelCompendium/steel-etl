#!/usr/bin/env python3
"""Audit one book's source for game terms that should be links.

Terms are the names in the frontmatter of the generated markdown, so run
`steel-etl gen --config pipeline.yaml --all` first (or pass --data). The script
only reports; it changes nothing.

Default report:
  * truncated or wrong links: a link followed by capitalized words that make,
    with its text, the name of another entry
  * unlinked proper-noun terms, grouped, with common English words flagged

The default report's unlinked terms cover these types: ancestry, career, class,
complication, dynamic-terrain, feature.* (abilities, traits and other
features), kit, monster.*, perk, project, religion.* (gods, saints), title,
treasure.*. It leaves out the types whose names are ordinary words: chapter,
condition, culture, movement, negotiation, rule.*, skill.*. Use --type for
those.

Matching: longest term first, whole words, any case, with plural (-s, -es,
-ies, -ves), possessive and hyphen/space variants; a name written "Elves, High"
is also matched as "High Elves". The frontmatter, headings, comments and
existing links are skipped.
Short names: the default report matches any form of 4 characters or more
("Orcs", not "Orc"); --type leaves out names under 4 characters altogether. The
report lists the names concerned; use --term for those.

It stops with an error, instead of reporting, when it cannot tell what is
linked: no data, no terms, a book with no scc link or with one it cannot read,
or data that lacks the name of a code linked by the audited book or by a book
the terms come from.

A section (--by-section, --skip-section) is named by the @id of a class
annotation or, outside a class, of a chapter annotation.

Examples:
  link_audit.py
  link_audit.py --book monsters --terms-from heroes --type condition
  link_audit.py --term wrath --term piety --by-section --skip-section fury
"""
import argparse
import os
import re
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
DEFAULT_DATA = os.path.normpath(
    os.path.join(ROOT, "..", "data", "data-unified", "en", "unified", "md"))
BOOKS = {
    "heroes": "input/heroes/Draw Steel Heroes.md",
    "monsters": "input/monsters/Draw Steel Monsters.md",
    "beastheart": "input/beastheart/Draw Steel Beastheart.md",
    "summoner": "input/summoner/Draw Steel Summoner.md",
}
GEN = "run `steel-etl gen --config pipeline.yaml --all` or pass --data"

# The first segment of a code's type, for the default report.
DEFAULT_TYPES = {
    "ancestry", "career", "class", "complication", "dynamic-terrain", "feature",
    "kit", "monster", "perk", "project", "religion", "title", "treasure",
}
# Entity names that are also common English words.
COMMON_WORDS = {
    "shadow", "fury", "null", "talent", "advance", "ride", "hide", "climb",
    "search", "sneak", "lift", "escape", "grab", "aid", "charge", "knockback",
    "free", "strike", "censor", "conduit", "might", "reason", "intuition",
}
MIN_TERM = 4

# The link and heading rules of link_apply.py. Headings go past H6: the
# Monsters book uses H7 and H9, and abilities are blockquoted H8s.
LINKSPAN = re.compile(r"\[[^\]]*\]\(scc(?:\.v\d+)?:[^)]*\)")
LINK = re.compile(r"\[([^\]]+)\]\(scc(?:\.v\d+)?:([^)]+)\)")
COMMENT = re.compile(r"<!--.*?-->")
HEADING = re.compile(r"^\s*(>\s*)*#+\s")


def die(message):
    sys.exit(f"link_audit.py: error: {message}")


def blank(match):
    return " " * len(match.group(0))


# ---- terms -----------------------------------------------------------------

def unquote(value):
    """A frontmatter name without its YAML quoting or surrounding quotes."""
    value = value.strip()
    if len(value) > 1 and value[0] == value[-1] == "'":
        value = value[1:-1].replace("''", "'")
    return value.strip('"')


def harvest(data_dir, books):
    """code -> name for every entry of the given books under data_dir."""
    if not os.path.isdir(data_dir):
        die(f"no generated data: {data_dir} is not a folder; {GEN}")
    prefixes = tuple(f"mcdm.{book}." for book in books)
    names = {}
    for folder, subfolders, files in os.walk(data_dir):
        subfolders.sort()
        for file in sorted(files):
            if not file.endswith(".md"):
                continue
            with open(os.path.join(folder, file), encoding="utf-8") as f:
                front = re.match(r"^---\n(.*?)\n---", f.read(), re.S)
            if not front:
                continue
            name = re.search(r"^name:\s*(.+)$", front.group(1), re.M)
            code = re.search(r"^scc:\s*(\S+)$", front.group(1), re.M)
            if name and code and code.group(1).startswith(prefixes):
                names[code.group(1)] = unquote(name.group(1))
    for book in books:
        if not any(code.startswith(f"mcdm.{book}.") for code in names):
            die(f"no terms: no {book} codes under {data_dir}; {GEN}")
    return names


def code_body(code):
    """The part of a code after its source: type/id."""
    return code.split("/", 1)[1]


def top_type(code):
    return code_body(code).split("/")[0].split(".")[0]


def variants(name):
    forms = [name]
    inverted = re.fullmatch(r"([^,]+), ([^,]+)", name)  # "Elves, High"
    if inverted:
        forms.append(f"{inverted[2]} {inverted[1]}")
    found = set()
    for form in forms:
        found |= {form, form + "s", form + "'s", form + "’s"}
        if form.endswith("y"):
            found.add(form[:-1] + "ies")
        if form.endswith("f"):
            found.add(form[:-1] + "ves")
        if form.endswith(("s", "x", "sh", "ch")):
            found.add(form + "es")
        if "-" in form:
            found.add(form.replace("-", " "))
        if " " in form:
            found.add(form.replace(" ", "-"))
    return found


def term_table(names):
    """lowercased term -> (term as written, codes), for every variant."""
    table = {}
    for code, name in sorted(names.items()):
        for term in sorted(variants(name)):
            if len(term) >= MIN_TERM:
                table.setdefault(term.lower(), (term, set()))[1].add(code)
    return table


def pattern(terms):
    """One whole-word, any-case pattern that tries the longest term first.

    The terms are folded into a tree of shared prefixes. A flat list of several
    thousand alternatives takes minutes over one book.
    """
    tree = {}
    for term in terms:
        node = tree
        for char in term.lower():
            node = node.setdefault(char, {})
        node[""] = {}  # a term ends here

    def branch(node):
        rest = [re.escape(c) + branch(node[c]) for c in sorted(node) if c]
        if not rest:
            return ""
        # greedy, so a longer term wins and a shorter one is the fallback
        return "(?:" + "|".join(rest) + ")" + ("?" if "" in node else "")

    return re.compile(r"(?<![\w-])(" + branch(tree) + r")(?![\w-])", re.I)


# ---- book ------------------------------------------------------------------

def read_book(book):
    """The path and lines of a book's source, its frontmatter left blank."""
    source = os.path.join(ROOT, BOOKS[book])
    if not os.path.isfile(source):
        die(f"no book: {source} is not a file")
    with open(source, encoding="utf-8") as f:
        lines = f.read().split("\n")
    if lines[0] == "---" and "---" in lines[1:]:
        end = lines.index("---", 1) + 1
        lines[:end] = [""] * end  # line numbers stay
    return source, lines


def sections(lines):
    """For each line, the id of its class, else of its chapter, else None.

    A class or chapter starts at the heading under its annotation and ends
    where the next one starts, or at a heading of the same or higher level.
    """
    chapter = cls = pending = None  # chapter and cls are (id, heading level)
    out = []
    for line in lines:
        comment = re.match(r"\s*<!--(.*?)-->", line)
        if comment:
            keys = dict(re.findall(r"@([\w-]+):\s*([^\s|]+)", comment.group(1)))
            if keys.get("type") in ("chapter", "class"):
                pending = (keys["type"], keys.get("id"))
        heading = re.match(r"(#+)\s+(.*)", line)
        if heading:
            level = len(heading.group(1))
            if cls and level <= cls[1]:
                cls = None
            if chapter and level <= chapter[1]:
                chapter = cls = None
            if pending:
                kind, ident = pending
                started = (ident or heading.group(2).strip(), level)
                if kind == "chapter":
                    chapter, cls = started, None
                else:
                    cls = started
                pending = None
        current = cls or chapter
        out.append(current[0] if current else None)
    return out


def scannable(lines):
    """(line number, line without comments, line without comments and links)."""
    for number, raw in enumerate(lines, 1):
        if HEADING.match(raw):
            continue
        bare = COMMENT.sub(blank, raw)
        yield number, bare, LINKSPAN.sub(blank, bare)


def unlinked(lines, rx):
    """(line number, matched text, context) for each unlinked match of rx."""
    for number, _, masked in scannable(lines):
        for match in rx.finditer(masked):
            yield number, match.group(0), lines[number - 1].strip()[:160]


def truncated(lines, names):
    """(line number, message) for links that stop short of a longer name."""
    known = {}
    for code, name in names.items():
        for term in variants(name):
            known.setdefault(term, set()).add(code)
    for number, bare, _ in scannable(lines):
        for link in LINK.finditer(bare):
            text, code = link.group(1), link.group(2).split("#")[0]
            # capitalized continuation right after the link
            tail = re.match(
                r"\s+((?:[A-Z][\w'’-]*(?:\s+(?:and|of|the|to|for|[A-Z][\w'’-]*))*))",
                bare[link.end():])
            if not tail:
                continue
            words = tail.group(1).split()
            for count in range(min(len(words), 5), 0, -1):
                longer = text + " " + " ".join(words[:count])
                if longer in known and code not in known[longer]:
                    yield number, (f"[{text}] (-> {code})  SHOULD BE [{longer}]"
                                   f" -> {', '.join(sorted(known[longer]))}")
                    break


def check_links(lines, source):
    """Stop unless the book has scc links and every one of them is read."""
    links, unread = 0, []
    for number, line in enumerate(lines, 1):
        rest, found = LINKSPAN.subn("", COMMENT.sub("", line))
        links += found
        unread += [number] * rest.count("](scc")
    if unread:
        die(f"{len(unread)} scc links in {source} are not recognised (first on "
            f"line {unread[0]}), so linked terms would count as unlinked")
    if not links:
        die(f"no scc links recognised in {source}, so linked terms cannot be "
            "told from unlinked ones")
    return links


def check_names(lines, names, books, data_dir):
    """Stop if these lines link a code of these books that has no name."""
    prefixes = tuple(f"mcdm.{book}." for book in books)
    linked = {link.group(2).split("#")[0]
              for line in lines
              for link in LINK.finditer(COMMENT.sub("", line))}
    missing = sorted(code for code in linked - names.keys()
                     if code.startswith(prefixes))
    if missing:
        book = missing[0].split(".")[1]  # mcdm.<book>.v1/...
        missing = [c for c in missing if c.startswith(f"mcdm.{book}.")]
        die(f"{len(missing)} linked {book} codes have no name under "
            f"{data_dir}, e.g. {', '.join(missing[:3])}: the {book} data is "
            f"incomplete or out of date ({GEN}), or the link's code is wrong")


# ---- report ----------------------------------------------------------------

def by_section_of(rows, section_of):
    """rows (line number first) grouped by section, largest group first."""
    groups = {}
    for row in rows:
        groups.setdefault(section_of[row[0] - 1] or "no section", []).append(row)
    return sorted(groups.items(), key=lambda g: (-len(g[1]), g[0]))


def show(rows, section_of, by_section, limit, render):
    for section, part in by_section_of(rows, section_of) if by_section else [(None, rows)]:
        if section:
            print(f"  [{section}] ({len(part)})")
        for row in part[:limit]:
            print("   " + render(row))
        if limit and len(part) > limit:
            print(f"   … +{len(part) - limit} more")


def occurrence(row):
    return f"L{row[0]}: …{row[2]}…"


def banner(title):
    print("=" * 70)
    print(title)
    print("=" * 70)


def main(argv=None):
    parser = argparse.ArgumentParser(
        description=__doc__,
        formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--book", choices=BOOKS, default="heroes",
                        help="the book source to scan (default: %(default)s)")
    parser.add_argument("--terms-from", action="append",
                        choices=[*BOOKS, "all"], metavar="BOOK",
                        help="a book whose codes supply the terms: one of "
                             f"{', '.join(BOOKS)}, or all; repeatable "
                             "(default: the book being audited)")
    parser.add_argument("--data", metavar="DIR",
                        help=f"the generated markdown (default: {DEFAULT_DATA})")
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--type", action="append", metavar="SUBSTR",
                      help="list every unlinked use of the terms whose code "
                           "(type/id) contains SUBSTR, e.g. condition or "
                           "religion.god; repeatable")
    mode.add_argument("--term", action="append", metavar="WORD",
                      help="list every unlinked use of WORD, which needs no "
                           "code; repeatable")
    parser.add_argument("--by-section", action="store_true",
                        help="group occurrences by class or chapter")
    parser.add_argument("--skip-section", action="append", metavar="ID",
                        help="leave out occurrences grouped under this class or "
                             "chapter id (a chapter id does not cover the "
                             "classes inside it); repeatable")
    args = parser.parse_args(argv)
    if args.term and (args.terms_from or args.data):
        parser.error("--term reads no codes: drop --terms-from and --data")
    if args.term and not all(word.strip() for word in args.term):
        parser.error("--term needs a word")
    if args.type and not all(want.strip() for want in args.type):
        parser.error("--type needs a category")

    source, lines = read_book(args.book)
    links = check_links(lines, source)
    section_of = sections(lines)
    skip = set(args.skip_section or [])
    ids = sorted(set(filter(None, section_of)))
    for ident in sorted(skip.difference(ids)):
        die(f"unknown section '{ident}' in the {args.book} book; "
            f"known: {', '.join(ids) or 'none'}")

    def kept(row):
        return section_of[row[0] - 1] not in skip

    header = f"Book: {args.book} ({links} scc links)."
    cut = []      # truncated-link rows, default report only
    groups = []   # (heading, rows)
    found = []    # every unlinked match, for the totals
    limit = None
    short = []    # names too short to be searched for as written

    if args.term:
        for word in args.term:
            rows = list(unlinked(lines, pattern(variants(word))))
            found += rows
            rows = [r for r in rows if kept(r)]
            groups.append((f"TERM '{word}'  ({len(rows)} unlinked occ)", rows))
    else:
        books = args.terms_from or [args.book]
        books = list(BOOKS) if "all" in books else list(dict.fromkeys(books))
        data_dir = os.path.abspath(args.data) if args.data else DEFAULT_DATA
        names = harvest(data_dir, books)
        # a terms book's own links show whether its data is complete
        others = [line for book in books if book != args.book
                  for line in read_book(book)[1]]
        check_names(lines + others, names, books, data_dir)
        header += f" Terms from: {', '.join(books)} ({len(names)} codes)."

        if args.type:
            for want in args.type:
                if not any(want in code_body(code) for code in names):
                    die(f"unknown category '{want}': no code of "
                        f"{', '.join(books)} contains it")
            chosen = {code: name for code, name in names.items()
                      if any(want in code_body(code) for want in args.type)}
        else:
            chosen = {code: name for code, name in names.items()
                      if top_type(code) in DEFAULT_TYPES}
        short = sorted({n for n in chosen.values() if len(n) < MIN_TERM})
        if args.type:
            chosen = {code: name for code, name in chosen.items()
                      if len(name) >= MIN_TERM}
        table = term_table(chosen)
        if not table:
            die("no terms: no name of the chosen types has "
                f"{MIN_TERM} characters or more; use --term")

        matches = {}
        for row in unlinked(lines, pattern(term for term, _ in table.values())):
            # a few characters match across cases without lowercasing alike
            if row[1].lower() not in table:
                continue
            found.append(row)
            if not kept(row):
                continue
            term, codes = table[row[1].lower()]
            if args.type:
                for code in sorted(codes):
                    matches.setdefault((chosen[code], code), []).append(row)
            else:
                matches.setdefault((term, tuple(sorted(codes))), []).append(row)

        if args.type:
            for (name, code), rows in sorted(matches.items(),
                                             key=lambda kv: -len(kv[1])):
                groups.append((f"### {name}  ->  {code}   ({len(rows)})", rows))
        else:
            limit = 12
            cut = [r for r in truncated(lines, names) if kept(r)]
            flagged = []
            for (term, codes), rows in matches.items():
                stem = term.lower().rstrip("s").rstrip("'").rstrip("’")
                common = term.lower() in COMMON_WORDS or stem in COMMON_WORDS
                flagged.append((common, term, codes, rows))
            for common, term, codes, rows in sorted(
                    flagged, key=lambda g: (g[0], -len(g[3]))):
                key = codes[0] if len(codes) == 1 else "AMBIG:" + ",".join(codes)
                tag = " [COMMON-WORD: verify mundane vs mechanic]" if common else ""
                groups.append(
                    (f"### '{term}' -> {key}  ({len(rows)} occ){tag}", rows))

    total = sum(1 for r in found if kept(r))
    header += f" Unlinked: {total} occurrences."
    if skip:
        header += (f" Left out: {len(found) - total} in "
                   f"{', '.join(sorted(skip))}.")
    print(header)
    if short:
        print(f"Not searched (under {MIN_TERM} characters): "
              f"{', '.join(short)}; use --term")

    if not args.term and not args.type:
        print()
        banner(f"TRUNCATED / WRONG LINK CANDIDATES ({len(cut)})")
        show(cut, section_of, args.by_section, None,
             lambda row: f"L{row[0]}: {row[1]}")
        print()
        banner("MISSING PROPER-NOUN LINK CANDIDATES (grouped)")
    for heading, rows in groups:
        print("\n" + heading)
        show(rows, section_of, args.by_section, limit, occurrence)


if __name__ == "__main__":
    try:
        main()
        sys.stdout.flush()
    except BrokenPipeError:
        # the reader (`| head`) went away; keep the flush at exit quiet
        os.dup2(os.open(os.devnull, os.O_WRONLY), sys.stdout.fileno())
        sys.exit(1)
