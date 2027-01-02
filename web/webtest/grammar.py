# grammar.py tests the optional grammar model of the web version in Chrome
# (web/server/static/grammar.js). Run it with ../../webtest.sh grammar,
# which starts a throwaway server with the test user; run by hand it takes:
#
#   python grammar.py BASE_URL OUT_DIR
#
# It checks that:
#
#   - a browser that cannot run the model is told so in the settings page,
#     and one that can sees the caution and the switch, off
#   - turning it on downloads the model, turning it off stops that, and
#     the next time only the pieces still missing are fetched
#   - a mistake only the model finds is marked, and a right sentence isn't
#   - a second tab uses the first one's model, and takes over when the
#     first is closed
#   - off stops it at once, and Delete the download empties the storage
#
# With OFFICELITE_GRAMMAR_MODEL naming a model pack (a desktop install's
# grammar-model folder), the pieces come from its model.gguf instead of
# Hugging Face. Screenshots go to OUT_DIR/grammar/. The app draws on a
# canvas, so the settings page is driven by position.

import io
import os
import re
import shutil
import sys
import time

from PIL import Image
from playwright.sync_api import sync_playwright

USER, PASSWORD = "tester", "Webtest-pass-1"
SIZE = {"width": 1280, "height": 1400}  # tall, so the settings page fits
SWITCH, SWITCH_OFF, SWITCH_ON = (507, 853), (507, 879), (507, 903)
WRONG = "I want buy a new car tomorrow."  # no rule finds the missing "to"
RIGHT = "We walked to the park this morning."
MODEL_WAIT = 120  # seconds: to download from a local file, load and read


class Test:
    """Test is one run: a browser profile of its own, and the results."""

    def __init__(self, ctx, base, out):
        self.ctx, self.base, self.out = ctx, base, out
        self.failed = 0
        self.ranges = []  # the start of each piece asked for

    def check(self, what, ok, detail=""):
        """check prints a result and counts a failure."""
        print(f"  {'ok  ' if ok else 'FAIL'} {what}{'' if ok else ': ' + str(detail)}", flush=True)
        self.failed += not ok

    def serve_model(self, path):
        """serve_model answers for Hugging Face with the model at path."""

        def answer(route):
            first, last = map(int, re.fullmatch(r"bytes=(\d+)-(\d+)", route.request.headers["range"]).groups())
            self.ranges.append(first)
            with open(path, "rb") as f:
                f.seek(first)
                body = f.read(last - first + 1)
            route.fulfill(status=206, body=body, headers={"Access-Control-Allow-Origin": "*", "Content-Type": "application/octet-stream"})

        self.ctx.route("https://huggingface.co/**", answer)

    def login(self):
        """login signs in, and picks Light if asked."""
        pg = self.ctx.pages[0]
        pg.goto(self.base + "/login")
        pg.fill("input[name=username]", USER)
        pg.fill("input[name=password]", PASSWORD)
        pg.click("#sign-in")
        pg.wait_for_load_state("networkidle")
        ask = pg.locator(".appearance-ask")
        if ask.count():
            ask.get_by_text("Light", exact=True).first.click()
            pg.wait_for_timeout(500)
        return pg

    def open_word(self, pg):
        """open_word starts WordLite in tab pg."""
        pg.goto(self.base + "/word")
        pg.wait_for_selector("#status", state="detached", timeout=60000)
        pg.wait_for_timeout(1500)

    def settings(self, pg, name):
        """settings opens the settings page and takes its picture."""
        pg.mouse.click(640, 500)
        pg.keyboard.press("Control+,")
        pg.wait_for_timeout(700)
        self.shot(pg, name)

    def close_settings(self, pg):
        """close_settings goes back to the document."""
        pg.mouse.click(30, 66)
        pg.wait_for_timeout(500)

    def switch(self, pg, choice):
        """switch picks Off or On in the settings page's list."""
        pg.mouse.click(*SWITCH)
        pg.wait_for_timeout(400)
        pg.mouse.click(*choice)

    def shot(self, pg, name):
        """shot saves a screenshot."""
        pg.screenshot(path=os.path.join(self.out, name + ".png"))

    def state(self, pg):
        """state is grammar.js's state."""
        return pg.evaluate("() => ({...officewebGrammar.state})")

    def wait_state(self, pg, ready, seconds):
        """wait_state waits until ready(state). (Playwright's own
        wait_for_function needs eval, which the site's policy forbids.)"""
        end = time.time() + seconds
        while not ready(st := self.state(pg)):
            if time.time() > end:
                raise TimeoutError(f"grammar.js stayed at {st}")
            pg.wait_for_timeout(100)

    def marks(self, pg):
        """marks counts the blue pixels (grammar underlines) on the page."""
        im = Image.open(io.BytesIO(pg.screenshot())).convert("RGB").crop((230, 170, 1040, 1300))
        return sum(n for n, (r, g, b) in im.getcolors(1 << 24) if b > 170 and r < 110 and b - r > 90)

    def wait_marks(self, pg, seconds=MODEL_WAIT):
        """wait_marks waits for an underline and returns the seconds taken,
        or None."""
        start = time.time()
        while time.time() - start < seconds:
            if self.marks(pg):
                return time.time() - start
            pg.wait_for_timeout(250)
        return None

    def type_new(self, pg, text):
        """type_new replaces the document's text."""
        pg.mouse.click(640, 500)
        pg.keyboard.press("Control+a")
        pg.keyboard.press("Delete")
        pg.keyboard.type(text + " ", delay=15)

    def run(self):
        """run does the checks in the order listed at the top."""
        pg = self.login()

        old = self.ctx.new_page()
        old.add_init_script("WebAssembly.validate = () => false")
        self.open_word(old)
        self.settings(old, "1-not-supported")
        st = self.state(old)
        self.check("an old browser is not supported, with a reason", not st["supported"] and "newer browser" in st["why"], st)
        old.close()

        self.open_word(pg)
        self.settings(pg, "2-supported")
        st = self.state(pg)
        self.check("Chrome is supported, and it is off", st["supported"] and not st["on"] and not st["kept"], st)
        self.check("nothing is fetched while it is off", not self.ranges, self.ranges)

        self.switch(pg, SWITCH_ON)
        self.wait_state(pg, lambda s: s["done"] > 60e6, MODEL_WAIT)
        self.shot(pg, "3-downloading")
        self.switch(pg, SWITCH_OFF)
        self.wait_state(pg, lambda s: not s["downloading"], 10)
        pg.wait_for_timeout(500)
        st, before = self.state(pg), len(self.ranges)
        self.check("off stops the download and keeps what came", st["kept"] and not st["on"] and not st["downloaded"] and not st["error"], st)
        self.shot(pg, "4-stopped")
        self.switch(pg, SWITCH_ON)
        self.wait_state(pg, lambda s: s["downloaded"], MODEL_WAIT)
        again = len(self.ranges) - before
        pieces = pg.evaluate("Math.ceil(officewebGrammar.state.done / (16 << 20))")
        self.check("the download goes on from there", 0 < again < pieces, f"{again} of {pieces} pieces fetched again")

        self.close_settings(pg)
        self.type_new(pg, RIGHT)
        self.type_new(pg, WRONG)
        took = self.wait_marks(pg)
        self.check("the model marks a missing word", took is not None, "no mark")
        self.shot(pg, "5-marked")
        self.type_new(pg, RIGHT)
        pg.wait_for_timeout(4000)
        self.check("it leaves a right sentence alone", not self.marks(pg), "marked")
        self.settings(pg, "6-in-use")
        self.close_settings(pg)

        two = self.ctx.new_page()
        self.open_word(two)
        held = two.evaluate("navigator.locks.query().then(q => [q.held, q.pending].map(l => l.filter(x => x.name === 'officelite-grammar-model').length))")
        self.check("one tab runs the model, the other waits its turn", held == [1, 1], held)
        self.type_new(two, WRONG)
        self.check("the second tab gets marks", self.wait_marks(two) is not None, "no mark")
        pg.close()
        self.type_new(two, "She are interested on learning more about it. " + WRONG.replace("car", "boat"))
        self.type_new(two, WRONG.replace("car", "house"))
        self.check("and takes over when the first is closed", self.wait_marks(two) is not None, "no mark")

        self.settings(two, "7-taken-over")
        self.switch(two, SWITCH_OFF)
        two.wait_for_timeout(1500)
        self.close_settings(two)
        self.check("off takes its marks away", not self.marks(two), "still marked")
        self.settings(two, "8-off")
        two.evaluate("officewebGrammar.remove()")
        two.wait_for_timeout(1000)
        left = two.evaluate("navigator.storage.getDirectory().then(async d => { const n = []; for await (const k of d.keys()) n.push(k); return n })")
        self.check("deleting empties the storage", left == [] and not self.state(two)["kept"], left)
        self.shot(two, "9-deleted")


def main():
    """main runs the test in a fresh browser profile."""
    if len(sys.argv) != 3:
        sys.exit("usage: grammar.py BASE_URL OUT_DIR")
    base, out = sys.argv[1], os.path.join(sys.argv[2], "grammar")
    os.makedirs(out, exist_ok=True)
    profile = os.path.join(out, "profile")
    shutil.rmtree(profile, ignore_errors=True)
    pack = os.environ.get("OFFICELITE_GRAMMAR_MODEL")
    with sync_playwright() as p:
        ctx = p.chromium.launch_persistent_context(profile, executable_path=os.environ.get("WEBTEST_CHROME") or None, viewport=SIZE)
        ctx.on("weberror", lambda e: print("  page error:", e.error, flush=True))
        t = Test(ctx, base, out)
        if pack:
            t.serve_model(os.path.join(pack, "model.gguf"))
        print("\n== grammar ==", flush=True)
        try:
            t.run()
        except Exception as e:  # a wait that ran out: a failure, not a crash
            t.check("session", False, e)
            for i, pg in enumerate(ctx.pages):
                t.shot(pg, f"failed-{i}")
                print("  state:", t.state(pg), flush=True)
        ctx.close()
    shutil.rmtree(profile, ignore_errors=True)  # the model is in it
    print(f"  grammar: {t.failed} failed; screenshots in {out}", flush=True)
    sys.exit(1 if t.failed else 0)


if __name__ == "__main__":
    main()
