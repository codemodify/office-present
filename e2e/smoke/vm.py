"""office-present's smoke in the desktop VM, run by goframework's
tools/pretry.py (its docstring says what `s` gives): the daemon, the
desktop UI in a real window, the terminal UI in a real terminal, the web
UI in Chromium, one set of decks for all of them, as a person uses them
in a first session: the title bar (New's themes, Open, Save and its hold,
Export's formats, Print's menu, Settings and Appearance, Undo, Redo,
From Beginning, Search, Advanced and Settings, right-aligned in that
order), a duplicated slide clicked and typed on, the real wheel turning
the slides and scrolling the slide sorter the right way, the icon-only ribbon's names, slides
(new, layout, duplicate), shapes (one drawn, typed on while selected,
Enter starting its editing), a chart, the show (F5 and From Beginning);
the terminal UI's and the page's opening, editing, saving, exporting and
showing. Every GUI picture checks that the window fits the screen and
keeps its first size. Fixtures beside this file: a PowerPoint deck
(LibreOffice's features.pptx) and the same as the native .xdeck
(talk.xdeck).

Run it with the rest of the gate:
    python3 ~/go/src/goframework.io/tools/pretry.py office-present
"""

import shutil
import time

APP = "office-present"
DAEMON_PORT, PAGE_PORT = 50210, 50211
PAGE = f"http://127.0.0.1:{PAGE_PORT}/"


# ---- helpers ----------------------------------------------------------------------

def node(s, gui, prefix, role=None, timeout=10):
    """The first object whose name starts with prefix (the title bar's
    buttons are named by their tooltips: "Open (Ctrl+O)")."""
    def found():
        for n in gui.tree():
            label = n["name"] or n.get("text") or ""
            if label.startswith(prefix) and (role is None or n["role"] == role) and "showing" in n["states"]:
                return n
        return None
    return s.wait(f"{gui.name}'s {prefix!r}", found, timeout=timeout)


def click(gui, n):
    """A click in the middle of an object, as a hand does."""
    x, y, w, h = n["box"]
    gui.click(x + w // 2, y + h // 2)


def hold(s, gui, n, seconds=0.9):
    """A press held on an object (the title bar's Save: held, Save As)."""
    w = gui.window()
    s.session.msg(f"[con_id={w['id']}] focus")
    x, y, bw, bh = n["box"]
    cx, cy = w["client"][:2]
    pointer = s.pointer()
    pointer.move(cx + x + bw // 2 - 4, cy + y + bh // 2)
    time.sleep(0.15)
    pointer.move(cx + x + bw // 2, cy + y + bh // 2)
    time.sleep(0.3)
    pointer.button(True)
    time.sleep(seconds)
    pointer.button(False)
    time.sleep(0.2)


def ribbon_tabs_fit(s, gui, expected):
    """The ribbon's tabs on the accessibility tree with their whole titles
    and boxes no narrower than the words (5 px a character and the
    padding): "Ho…" was a tab too narrow for its title (the owner,
    2026-11-15; the headless tests check the looks at 1x to 2x)."""
    tabs = {n["name"]: n["box"] for n in gui.tree() if n["role"] == "page tab" and "showing" in n["states"]}
    missing = [e for e in expected if e not in tabs]
    s.check(not missing, "ribbon tabs not on the tree with their whole titles", (missing, sorted(tabs)))
    narrow = [(e, tabs[e][2]) for e in expected if e in tabs and tabs[e][2] < 5 * len(e) + 16]
    s.check(not narrow, "ribbon tabs narrower than their titles", narrow)


def no_window_menu(s, gui, what):
    """No window has the caption's window-menu button (the owner,
    2026-11-15: no app shows it; desktop-ui names it "Window Menu")."""
    found = [n["box"] for n in gui.tree() if (n["name"] or "") == "Window Menu"]
    s.check(not found, f"{what}: a window menu button", found)


def pick_file(s, gui, title, path, button=None):
    """The file dialog titled title (the toolkit's, in this session): the
    path typed into its Path field (emptied first), then the dialog's
    button (Open, Save), or Return when button is None. Returns whether
    the dialog went."""
    node(s, gui, title, role="grouping")
    no_window_menu(s, gui, f"the {title} dialog")
    field = node(s, gui, "Path", role="entry")
    click(gui, field)
    gui.key("End")
    for _ in range(len(field.get("text") or "") + 2):
        gui.key("BackSpace")
    gui.type(str(path))
    s.wait("the path in the field", lambda: (node(s, gui, "Path", role="entry").get("text") or "") == str(path), timeout=5,
           seen=lambda: node(s, gui, "Path", role="entry").get("text"))
    if button:
        click(gui, button_in(s, gui, button, title))
    else:
        gui.key("Return")
    try:
        s.wait(f"the {title} dialog gone", lambda: not gui.find(title, role="grouping"), timeout=8)
        return True
    except AssertionError:
        gui.dump(f"stuck-{title}")
        gui.shot(f"stuck-{title.replace(' ', '-')}", may_grow=True)
        if button:
            gui.key("Escape")
            raise
        return False


def tab_shown(s, gui, title, timeout=15):
    """A tab of the window titled title, selected."""
    return s.wait(f"the tab {title!r} shown", lambda: [n for n in gui.find(title, role="page tab") if "selected" in n["states"]],
                  timeout=timeout, seen=lambda: [n["name"] for n in gui.tree() if n["role"] == "page tab"])


def menu_item(s, gui, prefix):
    """A row of an open menu: by name, whatever its role."""
    def found():
        for n in gui.tree():
            if (n["name"] or "").startswith(prefix) and n["role"] in ("menu item", "check menu item", "radio menu item", "list item", "push button", "button") \
                    and "showing" in n["states"]:
                return n
        return None
    return s.wait(f"the menu's {prefix!r}", found, timeout=8,
                  seen=lambda: [(n["role"], n["name"]) for n in gui.tree() if "menu" in n["role"]][:30])


def fits_or_resize(s, gui):
    """After the first picture's check: a window larger than the screen is
    made the screen's size, as a person would, so the steps after it test
    the rest; its new size is the one later pictures keep."""
    w = gui.window()
    if w["frame"][2] > s.screen[0] or w["frame"][3] > s.screen[1]:
        s.session.msg(f"[con_id={w['id']}] resize set width {s.screen[0]} px height {s.screen[1]} px")
        s.session.msg(f"[con_id={w['id']}] move position 0 0")
        s.wait("the window within the screen", lambda: gui.window()["frame"][3] <= s.screen[1] and gui.window()["frame"][2] <= s.screen[0])
        time.sleep(0.5)
        gui.first = gui.size()
        s.note(f"gui: made {gui.first[0]}x{gui.first[1]} to fit the screen")


def inside(n, box):
    x, y, w, h = box
    return x <= n["box"][0] < x + w and y <= n["box"][1] < y + h


def button_in(s, gui, name, grouping):
    """The button named name inside the dialog (grouping) titled grouping."""
    def found():
        frame = [n for n in gui.tree() if n["role"] == "grouping" and n["name"] == grouping]
        if not frame:
            return None
        return next((n for n in gui.tree() if n["name"] == name and n["role"] in ("button", "push button") and inside(n, frame[0]["box"])), None)
    return s.wait(f"{grouping}'s {name!r}", found, timeout=8)


# the title bar's buttons from the left, all at the right before the
# caption's (the owner, 2026-11-15)
TITLE_BAR = ("New presentation from a template", "Open", "Save (Ctrl+S); hold to save as", "Export", "Print",
             "Undo", "Redo", "From Beginning", "Search commands", "Advanced", "Settings")


def title_bar_order(s, gui, names):
    """The title bar's buttons in the order named, all in its right part."""
    found = []
    for prefix in names:
        hits = [n for n in gui.tree() if (n["name"] or "").startswith(prefix) and n["box"][1] < 40 and "showing" in n["states"]]
        s.check(hits, "not in the title bar", prefix)
        found.append((prefix, hits[0]["box"][0]))
    xs = [x for _, x in found]
    s.check(xs == sorted(xs), "the title bar's buttons out of order", found)
    width = gui.window()["client"][2]
    s.check(xs[0] > width * 0.4, f"the title bar's buttons are not at the right ({width} wide)", found)


def errors_shown(gui):
    """Words of an error the window shows: a toast's, Go names or the
    edit refused (the owner, 2026-11-15)."""
    return [n["name"] for n in gui.tree() if any(w in (n["name"] or "") for w in ("same id", "github.com", "Couldn't"))]


def rows_moved(before, after):
    """How far a picture's content moved up between two pictures of one
    place (positive: up, as a scroll down moves it), by the rows that are
    not one flat colour matching best."""
    w = before.width
    row = lambda f, y: bytes(f.rgba[y * w * 4:(y + 1) * w * 4])
    a = [row(before, y) for y in range(before.height)]
    b = [row(after, y) for y in range(after.height)]
    flat = lambda r: r == r[:4] * (len(r) // 4)
    best, moved = 0, 0
    for dy in range(-before.height // 2, before.height // 2):
        hits = sum(1 for y in range(len(b)) if 0 <= y + dy < len(a) and not flat(b[y]) and b[y] == a[y + dy])
        if hits > best:
            best, moved = hits, dy
    return moved, best


def region(s, gui, n):
    """A picture of an object's box, on the screen."""
    w = gui.window()
    cx, cy = w["client"][:2]
    x, y, bw, bh = n["box"]
    return s.session.shot().crop(cx + x, cy + y, cx + x + bw, cy + y + bh)


def wheel_over(s, gui, n, notches):
    """The real wheel, the pointer over an object."""
    w = gui.window()
    s.session.msg(f"[con_id={w['id']}] focus")
    x, y, bw, bh = n["box"]
    cx, cy = w["client"][:2]
    pointer = s.pointer()
    pointer.move(cx + x + bw // 2, cy + y + bh // 2)
    time.sleep(0.2)
    pointer.wheel(notches)
    time.sleep(0.6)


def slide_panel(gui):
    return next((n for n in gui.tree() if n["role"] == "panel" and n["name"] == "Slide"), None)


def shapes(gui):
    """The shapes of the slide shown, as a screen reader names them
    ("title placeholder: Q3"): the groupings in the slide's panel."""
    tree = gui.tree()
    panel = next((n for n in tree if n["role"] == "panel" and n["name"] == "Slide"), None)
    if panel is None:
        return []
    # a chart is an image with its type, title and data (the gate's fix of 2026-11-15)
    return [n for n in tree if n["role"] in ("grouping", "image") and inside(n, panel["box"]) and "showing" in n["states"]]


def shape_names(gui):
    return [n["name"] for n in shapes(gui)]


def slides(gui):
    """The slides' thumbnails: "Slide 1", "Slide 2", ..."""
    return [n["name"] for n in gui.tree() if n["role"] == "list item" and n["name"].startswith("Slide ")]


def status(gui):
    return [n["name"] for n in gui.tree() if n["role"] == "label" and n["box"][1] > gui.size()[1] - 40]


def wui_labels(s, page, what):
    """The page's shapes as it names them, into the report (what a failed
    typing step saw)."""
    s.note(f"web {what}: " + str(page.eval("[...document.querySelectorAll('#stage .shape')].map(e => e.className + ' = ' + e.getAttribute('aria-label'))"))[:400])


def show_key(s, gui, key):
    """A key pressed in the show's window (focused first)."""
    w = show_window(s, gui)
    if w:
        s.session.msg(f"[con_id={w['id']}] focus")
        time.sleep(0.2)
    s.wtype_args(["-k", key])


def show_window(s, gui):
    """The slide show's window: a second window of the program."""
    windows = gui.windows()
    return windows[1] if len(windows) > 1 else None


# ---- the smoke ---------------------------------------------------------------------

def smoke(s):
    me = s.home("me")
    docs = me.folder / "Documents"
    docs.mkdir(parents=True, exist_ok=True)
    for fixture in ("features.pptx", "talk.xdeck"):
        shutil.copy(s.smoke / fixture, docs / fixture)
    downloads = me.folder / "Downloads"
    gui = tui = page = None

    with s.step("daemon starts in an empty home", critical=True):
        s.program("daemon", f"{APP}d", home=me)
        s.wait_port(DAEMON_PORT, timeout=30)
    with s.step("web UI's server starts", critical=True):
        s.program("wui-server", f"{APP}-wui", home=me)
        s.wait_port(PAGE_PORT)

    # -- the desktop UI ---------------------------------------------------------------
    with s.step("GUI: opens a blank presentation", critical=True, timeout=90):
        gui = s.gui("gui", f"{APP}-gui", home=me)
        s.wait("the slide", lambda: slide_panel(gui) and shapes(gui), timeout=30)
        tab_shown(s, gui, "Presentation 1")
        gui.dump("main")
    with s.step("GUI: the first window is within the screen"):
        try:
            gui.shot("main")
        finally:
            fits_or_resize(s, gui)
    with s.step("GUI: the title bar's buttons, each named, at the right in their order"):
        title_bar_order(s, gui, TITLE_BAR)
        no_window_menu(s, gui, "the main window")
        ribbon_tabs_fit(s, gui, ("Home", "Insert", "Design", "Transitions", "Animations", "Slide Show", "View"))
        advanced = node(s, gui, "Advanced", role="toggle button")
        s.check(advanced["name"] == "Advanced", "Advanced's accessible name", advanced["name"])
    with s.step("GUI: the icon-only ribbon's buttons each have a name (their tooltip)"):
        ribbon = node(s, gui, "Ribbon", role="tool bar")
        rx, ry, rw, rh = ribbon["box"]
        unnamed = [n["box"] for n in gui.tree() if n["role"] in ("button", "toggle button", "push button")
                   and ry <= n["box"][1] < ry + rh and not (n["name"] or "").strip()]
        s.check(not unnamed, "ribbon buttons with no name", unnamed)
        target = node(s, gui, "New slide", role="button")
        pointer = s.pointer()
        w = gui.window()
        pointer.move(w["client"][0] + target["box"][0] + 18, w["client"][1] + target["box"][1] + 18)
        # the tip is on the accessibility tree as a tool tip (goframework R250)
        s.wait("New slide's tooltip", lambda: [n for n in gui.tree() if n["role"] == "tool tip" and "New slide" in (n["name"] or "")], timeout=6)
        gui.shot("tooltip")
        pointer.move(w["client"][0] + 700, w["client"][1] + 400)

    with s.step("GUI: a click on the title placeholder and typing fill it"):
        title = node(s, gui, "title placeholder", role="grouping")
        click(gui, title)
        time.sleep(0.3)
        gui.type("Gate deck")
        s.wait("the title typed", lambda: any("Gate deck" in n for n in shape_names(gui)), seen=lambda: shape_names(gui))
        gui.key("Escape")
        gui.shot("typed")
    with s.step("GUI: New slide adds a slide"):
        before = len(slides(gui))
        gui.press("New slide", role="button")
        s.wait("one slide more", lambda: len(slides(gui)) == before + 1, seen=lambda: slides(gui))
    with s.step("GUI: Layout picks another layout"):
        gui.press("Layout", role="button")  # its action (goframework R240)
        row = menu_item(s, gui, "Two Content")
        gui.shot("layout-menu")
        click(gui, row)
        s.wait("the status bar says Two Content", lambda: "Two Content" in status(gui), seen=lambda: status(gui))
    with s.step("GUI: Duplicate slide"):
        before = len(slides(gui))
        gui.press("Duplicate slide", role="button")
        s.wait("one slide more", lambda: len(slides(gui)) == before + 1, seen=lambda: slides(gui))
    with s.step("GUI: the duplicate, clicked and typed on, takes the typing (no error)"):
        # its original's thumbnail, then the duplicate's: going between them
        # sent the shown slide as the one left (the owner, 2026-11-15)
        thumbs = [n for n in gui.tree() if n["role"] == "list item" and n["name"].startswith("Slide ")]
        dup = len(thumbs)
        click(gui, thumbs[dup - 2])
        time.sleep(0.4)
        click(gui, [n for n in gui.tree() if n["role"] == "list item" and n["name"].startswith(f"Slide {dup}")][0])
        time.sleep(0.4)
        title = node(s, gui, "title placeholder", role="grouping")
        click(gui, title)
        time.sleep(0.3)
        gui.type("Copied")
        try:
            s.wait("the duplicate's title typed", lambda: any("Copied" in n for n in shape_names(gui)), timeout=6,
                   seen=lambda: shape_names(gui))
            time.sleep(0.8)
            s.check(not errors_shown(gui), "an error shown", errors_shown(gui))
            s.wait("the thumbnail named by its new title", lambda: [t for t in slides(gui) if t.startswith(f"Slide {dup}") and "Copied" in t],
                   timeout=6, seen=lambda: slides(gui))
        finally:
            gui.shot("duplicate-typed")
            gui.key("Escape")
            gui.key("Escape")
    with s.step("GUI: Shapes › Rectangle draws one, typing on it while selected types into it"):
        before = len(shapes(gui))
        gui.press("Shapes", role="button")  # its action (goframework R240)
        rect = menu_item(s, gui, "Rectangle")
        gui.shot("shapes-menu")
        click(gui, rect)
        s.wait("a shape more", lambda: len(shapes(gui)) == before + 1, seen=lambda: shape_names(gui))
        gui.type("Boxed words")
        try:
            s.wait("the words typed in the new shape", lambda: any("Boxed words" in n for n in shape_names(gui)), timeout=5,
                   seen=lambda: shape_names(gui))
        finally:
            gui.shot("shape")
            gui.key("Escape")
    with s.step("GUI: Enter on a shape selected by a click starts editing it"):
        before = len(shapes(gui))
        gui.press("Shapes", role="button")  # its action (goframework R240)
        click(gui, menu_item(s, gui, "Oval"))
        s.wait("the oval", lambda: len(shapes(gui)) == before + 1, seen=lambda: shape_names(gui))
        panel = slide_panel(gui)
        gui.click(panel["box"][0] + 260, panel["box"][1] + 40)  # the slide's empty top: nothing selected
        time.sleep(0.3)
        oval = next(n for n in shapes(gui) if "ellipse" in n["name"])
        click(gui, oval)
        s.wait("the oval selected", lambda: [n for n in shapes(gui) if "ellipse" in n["name"] and "selected" in n["states"]], timeout=5,
               seen=lambda: [(n["name"], n["states"]) for n in shapes(gui)])
        gui.key("Return")
        time.sleep(0.3)
        gui.type("Entered")
        try:
            s.wait("Enter then typing put words in the oval", lambda: any("ellipse" in n and "Entered" in n for n in shape_names(gui)), timeout=5,
                   seen=lambda: shape_names(gui))
        finally:
            gui.shot("enter-on-clicked-shape")
            gui.key("Escape")
            gui.key("Escape")
    with s.step("GUI: Enter on a shape selected by Tab starts editing it"):
        panel = slide_panel(gui)
        gui.click(panel["box"][0] + 260, panel["box"][1] + 40)
        time.sleep(0.3)
        gui.key("Tab")
        s.wait("a shape selected", lambda: [n for n in shapes(gui) if "selected" in n["states"]], timeout=5,
               seen=lambda: [(n["name"], n["states"]) for n in shapes(gui)])
        gui.key("Return")
        time.sleep(0.3)
        gui.type("Tabbed")
        try:
            s.wait("Enter then typing put words in the shape", lambda: any("Tabbed" in n for n in shape_names(gui)), timeout=5,
                   seen=lambda: shape_names(gui))
        finally:
            gui.shot("enter-on-tabbed-shape")
            gui.key("Escape")
            gui.key("Escape")
    with s.step("GUI: Insert › Chart › Column chart"):
        before = len(shapes(gui))
        gui.press("Insert", role="page tab")
        gui.press("Chart", role="button")  # its action (goframework R240)
        row = menu_item(s, gui, "Column")
        gui.shot("chart-menu")
        click(gui, row)
        s.wait("a chart on the slide", lambda: len(shapes(gui)) == before + 1, seen=lambda: shape_names(gui))
        gui.shot("chart")
        gui.key("Escape")
    with s.step("GUI: Undo in the title bar takes the chart back, Redo makes it again"):
        count = len(shapes(gui))
        gui.press("Undo (Ctrl+Z)")
        s.wait("taken back", lambda: len(shapes(gui)) == count - 1, seen=lambda: shape_names(gui))
        gui.press("Redo (Ctrl+Y)")
        s.wait("made again", lambda: len(shapes(gui)) == count, seen=lambda: shape_names(gui))
    with s.step("GUI: From Beginning in the title bar shows the slides full screen, Escape ends it"):
        gui.press("From Beginning (F5)")
        show = s.wait("the show's window", lambda: show_window(s, gui), timeout=10)
        s.wait("full screen", lambda: show_window(s, gui) and show_window(s, gui)["frame"][2:] == list(s.screen), timeout=8,
               seen=lambda: [w["frame"] for w in gui.windows()])
        gui.shot("show", window=show_window(s, gui), may_grow=True)
        show_key(s, gui, "Escape")
        s.wait("the show ended", lambda: len(gui.windows()) == 1, timeout=8)
    with s.step("GUI: F5 starts the show too"):
        gui.focus()
        gui.key("F5")
        s.wait("the show's window", lambda: show_window(s, gui), timeout=10)
        show_key(s, gui, "Escape")
        s.wait("the show ended", lambda: len(gui.windows()) == 1, timeout=8)
    with s.step("GUI: Save on a new presentation asks for a name (Save As)"):
        click(gui, node(s, gui, "Save (Ctrl+S)"))
        node(s, gui, "Save As", role="grouping")
        start = node(s, gui, "Path", role="entry").get("text") or ""
        s.check(start.startswith(str(docs)), "Save As of a new file starts in ~/Documents (the owner, 2026-11-19)", start)
        s.check(pick_file(s, gui, "Save As", docs / "gate.xdeck"), "the Save As dialog did not take the path typed on Return")
        s.wait_file(docs / "gate.xdeck")
        tab_shown(s, gui, "gate.xdeck")

    with s.step("GUI: New's menu lists the themes; Harbour makes a presentation"):
        tabs = len([n for n in gui.tree() if n["role"] == "page tab" and n["box"][1] < 75])
        gui.press("New presentation from a template", exact=False)  # a MenuButton's action (goframework R240)
        harbour = menu_item(s, gui, "Harbour")
        gui.dump("new-menu")
        gui.shot("new-menu")
        s.check(gui.find("Blank presentation", exact=False), "Blank presentation in New's menu")
        click(gui, harbour)
        s.wait("a tab more", lambda: len([n for n in gui.tree() if n["role"] == "page tab" and n["box"][1] < 75]) == tabs + 1, timeout=10)
        s.wait("the theme's slides", lambda: len(slides(gui)) >= 2, seen=lambda: slides(gui))
        gui.shot("from-template")
    with s.step("GUI: Return in the file dialog's Path field opens the file typed"):
        click(gui, node(s, gui, "Open (Ctrl+O)"))
        if not pick_file(s, gui, "Open", docs / "features.pptx"):
            what = [n["name"] for n in gui.tree() if (n["name"] or "").startswith("Cannot open")]
            click(gui, button_in(s, gui, "Cancel", "Open"))
            s.wait("the dialog canceled", lambda: not gui.find("Open", role="grouping"), timeout=8)
            raise AssertionError(f"Return read the file's path as a folder: {what[:1]}")
        tab_shown(s, gui, "features.pptx")
    with s.step("GUI: Open a PowerPoint deck"):
        if not gui.find("features.pptx", role="page tab"):
            click(gui, node(s, gui, "Open (Ctrl+O)"))
            s.check(pick_file(s, gui, "Open", docs / "features.pptx"), "the Open dialog did not take the path typed on Return")
        tab_shown(s, gui, "features.pptx")
        s.wait("its slides", lambda: len(slides(gui)) >= 4, seen=lambda: slides(gui))
    with s.step("GUI: the wheel over the slide shows the next slide, up the previous (a real wheel)"):
        def shown():
            for name in status(gui):
                if name.startswith("Slide ") and " of " in name:
                    return int(name.split()[1])
            return 0
        click(gui, [n for n in gui.tree() if n["role"] == "list item" and n["name"].startswith("Slide 1")][0])
        s.wait("slide 1 shown", lambda: shown() == 1, timeout=5, seen=lambda: status(gui))
        panel = slide_panel(gui)
        wheel_over(s, gui, panel, 1)
        s.wait("slide 2 shown", lambda: shown() == 2, timeout=5, seen=lambda: status(gui))
        gui.shot("slide-wheel")
        wheel_over(s, gui, panel, -1)
        s.wait("slide 1 again", lambda: shown() == 1, timeout=5, seen=lambda: status(gui))
    with s.step("GUI: the wheel down scrolls the slide sorter down, up back up (a real wheel)"):
        gui.press("View", role="page tab")
        gui.press("Slide Sorter", role="toggle button", exact=False)
        sorter = node(s, gui, "Slide sorter", role="list")
        before = region(s, gui, sorter)
        wheel_over(s, gui, sorter, 2)
        down = region(s, gui, sorter)
        moved, rows = rows_moved(before, down)
        s.check(moved > 0, "the wheel down did not move the slides up (scroll down)", (moved, rows))
        wheel_over(s, gui, sorter, -2)
        back, rows = rows_moved(down, region(s, gui, sorter))
        s.check(back < 0, "the wheel up did not scroll back up", (back, rows))
        s.note(f"GUI: two wheel notches scroll the sorter {moved} pixels")
        # 60 a notch, a notch exactly one since goframework R277 (it was 1.5)
        s.check(abs(moved - 120) <= 4, "two notches did not scroll the sorter 120 pixels", moved)
        gui.shot("sorter")
        gui.press("Normal", role="toggle button", exact=False)
        s.wait("the Normal view", lambda: slide_panel(gui), timeout=6)
        gui.press("Home", role="page tab")
        gui.shot("pptx")
    with s.step("GUI: a click on Save writes the PowerPoint deck in its own format"):
        before = (docs / "features.pptx").stat().st_mtime
        title = node(s, gui, "title placeholder", role="grouping")
        click(gui, title)
        time.sleep(0.3)
        gui.key("Return")  # editing the selected title (or the caret in it already)
        gui.key("End", mods=["ctrl"])
        gui.type(" saved")
        s.wait("typed", lambda: any("saved" in n for n in shape_names(gui)), seen=lambda: shape_names(gui))
        gui.key("Escape")
        click(gui, node(s, gui, "Save (Ctrl+S)"))
        s.wait("the .pptx written again", lambda: (docs / "features.pptx").stat().st_mtime > before, timeout=10)
    with s.step("GUI: Save held is Save As"):
        hold(s, gui, node(s, gui, "Save (Ctrl+S)"))
        s.check(pick_file(s, gui, "Save As", docs / "features-copy.xdeck"), "the Save As dialog did not take the path typed on Return")
        s.wait_file(docs / "features-copy.xdeck")
        tab_shown(s, gui, "features-copy.xdeck")
    with s.step("GUI: Open the native .xdeck"):
        click(gui, node(s, gui, "Open (Ctrl+O)"))
        s.check(pick_file(s, gui, "Open", docs / "talk.xdeck"), "the Open dialog did not take the path typed on Return")
        tab_shown(s, gui, "talk.xdeck")
        s.wait("its slides", lambda: len(slides(gui)) >= 4, seen=lambda: slides(gui))
    with s.step("GUI: Export's menu lists the formats; PDF writes a PDF"):
        gui.press("Export a copy", exact=False)  # a MenuButton's action (goframework R240)
        pdf = menu_item(s, gui, "PDF")
        gui.dump("export-menu")
        gui.shot("export-menu")
        s.check(gui.find("PowerPoint", exact=False), "a PowerPoint row in Export's menu", [n["name"] for n in gui.tree() if "menu" in n["role"]])
        click(gui, pdf)
        s.check(pick_file(s, gui, "Export as PDF", docs / "talk.pdf"), "the Export as PDF dialog did not take the path typed on Return")
        s.wait("talk.pdf written, a PDF", lambda: (docs / "talk.pdf").exists() and (docs / "talk.pdf").stat().st_size > 1000
               and (docs / "talk.pdf").read_bytes()[:5] == b"%PDF-", timeout=20)
    with s.step("GUI: Print's menu; its slides row prints (the print sink writes a PDF)"):
        gui.press("Print (Ctrl+P)", exact=False)  # a MenuButton's action (goframework R240)
        row = menu_item(s, gui, "Print slides")
        gui.dump("print-menu")
        gui.shot("print-menu")
        click(gui, row)
        # "print": "pdf" in smoke.json: the job goes to s.printed (goframework R243)
        printed = s.wait_printed(1, timeout=30)
        s.check(printed and printed[0].read_bytes()[:5] == b"%PDF-", "the printed job is a PDF", printed)

    with s.step("GUI: Settings › Appearance has Office XP, the default"):
        theme = me.folder / ".config" / APP / f"{APP}-gui-theme.json"
        gui.press("Settings")
        node(s, gui, "Settings", role="grouping")
        no_window_menu(s, gui, "Settings")
        gui.press("Appearance", role="page tab")
        time.sleep(0.5)
        gui.dump("appearance")
        gui.shot("appearance")
        s.check(not theme.exists(), "no theme file before a pick (the default is the app's own)")
        officexp = [n for n in gui.tree() if (n["name"] or "").startswith("Office XP") and n["role"] in ("table row", "list item", "radio button")]
        s.check(officexp, "Office XP in the themes' list", [n["name"] for n in gui.tree() if n["role"] == "table row"][:30])
        light = [n for n in officexp if {"selected", "checked"} & set(n["states"])]
        s.check(light, "Office XP chosen (goframework's officexp, the office apps' default since 2026-11-16)", [(n["name"], n["states"]) for n in officexp])
        if not [n for n in light if "showing" in n["states"]]:
            s.note("GUI: Appearance's list does not show the chosen theme (Office XP is scrolled out of view)")
    with s.step("GUI: Settings closes"):
        click(gui, button_in(s, gui, "Close", "Settings"))
        s.wait("Settings gone", lambda: not gui.find("Settings", role="grouping"))
    with s.step("GUI: Search in the title bar finds a command"):
        gui.press("Search commands (Alt+Q)")
        time.sleep(0.4)
        gui.type("duplicate")
        s.wait("Duplicate slide listed", lambda: len(gui.find("Duplicate slide", exact=False)) > 1, timeout=5)
        gui.shot("search")
        gui.key("Escape")
    with s.step("GUI: Advanced shows the full ribbon, and back"):
        before = {n["name"] for n in gui.tree() if n["role"] in ("button", "toggle button")}
        gui.press("Advanced", role="toggle button")
        s.wait("more ribbon buttons", lambda: len({n["name"] for n in gui.tree() if n["role"] in ("button", "toggle button")}) > len(before), timeout=8)
        gui.shot("advanced")
        gui.press("Advanced", role="toggle button")
        s.wait("the Basic ribbon again", lambda: len({n["name"] for n in gui.tree() if n["role"] in ("button", "toggle button")}) <= len(before), timeout=8)

    # -- the terminal UI --------------------------------------------------------------
    with s.step("TUI: opens the native .xdeck in a terminal"):
        tui = s.terminal("tui", [f"{APP}-tui", "--open", str(docs / "talk.xdeck")], home=me)
        s.wait("the deck on the screen", lambda: "talk.xdeck" in tui.screen_text() and "Home" in tui.screen_text(), timeout=20,
               seen=lambda: tui.screen_text()[-600:])
        tui.shot("main", may_grow=True)
    with s.step("TUI: Tab, typing and Ctrl+S save it"):
        before = (docs / "talk.xdeck").stat().st_mtime
        tui.key("Tab")
        time.sleep(0.3)
        tui.type("From the terminal")
        s.wait("on the screen", lambda: "From the terminal" in tui.screen_text(), timeout=10, seen=lambda: tui.screen_text()[:900])
        tui.key("Escape")
        tui.key("s", mods=["ctrl"])
        s.wait("the .xdeck written", lambda: (docs / "talk.xdeck").stat().st_mtime > before, timeout=10)
        tui.shot("saved", may_grow=True)
    with s.step("TUI: F5 shows the slides, Escape ends the show"):
        tui.key("F5")
        s.wait("the show", lambda: "Slide 1/" in tui.screen_text(), timeout=10, seen=lambda: tui.screen_text()[-600:])
        tui.shot("show", may_grow=True)
        tui.key("Escape")
        s.wait("the slides again", lambda: "talk.xdeck" in tui.screen_text(), timeout=10)
    with s.step("TUI: Alt+F drops the File menu (the GUI's rows); Export › PDF writes it"):
        tui.key("f", mods=["alt"])
        s.wait("the File menu", lambda: all(w in tui.screen_text() for w in ("Open…", "Save as…", "Export", "Settings…")), timeout=8,
               seen=lambda: tui.screen_text()[:600])
        s.check("← Present" not in tui.screen_text(), "no backstage")
        tui.shot("file-menu", may_grow=True)
        for _ in range(4):  # New, Open…, Save, Save as…, Export
            tui.key("Down")
        tui.key("Right")
        s.wait("Export's formats", lambda: "PDF (.pdf)…" in tui.screen_text() and "Handouts" in tui.screen_text(), timeout=8)
        tui.key("Return")
        s.wait("the name asked", lambda: "talk.pdf" in tui.screen_text(), timeout=8, seen=lambda: tui.screen_text()[-800:])
        (docs / "talk.pdf").unlink(missing_ok=True)
        tui.key("Return")
        s.wait("talk.pdf written", lambda: (docs / "talk.pdf").exists() and (docs / "talk.pdf").stat().st_size > 1000, timeout=20)
        tui.shot("exported", may_grow=True)

    with s.step("TUI: the GUI title bar's tools in the tab row (Undo Redo Present Search Advanced Settings ×), no key hints; Ctrl+P's Print writes a PDF"):
        text = tui.screen_text()
        s.check("Undo Redo Present Search Advanced Settings ×" in text or "↶ ↷ ▶ Search Adv ⚙ ×" in text, "the title bar's tools in the tab row (their short forms in a narrow terminal)", text[:500])
        s.check("Quit" not in text and "F10 Ribbon" not in text and "Alt+Q search" not in text, "no key hints (the GUI has none)", text[-400:])
        tui.key("p", mods=["ctrl"])
        s.wait("Print: the PDF a viewer prints", lambda: "Export as PDF…" in tui.screen_text() and "no printer" in tui.screen_text(), timeout=8,
               seen=lambda: tui.screen_text()[-800:])
        tui.shot("print", may_grow=True)
        tui.key("Escape")
        s.wait("Print closed", lambda: "Export as PDF…" not in tui.screen_text(), timeout=8)
        tui.shot("tools", may_grow=True)
    # -- the web UI -------------------------------------------------------------------
    with s.step("web: the page shows the decks open"):
        page = s.browser().open(PAGE, 1280, 800)
        page.wait("the stage and the open decks", "document.querySelectorAll('#stage .shape').length > 0 && document.querySelectorAll('#sessions option').length >= 2",
                  timeout=15)
        page.shot("main")
    with s.step("web: Tab selects a shape, typing types into it"):
        page.eval("document.activeElement?.blur()")
        page.key("Tab")
        page.wait("a shape selected", "document.querySelectorAll('#stage .shape.selected').length === 1")
        page.type("Web words")
        page.key("Escape")
        wui_labels(s, page, "typing")
        page.wait("typed", "[...document.querySelectorAll('#stage .shape')].some(e => (e.getAttribute('aria-label') || '').includes('Web words'))")
        page.key("Escape")
    with s.step("web: Enter on a selected shape starts editing it"):
        page.key("Tab")
        page.wait("a shape selected", "document.querySelectorAll('#stage .shape.selected').length === 1")
        page.key("Enter")
        page.type("Entered")
        page.key("Escape")
        wui_labels(s, page, "enter")
        page.wait("typed", "[...document.querySelectorAll('#stage .shape')].some(e => (e.getAttribute('aria-label') || '').includes('Entered')) || document.querySelector('#stage').innerText.includes('Entered')")
        page.key("Escape")
        page.key("Escape")
    with s.step("web: light by default, no first-run note, the title bar's buttons"):
        s.check(page.eval("document.documentElement.dataset.theme") == "light", "light until a theme is picked",
                page.eval("document.documentElement.dataset.theme"))
        s.check(not page.eval("document.body.innerText.includes('This is the simple view')"), "no first-run note")
        quick = page.eval("[...document.querySelectorAll('#quick button')].map(b => b.textContent)")
        s.check(quick == ["New ▾", "Open", "Save", "Export ▾", "Print ▾", "Undo", "Redo"], "the title bar's buttons, the GUI's order", quick)
        search = page.eval("[document.querySelector('#searchButton').textContent, document.querySelector('#searchButton').title]")
        s.check(search == ["Search", "Search commands (Alt+Q)"], "Search as the GUI's button (its key in the tip alone)", search)
    with s.step("web: Alt+F drops the File menu, the GUI's rows (no backstage)"):
        page.key("f", modifiers=1)
        page.wait("the File menu", "!!document.querySelector('.om-menu')")
        rows = page.eval("[...document.querySelectorAll('.om-menu li[role=menuitem] .om-text > span:first-child')].map(e => e.textContent)")
        s.check(rows == ["New", "Open…", "Save", "Save as…", "Export", "Print", "Settings…"], "File's rows", rows)
        s.check(not page.eval("!!document.querySelector('#backstage')"), "no backstage")
        page.shot("file-menu")
        page.key("Escape")
        page.wait("the menu closed", "!document.querySelector('.om-menu')")
    with s.step("web: File › Save as… writes the native .xdeck"):
        target = docs / "from-web.xdeck"
        page.click("#file-tab")
        page.wait("the File menu", "!!document.querySelector('.om-menu')")
        page.eval("[...document.querySelectorAll('.om-menu li')].find(l => l.textContent.startsWith('Save as…')).id = 'gate-saveas'")
        page.click("#gate-saveas")  # returns once the prompt shows (goframework R249)
        page.answer(str(target))
        s.wait_file(target)
    with s.step("web: File › Export › PDF downloads a PDF"):
        page.b.send("Browser.setDownloadBehavior", {"behavior": "allow", "downloadPath": str(downloads)})
        page.click("#file-tab")
        page.wait("the File menu", "!!document.querySelector('.om-menu')")
        page.eval("[...document.querySelectorAll('.om-menu li')].find(l => l.textContent.startsWith('Export')).click()")
        page.wait("Export's formats", "document.querySelectorAll('.om-menu').length === 2")
        page.eval("[...document.querySelectorAll('.om-menu')[1].querySelectorAll('li')].find(l => l.textContent.startsWith('PDF')).click()")
        s.wait("a PDF downloaded", lambda: [p for p in downloads.glob("*.pdf") if p.stat().st_size > 1000], timeout=20,
               seen=lambda: [p.name for p in downloads.iterdir()])
        page.shot("exported")
    with s.step("web: Settings has General and Appearance; Dark applies at once"):
        page.click("#settingsButton")
        page.wait("Settings", "!!document.querySelector('dialog#settings[open]')")
        tabs = page.eval("[...document.querySelectorAll('#settings [role=tab]')].map(b => b.textContent)")
        s.check(tabs == ["General", "Appearance"], "Settings' pages", tabs)
        s.check(page.eval("!!document.querySelector('#settingsAdvanced') && !!document.querySelector('#settingsPresenter')"), "Advanced and the presenter view")
        page.eval("document.querySelectorAll('#settings [role=tab]')[1].click()")
        page.eval("document.querySelector('#settings input[value=dark]').click()")
        page.wait("dark", "document.documentElement.dataset.theme === 'dark'")
        page.shot("settings-dark")
        themes = page.eval("[...document.querySelectorAll('#settings input[name=om-theme]')].map(r => r.value)")
        s.check(themes == ["light", "dark"], "Appearance: Light and Dark only (no 'As the system')", themes)
        page.eval("document.querySelector('#settings input[value=light]').click()")
        page.eval("document.querySelector('#settings').close()")
        page.wait("Settings closed", "!document.querySelector('dialog#settings')")
    with s.step("web: the classic menu bar (Settings, in Advanced): a menu by a click and by Alt+H"):
        s.check(page.eval("document.querySelector('#menubar').hidden"), "no menu bar until it is asked for")
        page.click("#settingsButton")
        page.wait("Settings", "!!document.querySelector('dialog#settings[open] #settingsMenuBar')")
        page.eval("for (const id of ['settingsAdvanced', 'settingsMenuBar']) { const b = document.getElementById(id); if (!b.checked) b.click(); }")
        page.eval("document.querySelector('#settings').close()")
        page.wait("the menu bar", "!document.querySelector('#menubar').hidden")
        titles = page.eval("[...document.querySelectorAll('#menubar button')].map(b => b.textContent)")
        s.check(titles == ["Home", "Insert", "Design", "Transitions", "Animations", "Slide Show", "View"], "a menu per tab", titles)
        page.click("#menubar button")
        page.wait("Home's menu", "!!document.querySelector('.om-menu')")
        rows = page.eval("[...document.querySelectorAll('.om-menu li[role^=menuitem]')].map(l => l.textContent)")
        s.check(any(r.startswith("New slide") for r in rows) and any(r.startswith("Font…") for r in rows), "Home's rows (a box as 'Font…')", rows)
        s.check(len([r for r in rows if r.startswith("New slide")]) == 1 and any(r.startswith("Layouts") for r in rows),
                "New slide once, then Layouts (the GUI's words)", rows)
        s.check(any(r.startswith("Cut") for r in rows) and any(r.startswith("Copy") for r in rows), "Clipboard's Cut and Copy", rows)
        page.shot("menubar")
        page.key("Escape")
        page.wait("the menu closed", "!document.querySelector('.om-menu')")
        page.key("h", modifiers=1, code="KeyH")
        page.wait("Alt+H opened Home's menu", "!!document.querySelector('.om-menu') && [...document.querySelectorAll('.om-menu li')].some(l => l.textContent.startsWith('Duplicate'))")
        page.key("Escape")
        page.wait("the menu closed", "!document.querySelector('.om-menu')")
        page.click("#settingsButton")
        page.wait("Settings", "!!document.querySelector('dialog#settings[open] #settingsMenuBar')")
        page.eval("for (const id of ['settingsMenuBar', 'settingsAdvanced']) { const b = document.getElementById(id); if (b.checked) b.click(); }")
        page.eval("document.querySelector('#settings').close()")
        page.wait("the menu bar gone with Basic", "document.querySelector('#menubar').hidden")
    with s.step("web: Alt+Q's search finds a command in a list"):
        page.key("q", modifiers=1)
        page.wait("the search", "!!document.querySelector('dialog#search[open] input')")
        page.eval("(() => { const i = document.querySelector('dialog#search input'); i.value = 'dupl'; i.dispatchEvent(new Event('input')); })()")
        page.wait("Duplicate slide found", "[...document.querySelectorAll('dialog#search [role=option]')].some(o => o.textContent.startsWith('Duplicate slide'))")
        page.eval("(() => { const i = document.querySelector('dialog#search input'); i.value = 'set up'; i.dispatchEvent(new Event('input')); })()")
        page.wait("the registry's commands (Set Up Slide Show)", "[...document.querySelectorAll('dialog#search [role=option]')].some(o => o.textContent.startsWith('Set Up Slide Show'))")
        page.shot("search")
        page.eval("document.querySelector('dialog#search').close()")
    with s.step("web: key tips (Alt alone, F10): the tabs' letters, then a tab's controls, as the GUI's"):
        page.eval("document.activeElement?.blur()")
        page.key("Alt", modifiers=1, code="AltLeft")
        tips = "[...document.querySelectorAll('.keytip')].map(b => b.textContent)"
        page.wait("the tabs' key tips", f"{tips}.join(' ') === 'H N G S W'")
        page.shot("keytips")
        page.key("n")
        page.wait("Insert's controls' tips", f"['T', 'P', 'SH', 'CH', 'X', 'RB'].every(t => {tips}.includes(t)) && document.querySelector('[data-tab=insert]').getAttribute('aria-selected') === 'true'")
        page.shot("keytips-insert")
        page.key("Escape")
        page.wait("back to the tabs' tips", f"{tips}.includes('H') && !{tips}.includes('CH')")
        page.key("Escape")
        page.wait("no tips", f"{tips}.length === 0")
        before = page.eval("document.querySelectorAll('#rail .thumb').length")
        page.key("F10", code="F10")
        page.wait("F10's tips", f"{tips}.includes('H')")
        page.key("h")
        page.wait("Home's tips (Clipboard's Cut and Copy, Layouts)", f"['V', 'X', 'C', 'I', 'E', 'L'].every(t => {tips}.includes(t))")
        page.key("i")
        page.wait("H I made a new slide", f"document.querySelectorAll('#rail .thumb').length === {before} + 1 && {tips}.length === 0")
    with s.step("web: Home's Cut takes the selected shape away, Undo brings it back"):
        page.eval("document.activeElement?.blur()")
        drawn = page.eval("document.querySelectorAll('#stage .shape').length")
        page.eval("(() => { const e = document.querySelector('#ribbon select[data-id=\"home.shapes\"]'); e.value = 'rect'; e.dispatchEvent(new Event('change')); })()")
        page.wait("a rectangle drawn, selected", f"document.querySelectorAll('#stage .shape').length === {drawn} + 1 && document.querySelectorAll('#stage .shape.selected').length === 1")
        page.click("#ribbon [data-id='home.cut']")
        page.wait("the rectangle cut", f"document.querySelectorAll('#stage .shape').length === {drawn}")
        page.key("z", modifiers=2)
        page.wait("Undo brought it back", f"document.querySelectorAll('#stage .shape').length === {drawn} + 1")
        page.key("Escape")
    with s.step("web: Slide Show › Set Up Slide Show and Presenter View (the GUI's); the show starts in the presenter view, V switches"):
        page.click("[data-tab=slideshow]")
        page.wait("Slide Show's controls", "!!document.querySelector('#ribbon [data-id=\"slideshow.setup\"]') && !!document.querySelector('#ribbon [data-id=\"slideshow.presenter\"]')")
        page.click("#ribbon [data-id='slideshow.setup']")
        page.wait("Set Up Slide Show", "!!document.querySelector('dialog#setup[open] #setupPresenter')")
        page.shot("setup")
        page.eval("document.querySelector('#setupPresenter').click()")
        page.eval("[...document.querySelectorAll('dialog#setup .om-buttons button')].find(b => b.textContent === 'OK').click()")
        page.wait("Presenter View on", "document.querySelector('#ribbon [data-id=\"slideshow.presenter\"]').getAttribute('aria-pressed') === 'true'")
        page.click("#present")
        page.wait("the show in the presenter view", "!document.querySelector('#show').hidden && !document.querySelector('#presenter').hidden && document.querySelector('#presenter').innerText.includes('Slide 1 of')", timeout=15)
        page.shot("show-presenter")
        page.key("v")
        page.wait("V: the audience's slide", "document.querySelector('#presenter').hidden && !!document.querySelector('#show img')")
        page.key("Escape")
        page.wait("the show ended", "document.querySelector('#show').hidden")
        page.click("[data-tab=slideshow]")
        page.click("#ribbon [data-id='slideshow.presenter']")
        page.wait("Presenter View off", "document.querySelector('#ribbon [data-id=\"slideshow.presenter\"]').getAttribute('aria-pressed') === 'false'")
        page.click("[data-tab=home]")
    with s.step("web: Present shows the slides, Escape ends the show"):
        page.click("#present")
        page.wait("the show", "!document.querySelector('#show').hidden")
        page.shot("show")
        page.key("Escape")
        page.wait("the show ended", "document.querySelector('#show').hidden")
    with s.step("web: no console error or uncaught exception all along"):
        page.check_errors()
    with s.step("TUI: Ctrl+C does not quit (terminal-only keys gone); Alt+X quits, the daemon and page go on"):
        tui.key("c", mods=("ctrl",))
        time.sleep(0.5)
        s.check(tui.alive() and tui.windows(), "Ctrl+C does not quit")
        tui.key("x", mods=("alt",))
        s.wait("the terminal UI ended", lambda: not tui.alive() or not tui.windows(), timeout=10)
        page.wait("the page still serves the decks", "document.querySelectorAll('#sessions option').length >= 1", timeout=10)

    with s.step("GUI: closing the window asks about the unsaved changes, or closes"):
        close = next(n for n in gui.tree() if n["name"] == "Close" and n["role"] == "button" and n["box"][1] < 40)
        click(gui, close)
        def asked_or_closed():
            if not gui.alive():
                return True
            try:
                return gui.find("Yes", role="button") or gui.find("Save", exact=False)
            except Exception:  # it ended while its tree was read: closed
                return not gui.alive()
        s.wait("asked, or closed", asked_or_closed, timeout=8)
        try:
            if gui.alive():
                gui.shot("close-asks", window="all")
        except Exception:  # it closed as the picture was taken (nothing unsaved)
            s.check(not gui.alive(), "the close picture failed with the window still there")
