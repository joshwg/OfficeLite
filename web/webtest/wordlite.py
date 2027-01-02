# wordlite.py drives the web version of WordLite in Chrome, as a person
# would, and checks the result. Run it with ../../webtest.sh, which starts
# a throwaway server with the test user; run by hand it takes:
#
#   python wordlite.py BASE_URL OUT_DIR MODE [MODE...]
#
# MODE "desktop" is a 1280×800 window used with the mouse and keyboard,
# making this document:
#
#   - typed text; a paragraph's style set with Ctrl+1, then changed in the
#     ribbon's Styles list
#   - characters, a word and a range styled (bold, italic, underline, a
#     bigger size), a paragraph centered
#   - text typed with formatting turned on (bold, underline)
#   - deleting: Backspace, Ctrl+Backspace (a word), Delete, a selection
#   - cut and paste inside the document (the formatting kept) and paste of
#     text copied in another program (Ctrl+V)
#   - three pictures, with Square, Top and bottom and Behind text wrapping
#     (the picture's context menu ▸ Size and Position ▸ Text Wrapping;
#     Esc closes that dialog)
#   - two columns (Layout ▸ Columns)
#
# then saves it to the cloud files (File ▸ Save As), reads the .docx back
# through the server's API and checks each step in it, and opens the saved
# file again.
#
# MODE "tablet" is an iPad's 820×1180 touch screen, used for what a tablet
# is for: typing, styling a word chosen with a long press (Bold tapped
# with the long press menu still open), deleting,
# pasting from the long press menu (Paste and Keep Text Only), saving,
# then looking through the saved file with a swipe and a pinch.
#
# MODE "phone" is a 390×844 phone, which the apps refuse: it checks they
# say so instead of starting.
# A screenshot of every step goes to OUT_DIR/MODE/. The app
# draws everything on a canvas, so it is driven by position: the positions
# here are the app's at these window sizes, and pictures are found on the
# screen by their colors.

import base64
import io
import os
import sys
import zipfile
import zlib
import struct
import xml.etree.ElementTree as ET

from PIL import Image
from playwright.sync_api import sync_playwright

USER, PASSWORD = "tester", "Webtest-pass-1"
W = "{http://schemas.openxmlformats.org/wordprocessingml/2006/main}"
WP = "{http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing}"

# The pictures: a solid color each, to find them on the screen.
PICTURES = {"magenta": (255, 0, 255), "cyan": (0, 200, 200), "orange": (255, 140, 0)}

# The modes' windows.
MODES = {
    "desktop": dict(viewport={"width": 1280, "height": 800}),
    "tablet": dict(viewport={"width": 820, "height": 1180}, device_scale_factor=1, is_mobile=True, has_touch=True),
    "phone": dict(viewport={"width": 390, "height": 844}, device_scale_factor=1, is_mobile=True, has_touch=True),
}

# Positions (CSS pixels) of the menu bar and ribbon controls, the same on
# the desktop and the tablet.
TAB = {"home": (173, 51), "insert": (240, 51), "layout": (307, 51)}
BOLD, ITALIC, UNDERLINE = (186, 114), (214, 114), (242, 114)
GROW_FONT = (383, 84)
STYLES_BOX = (812, 84)
INSERT_PICTURE = (268, 149)  # in the Insert menu
COLUMNS = (197, 95)  # Layout ribbon
TWO_COLUMNS = (223, 172)  # in the Columns menu
SAVE_AS_SAVE = (266, 518)  # the Save As page's Save button
APP_ASK_DARK = (808, 288)  # the first start's light-or-dark question's Dark (desktop)

# Size and Position… in the picture's context menu, from the menu's top
# left corner (the menu opens above the point when it doesn't fit below).
SIZE_AND_POSITION = (90, 196)


def png(rgb, w=160, h=100):
    """png returns a w×h PNG file of solid color rgb."""
    raw = b"".join(b"\x00" + bytes(rgb) * w for _ in range(h))

    def chunk(t, d):
        return struct.pack(">I", len(d)) + t + d + struct.pack(">I", zlib.crc32(t + d))

    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 2, 0, 0, 0))
            + chunk(b"IDAT", zlib.compress(raw)) + chunk(b"IEND", b""))


def changed(a, b):
    """changed returns the bounding box of the pixels that differ between
    screenshots a and b, or None."""
    from PIL import ImageChops
    return ImageChops.difference(a, b).getbbox()


def dimmed(before, after):
    """dimmed reports whether a dialog dims the window in screenshot after
    that wasn't over before: the gray beside the page darkened."""
    a, b = before.getpixel((100, 400)), after.getpixel((100, 400))
    return sum(b) < sum(a) - 30


class Failed(Exception):
    """Failed is a check that didn't hold."""


class Run:
    """Run is one mode's session: the page, its screenshots and results."""

    def __init__(self, browser, base, out, mode):
        self.base, self.mode = base, mode
        self.out = os.path.join(out, mode)
        os.makedirs(self.out, exist_ok=True)
        for f in os.listdir(self.out):
            os.remove(os.path.join(self.out, f))
        self.ctx = browser.new_context(**MODES[mode])
        self.pg = self.ctx.new_page()
        self.touch = mode != "desktop"
        self.cdp = self.ctx.new_cdp_session(self.pg) if self.touch else None
        self.shots = 0
        self.passed, self.failed = [], []
        self.errors = []
        self.pg.on("pageerror", lambda e: self.errors.append(str(e)))
        self.pics = {}
        for name, rgb in PICTURES.items():
            path = os.path.join(self.out, f"pic-{name}.png")
            with open(path, "wb") as f:
                f.write(png(rgb))
            self.pics[name] = path

    # ---- input ----

    def wait(self, ms=350):
        """wait gives the app time to draw."""
        self.pg.wait_for_timeout(ms)

    def tap(self, x, y, button="left"):
        """tap clicks at (x, y), or taps there on the touch screen."""
        if self.touch and button == "left":
            self.pg.touchscreen.tap(x, y)
        else:
            self.pg.mouse.move(x, y)  # hover first, as a hand would
            self.wait(120)
            self.pg.mouse.click(x, y, button=button)
        self.wait()

    def hold(self, x, y):
        """hold is a long press at (x, y) lifted without moving: on the
        touch screen the context menu, with the mouse a right click."""
        if not self.touch:
            self.tap(x, y, button="right")
            return
        self.cdp.send("Input.dispatchTouchEvent", {"type": "touchStart", "touchPoints": [{"x": x, "y": y}]})
        self.wait(800)
        self.cdp.send("Input.dispatchTouchEvent", {"type": "touchEnd", "touchPoints": []})
        self.wait()

    def keys(self, *keys):
        """keys presses each key (Playwright names, "Control+B")."""
        for k in keys:
            self.pg.keyboard.press(k)
        self.wait(150)

    def type(self, text):
        """type types text."""
        self.pg.keyboard.type(text, delay=10)
        self.wait(150)

    def shot(self, name):
        """shot saves a numbered screenshot and returns it as an Image."""
        self.shots += 1
        path = os.path.join(self.out, f"{self.shots:02d}-{name}.png")
        self.pg.screenshot(path=path)
        return Image.open(path).convert("RGB")

    def ribbon(self, tab):
        """ribbon shows tab's ribbon (or opens its menu)."""
        self.tap(*TAB[tab])
        self.wait(300)

    # ---- checks ----

    def check(self, name, ok, detail=""):
        """check records one result."""
        (self.passed if ok else self.failed).append(name + (f": {detail}" if detail and not ok else ""))
        print(f"  {'ok  ' if ok else 'FAIL'} {name}" + (f" — {detail}" if detail and not ok else ""), flush=True)

    def find(self, rgb, img=None):
        """find returns the bounding box of the pixels of color rgb on the
        screen, or None."""
        img = img or self.shot("find")
        w, h = img.size
        px = img.load()
        xs, ys = [], []
        for y in range(0, h, 2):
            for x in range(0, w, 2):
                p = px[x, y]
                if abs(p[0] - rgb[0]) < 8 and abs(p[1] - rgb[1]) < 8 and abs(p[2] - rgb[2]) < 8:
                    xs.append(x)
                    ys.append(y)
        if len(xs) < 20:
            return None
        return min(xs), min(ys), max(xs), max(ys)

    # ---- the session ----

    def login(self):
        """login signs in as the test user."""
        pg = self.pg
        pg.goto(self.base + "/login")
        pg.fill("input[name=username]", USER)
        pg.fill("input[name=password]", PASSWORD)
        pg.click("#sign-in")
        pg.wait_for_load_state("networkidle")

    def theme(self):
        """theme is the page's light or dark mode (theme.js)."""
        return self.pg.evaluate("() => document.documentElement.dataset.theme")

    def appearance(self):
        """appearance answers the first visit's light-or-dark question with
        Dark, checks the site turns dark, then picks Light on the Account
        page and checks it sticks over a reload, and that the account's
        mode reaches another browser (the rest of the run, and the app,
        are light)."""
        pg = self.pg
        ask = pg.locator(".appearance-ask")
        chosen = pg.evaluate("() => document.querySelector('script[data-account]').dataset.account")
        if chosen:
            # An earlier mode of this run chose for the (shared) account:
            # no question, and Dark is picked on the Account page instead.
            self.check("not asked once the account has a mode", ask.count() == 0, "asked")
            pg.goto(self.base + "/account")
            pg.check("input[name=appearance][value=dark]")
            pg.wait_for_timeout(500)  # the PUT
            pg.goto(self.base + "/")
        else:
            self.check("first visit asks light or dark", ask.count() == 1, "no question")
        if chosen:
            pass  # Dark already, from the Account page
        elif self.mode == "desktop":
            # Straight on to WordLite without answering: the app asks, and
            # its answer goes to the account through the page.
            self.open_word()
            self.shot("app-asks")
            self.tap(*APP_ASK_DARK)
            self.wait(1500)
            self.shot("app-chose-dark")
            got = pg.evaluate("() => fetch('/api/appearance').then(r => r.json())")
            self.check("Dark in the app goes to the account", got.get("mode") == "dark", str(got))
            pg.goto(self.base + "/")
        elif ask.count():
            pg.click(".appearance-ask button[data-mode=dark]")
        self.shot("asked-dark")
        self.check("Dark makes the site dark", self.theme() == "dark", self.theme())
        pg.goto(self.base + "/account")
        self.check("Account page shows Dark chosen", pg.is_checked("input[name=appearance][value=dark]"))
        self.check("no second question", pg.locator(".appearance-ask").count() == 0, "asked again")
        pg.check("input[name=appearance][value=light]")
        self.check("Light makes the site light", self.theme() == "light", self.theme())
        pg.reload()
        self.check("Light sticks over a reload", self.theme() == "light" and pg.is_checked("input[name=appearance][value=light]"), self.theme())
        # The mode is the account's: another browser (no localStorage of
        # its own) gets it on logging in, and isn't asked. Dark there, to
        # tell it from a default.
        pg.check("input[name=appearance][value=dark]")
        pg.wait_for_timeout(500)  # the PUT
        other = self.ctx.browser.new_context(**MODES[self.mode])
        opg = other.new_page()
        opg.goto(self.base + "/login")
        opg.fill("input[name=username]", USER)
        opg.fill("input[name=password]", PASSWORD)
        opg.click("#sign-in")
        opg.wait_for_load_state("networkidle")
        theme = opg.evaluate("() => document.documentElement.dataset.theme")
        self.check("another browser gets the account's mode", theme == "dark", theme)
        self.check("another browser isn't asked", opg.locator(".appearance-ask").count() == 0, "asked")
        other.close()
        pg.check("input[name=appearance][value=light]")  # the rest of the run is light
        pg.wait_for_timeout(500)

    def open_word(self, query=""):
        """open_word loads WordLite and waits for it to start."""
        self.pg.goto(self.base + "/word" + query)
        self.pg.wait_for_selector("#status", state="detached", timeout=90000)
        self.wait(2500)

    def doc_point(self):
        """doc_point is a point on the page below the text, to give the
        document the keyboard."""
        return (640, 700) if not self.touch else (410, 900)

    def run(self):
        """run makes the document, saves it and checks it."""
        print(f"\n== {self.mode} ==", flush=True)
        self.login()
        self.appearance()
        if self.mode == "phone":
            self.refused()
            self.ctx.close()
            return
        self.open_word()
        self.shot("started")
        self.tap(*self.doc_point())
        try:
            name = f"webtest-{self.mode}.docx"
            if self.touch:
                self.make_tablet_document()
                self.save(name)
                self.verify_tablet(self.fetch(name))
                self.view(name)
            else:
                self.make_document()
                self.save(name)
                self.verify(self.fetch(name))
                self.reopen(name)
        except Failed as e:
            self.check("session", False, str(e))
        except Exception as e:  # a step that couldn't run at all
            self.shot("error")
            self.check("session", False, f"{type(e).__name__}: {e}")
        self.check("no page errors", not self.errors, "; ".join(self.errors[:3]))
        self.ctx.close()

    def make_document(self):
        """make_document types and formats the test document."""
        # Paragraph 0: a title, styled with Ctrl+1, then changed to Title
        # in the Styles list.
        self.type("Webtest Report")
        self.keys("Control+1")
        self.shot("heading1")
        self.pick_style_title()
        self.keys("End", "Enter")

        # Paragraph 1: characters, a word and a range styled; centered.
        self.type("The quick brown fox jumps over the lazy dog.")
        self.keys("Home", "Shift+ArrowRight", "Shift+ArrowRight", "Shift+ArrowRight")
        self.ribbon("home")
        self.tap(*BOLD)  # "The": characters, from the ribbon
        self.keys("Home", "Control+ArrowRight", "Control+Shift+ArrowRight", "Control+i")  # "quick "
        self.keys("ArrowRight", "Control+Shift+ArrowRight", "Control+u")  # "brown "
        self.keys("End", "ArrowLeft")
        for _ in range(8):  # "lazy dog"
            self.keys("Shift+ArrowLeft")
        self.ribbon("home")
        self.tap(*GROW_FONT)
        self.keys("Control+e")
        self.shot("styled")

        # Paragraph 2: formatted text typed in.
        self.keys("End", "Enter")
        self.type("Plain then ")
        self.keys("Control+b")
        self.type("BOLDTYPED")
        self.keys("Control+b", "Control+u")
        self.type(" underlined")
        self.keys("Control+u")
        self.type(" plain again.")
        self.shot("typed-formatted")

        # Paragraph 3: deleting.
        self.keys("Enter")
        self.type("Keep this DELETEME text xyz")
        self.keys("Backspace", "Backspace", "Backspace", "Backspace")  # " xyz"
        self.keys("Control+ArrowLeft", "Control+Backspace")  # "DELETEME "
        self.keys("End", "Enter")
        self.type("REMOVE ALL OF THIS")
        self.keys("Shift+Home", "Delete", "Backspace")  # gone, and the paragraph too
        self.keys("Home", "Delete", "Control+z")  # deleted forward, then undone
        self.shot("deleted")

        # Paragraph 4: cut and paste in the document, keeping formatting.
        self.keys("End", "Enter")
        self.type("Alpha Beta Gamma")
        self.keys("Control+ArrowLeft", "Control+ArrowLeft", "Control+Shift+ArrowRight", "Control+b", "Control+x")
        self.keys("End")
        self.type(" ")
        self.keys("Control+v")
        self.wait(600)
        self.shot("cut-paste")

        # Paragraph 5: text copied in another program, pasted with Ctrl+V.
        self.keys("Enter")
        self.copy_elsewhere("FromOutside")
        self.tap(*self.doc_point())
        self.keys("Control+End", "Control+v")
        self.wait(600)
        self.shot("paste-outside")

        # Pictures, each in its own paragraph, wrapped three ways.
        for name, wrap in (("magenta", "square"), ("cyan", "topbottom"), ("orange", "behind")):
            self.keys("Control+End", "Enter")
            self.type(f"Picture {name} with {wrap} wrapping beside this text, which is long enough to wrap.")
            self.keys("Home")
            self.insert_picture(name)
            self.set_wrap(name, wrap)

        # Two columns.
        self.ribbon("layout")
        self.tap(*COLUMNS)
        self.tap(*TWO_COLUMNS)
        self.wait(600)
        self.shot("two-columns")

    def pick_style_title(self):
        """pick_style_title sets the caret's paragraph to Title in the
        ribbon's Styles list."""
        self.ribbon("home")
        self.tap(*STYLES_BOX)
        self.shot("styles-list")
        self.tap(768, 245)  # Title
        self.shot("title")

    def insert_picture(self, name):
        """insert_picture inserts picture name from the browser's file
        chooser (Insert ▸ Picture…)."""
        self.ribbon("insert")
        self.shot("insert-menu")
        with self.pg.expect_file_chooser(timeout=10000) as fc:
            self.tap(*INSERT_PICTURE)
        fc.value.set_files(self.pics[name])
        self.wait(1200)

    def set_wrap(self, name, wrap):
        """set_wrap opens picture name's context menu and sets its text
        wrapping in Size and Position ▸ Text Wrapping."""
        box = self.find(PICTURES[name], self.shot(f"picture-{name}"))
        if box is None:
            raise Failed(f"picture {name} isn't on the screen")
        x, y = box[0] + 12, box[1] + 12
        self.tap(x, y)  # select it, so that only the menu changes next
        before = self.shot(f"selected-{name}")
        if name == "magenta":  # the first picture: Esc closes the dialog
            self.size_and_position(x, y, before, name)
            self.keys("Escape")
            self.wait()
            self.check("Esc closes the picture's Layout dialog", not dimmed(before, self.shot("escaped")), "still open")
        self.size_and_position(x, y, before, name)
        self.tap(485, 140)  # Text Wrapping tab
        row = {"inline": 209, "square": 243, "tight": 277, "topbottom": 311, "behind": 345, "front": 379}[wrap]
        self.tap(395, row)
        self.shot(f"wrap-{name}")
        self.tap(410, 543)  # OK
        self.tap(*self.doc_point())
        self.shot(f"wrapped-{name}")

    def size_and_position(self, x, y, before, name):
        """size_and_position opens the Layout dialog of the picture at
        (x, y) from its context menu; before is the screen with it
        selected."""
        self.hold(x, y)
        menu = changed(before, self.shot(f"menu-{name}"))
        if menu is None:
            raise Failed(f"no context menu on picture {name}")
        self.tap(menu[0] + SIZE_AND_POSITION[0], menu[1] + SIZE_AND_POSITION[1])
        if not dimmed(before, self.shot(f"layout-{name}")):
            raise Failed(f"no Layout dialog for picture {name}")

    def copy_elsewhere(self, text):
        """copy_elsewhere puts text on the system clipboard as another
        program would (a copy in a page text box outside the app)."""
        self.pg.evaluate("""(t) => {
            const a = document.createElement('textarea');
            a.value = t; document.body.appendChild(a); a.select();
            document.execCommand('copy'); a.remove();
        }""", text)

    def save(self, name):
        """save saves the document to the cloud files as name (File ▸
        Save As)."""
        self.keys("Control+s")
        self.wait(800)
        self.shot("save-as")
        self.tap(*SAVE_AS_SAVE)
        dlg = self.pg.locator(".fd-back")
        dlg.wait_for(timeout=10000)
        self.pg.fill(".fd-name input", name)
        self.shot("save-dialog")
        self.pg.click(".fd-buttons button:text-is('Save')")
        self.pg.wait_for_selector(".fd-back", state="detached", timeout=10000)
        self.wait(2000)
        self.shot("saved")

    def fetch(self, name):
        """fetch reads cloud file name back through the server's API."""
        b64 = self.pg.evaluate("""async (n) => {
            const r = await fetch('/api/files/' + encodeURIComponent(n), {credentials: 'same-origin'});
            if (!r.ok) return 'ERR' + r.status;
            const b = new Uint8Array(await r.arrayBuffer());
            let s = ''; for (const c of b) s += String.fromCharCode(c);
            return btoa(s);
        }""", name)
        if b64.startswith("ERR"):
            raise Failed(f"couldn't read {name} back: HTTP {b64[3:]}")
        return base64.b64decode(b64)

    def parse(self, data):
        """parse returns the saved document's body and its paragraphs: each
        its style, alignment, text and runs (text, b, i, u, sz, drawing)."""
        z = zipfile.ZipFile(io.BytesIO(data))
        root = ET.fromstring(z.read("word/document.xml"))
        body = root.find(W + "body")
        paras = []
        for p in body.iter(W + "p"):
            ppr = p.find(W + "pPr")
            style = jc = None
            if ppr is not None:
                s = ppr.find(W + "pStyle")
                style = s.get(W + "val") if s is not None else None
                j = ppr.find(W + "jc")
                jc = j.get(W + "val") if j is not None else None
            runs = []
            for r in p.iter(W + "r"):
                t = "".join(x.text or "" for x in r.iter(W + "t"))
                rpr = r.find(W + "rPr")

                def on(tag):
                    e = rpr.find(W + tag) if rpr is not None else None
                    return e is not None and e.get(W + "val") not in ("0", "false", "none")
                sz = rpr.find(W + "sz") if rpr is not None else None
                runs.append(dict(text=t, b=on("b"), i=on("i"), u=on("u"),
                                 sz=int(sz.get(W + "val")) if sz is not None else None,
                                 drawing=r.find(".//" + W + "drawing")))
            paras.append(dict(style=style, jc=jc, runs=runs, text="".join(r["text"] for r in runs)))
        print("  saved document:", flush=True)
        for p in paras:
            print(f"    ¶ {p['text']!r}", flush=True)
        return body, paras

    def checker(self, paras):
        """checker returns helpers over paras: para(start) finds the
        paragraph starting so, styled(p, text, attr) reports whether every
        run of p holding text has attr, check(name, fn) records fn's
        (ok, detail)."""
        texts = [p["text"] for p in paras]

        def para(start):
            for p in paras:
                if p["text"].startswith(start):
                    return p
            raise Failed(f"no paragraph starting {start!r} in {texts}")

        def styled(p, text, attr):
            got = [r for r in p["runs"] if text in r["text"]]
            return bool(got) and all(r[attr] for r in got)

        def check(name, fn):
            try:
                ok, detail = fn()
            except Failed as e:
                ok, detail = False, str(e)
            self.check(name, ok, detail)
        return texts, para, styled, check

    def verify(self, data):
        """verify checks the desktop's saved document."""
        body, paras = self.parse(data)
        texts, para, styled, check = self.checker(paras)
        check("paragraph style changed to Title", lambda: (para("Webtest Report")["style"] == "Title", para("Webtest Report")["style"]))
        p1 = lambda: para("The quick")
        check("characters bold (ribbon)", lambda: (styled(p1(), "The", "b"), p1()["runs"]))
        check("word italic (Ctrl+I)", lambda: (styled(p1(), "quick", "i"), p1()["runs"]))
        check("word underlined (Ctrl+U)", lambda: (styled(p1(), "brown", "u"), p1()["runs"]))
        check("range bigger (Grow Font)", lambda: (any("lazy" in r["text"] and (r["sz"] or 22) > 22 for r in p1()["runs"]), p1()["runs"]))
        check("paragraph centered (Ctrl+E)", lambda: (p1()["jc"] == "center", p1()["jc"]))
        p2 = lambda: para("Plain then")
        check("typed bold text", lambda: (styled(p2(), "BOLDTYPED", "b") and not styled(p2(), "Plain", "b"), p2()["runs"]))
        check("typed underlined text", lambda: (styled(p2(), "underlined", "u") and not styled(p2(), "plain again", "u"), p2()["runs"]))
        check("deleted a word, characters and a selection", lambda: (
            "Keep this text" in texts and not any("DELETEME" in t or "xyz" in t or "REMOVE" in t for t in texts), texts))
        check("cut and paste moved the word", lambda: (para("Alpha")["text"].replace("  ", " ").strip() in ("Alpha Gamma Beta", "Alpha Gamma Beta "), para("Alpha")["text"]))
        check("pasted word kept its bold", lambda: (styled(para("Alpha"), "Beta", "b"), para("Alpha")["runs"]))
        check("Ctrl+V pasted text from another program", lambda: (any("FromOutside" in t for t in texts), texts))
        anchors = list(body.iter(WP + "anchor"))
        inlines = list(body.iter(WP + "inline"))
        wraps = [next((c.tag.replace(WP, "") for c in a if c.tag.startswith(WP + "wrap")), "") for a in anchors]
        behind = [a.get("behindDoc") for a in anchors]
        check("three pictures", lambda: (len(anchors) + len(inlines) == 3, f"{len(anchors)} anchored, {len(inlines)} inline"))
        check("square wrapping", lambda: ("wrapSquare" in wraps, wraps))
        check("top and bottom wrapping", lambda: ("wrapTopAndBottom" in wraps, wraps))
        check("behind text wrapping", lambda: (any(b in ("1", "true") for b in behind), behind))
        cols = [c.get(W + "num") for c in body.iter(W + "cols")]
        check("two columns", lambda: ("2" in cols, cols))

    # ---- the tablet ----

    def word_at(self, before):
        """word_at returns the middle of what changed on the screen since
        screenshot before: the word just typed."""
        after = self.shot("typed-word")
        # Only the page: the status bar's word count changes too.
        top, bottom = 160, after.height - 40
        box = changed(before.crop((0, top, before.width, bottom)), after.crop((0, top, after.width, bottom)))
        if box is None:
            raise Failed("typing changed nothing on the page")
        # Three quarters across: the change's left edge may be the caret's
        # old place, before the word.
        return box[0] + 3 * (box[2] - box[0]) // 4, top + (box[1] + box[3]) // 2

    def menu_at(self, before, after):
        """menu_at returns the top left corner of the context menu that
        opened between screenshots before and after: the rows and columns
        where many pixels changed (a selected word changes only a few)."""
        from PIL import ImageChops
        d = ImageChops.difference(before, after).convert("L").point(lambda v: 255 if v > 16 else 0)
        w, h = d.size
        px = d.load()
        rows = [y for y in range(h) if sum(1 for x in range(0, w, 2) if px[x, y]) > 50]
        cols = [x for x in range(w) if sum(1 for y in range(0, h, 2) if px[x, y]) > 50]
        if not rows or not cols:
            raise Failed("no context menu opened")
        return min(cols), min(rows)

    def menu_item(self, x, y, item):
        """menu_item long-presses at (x, y) and taps item in the context
        menu that opens."""
        before = self.shot("before-menu")
        self.hold(x, y)
        mx, my = self.menu_at(before, self.shot(f"menu-{item.lower().replace(' ', '-')}"))
        row = {"Cut": 19, "Copy": 47, "Paste": 75, "Paste Special": 103, "Keep Text Only": 131}[item]
        self.tap(mx + 40, my + row)

    def make_tablet_document(self):
        """make_tablet_document does what a tablet is for: typing, styling
        a word, deleting and pasting, by touch."""
        self.type("Tablet note")
        self.keys("Enter")
        self.type("Make this ")
        before = self.shot("before-word")
        self.type("strong")
        word = self.word_at(before)
        self.type(" and this plain.")

        # Style a word: a long press selects it and opens the menu; a tap
        # on the ribbon's Bold closes the menu and makes it bold.
        self.hold(*word)
        self.shot("word-held")
        self.tap(*BOLD)
        self.shot("bold")

        # Delete: Backspace, as the on-screen keyboard sends it.
        self.tap(*self.doc_point())
        self.keys("Control+End")
        self.type(" typo")
        for _ in range(5):
            self.keys("Backspace")
        self.shot("deleted")

        # Paste text from another app: the long press menu's Paste. When
        # the browser won't read the Clipboard it asks in its Paste box.
        self.keys("Enter")
        self.copy_elsewhere("TabletPaste")
        self.menu_item(*self.doc_point(), "Paste")
        self.paste_box()
        self.shot("pasted")

        # Paste without formatting: copy the bold word, paste as text only.
        self.keys("Control+End", "Enter")
        self.type("Plain copy: ")
        self.menu_item(*word, "Copy")
        self.menu_item(*self.doc_point(), "Keep Text Only")
        self.paste_box()
        self.shot("pasted-plain")

    def paste_box(self):
        """paste_box answers the page's Paste box, if it opened, with the
        browser's own paste (as touch and hold, then Paste would)."""
        self.wait(500)
        box = self.pg.locator(".paste-box textarea")
        if box.count() == 0:
            return
        self.shot("paste-box")
        box.focus()
        self.pg.keyboard.press("Control+v")
        self.pg.wait_for_selector(".paste-box", state="detached", timeout=5000)
        self.wait(600)

    def verify_tablet(self, data):
        """verify_tablet checks the tablet's saved document."""
        body, paras = self.parse(data)
        texts, para, styled, check = self.checker(paras)
        check("typed text", lambda: ("Tablet note" in texts, texts))
        p = lambda: para("Make this")
        check("long-pressed word made bold", lambda: (styled(p(), "strong", "b") and not styled(p(), "plain", "b"), p()["runs"]))
        check("deleted with Backspace", lambda: (not any("typo" in t for t in texts), texts))
        check("pasted from another app", lambda: (any("TabletPaste" in t for t in texts), texts))
        check("pasted without formatting", lambda: ("strong" in para("Plain copy")["text"] and not styled(para("Plain copy"), "strong", "b"), para("Plain copy")["runs"]))

    def view(self, name):
        """view opens the saved file and looks around it: a swipe to
        scroll, a pinch to zoom."""
        self.open_word("?open=" + name)
        start = self.shot("viewing")
        self.check("opened file shows text", changed(start, Image.new("RGB", start.size, "white")) is not None)
        cdp = self.cdp
        cdp.send("Input.dispatchTouchEvent", {"type": "touchStart", "touchPoints": [{"x": 410, "y": 900}]})
        for y in range(890, 400, -40):
            cdp.send("Input.dispatchTouchEvent", {"type": "touchMove", "touchPoints": [{"x": 410, "y": y}]})
            self.pg.wait_for_timeout(16)
        cdp.send("Input.dispatchTouchEvent", {"type": "touchEnd", "touchPoints": []})
        self.wait(1500)
        scrolled = self.shot("swiped")
        self.check("swipe scrolls", changed(start, scrolled) is not None)
        cdp.send("Input.dispatchTouchEvent", {"type": "touchStart", "touchPoints": [{"x": 360, "y": 600, "id": 1}, {"x": 460, "y": 600, "id": 2}]})
        for i in range(1, 11):
            cdp.send("Input.dispatchTouchEvent", {"type": "touchMove", "touchPoints": [{"x": 360 - 10 * i, "y": 600, "id": 1}, {"x": 460 + 10 * i, "y": 600, "id": 2}]})
            self.pg.wait_for_timeout(16)
        cdp.send("Input.dispatchTouchEvent", {"type": "touchEnd", "touchPoints": []})
        self.wait(800)
        self.check("pinch zooms", changed(scrolled, self.shot("pinched")) is not None)

    def refused(self):
        """refused checks that both apps decline to start on a phone, and
        that the site's pages warn phones (here the home page, where
        /login leads a logged-in user)."""
        for path, name in (("/word", "WordLite"), ("/excel", "ExcelLite")):
            self.pg.goto(self.base + path)
            self.wait(3000)
            msg = self.pg.locator("#too-small")
            text = msg.inner_text() if msg.count() else ""
            started = self.pg.evaluate("() => !!document.querySelector('canvas')")
            self.shot(name.lower())
            self.check(f"{name} says it doesn't work on phones", "doesn't work on phones" in text and not started, text or "it started")
        self.pg.goto(self.base + "/login")
        warn = self.pg.locator("#phone-warning")
        self.shot("login")
        self.check("site pages warn phones", warn.count() == 1, "no warning")

    def reopen(self, name):
        """reopen opens the saved file again from the cloud files."""
        self.open_word("?open=" + name)
        img = self.shot("reopened")
        found = [n for n, rgb in PICTURES.items() if self.find(rgb, img)]
        self.check("reopened file shows its pictures", len(found) >= 1, f"saw {found}")


def main():
    """main runs the modes named on the command line."""
    if len(sys.argv) < 4:
        sys.exit("usage: wordlite.py BASE_URL OUT_DIR MODE [MODE...]")
    base, out, modes = sys.argv[1], sys.argv[2], sys.argv[3:]
    chrome = os.environ.get("WEBTEST_CHROME") or None
    failed = 0
    with sync_playwright() as p:
        browser = p.chromium.launch(executable_path=chrome)
        for mode in modes:
            r = Run(browser, base, out, mode)
            r.run()
            print(f"  {mode}: {len(r.passed)} passed, {len(r.failed)} failed; screenshots in {r.out}", flush=True)
            failed += len(r.failed)
        browser.close()
    sys.exit(1 if failed else 0)


if __name__ == "__main__":
    main()
