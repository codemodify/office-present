"""office-present's smoke in the desktop VM, run by goframework's
tools/pretry.py (its docstring says what `s` gives): the daemon, the
desktop UI in a real window, the terminal UI in a real terminal, the web
UI in Chromium, one set of decks for all of them, as a person uses them
in a first session: the title bar (New's themes, Open, Save and its hold,
Export's formats, Print's menu, Settings and Appearance, Undo, Redo,
From Beginning, Search, Advanced), the icon-only ribbon's names, slides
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


def pick_file(s, gui, title, path, button=None):
    """The file dialog titled title (the toolkit's, in this session): the
    path typed into its Path field (emptied first), then the dialog's
    button (Open, Save), or Return when button is None. Returns whether
    the dialog went."""
    node(s, gui, title, role="grouping")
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


def answer_prompt(s, page, text):
    """Answers the page's window.prompt with text, once it shows."""
    def answered():
        try:
            page.send("Page.handleJavaScriptDialog", {"accept": True, "promptText": text}, timeout=3)
            return True
        except AssertionError:
            return False
    s.wait("the page's prompt answered", answered, timeout=10, every=0.3)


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


def slide_panel(gui):
    return next((n for n in gui.tree() if n["role"] == "panel" and n["name"] == "Slide"), None)


def shapes(gui):
    """The shapes of the slide shown, as a screen reader names them
    ("title placeholder: Q3"): the groupings in the slide's panel."""
    tree = gui.tree()
    panel = next((n for n in tree if n["role"] == "panel" and n["name"] == "Slide"), None)
    if panel is None:
        return []
    return [n for n in tree if n["role"] == "grouping" and inside(n, panel["box"]) and "showing" in n["states"]]


def shape_names(gui):
    return [n["name"] for n in shapes(gui)]


def slides(gui):
    """The slides' thumbnails: "Slide 1", "Slide 2", ..."""
    return [n["name"] for n in gui.tree() if n["role"] == "list item" and n["name"].startswith("Slide ")]


def status(gui):
    return [n["name"] for n in gui.tree() if n["role"] == "label" and n["box"][1] > gui.size()[1] - 40]


def page_click(page, selector):
    """A real press and release in the middle of the element (the page's
    shapes take mousedown, not click)."""
    box = page.eval(f"(() => {{ const r = document.querySelector({selector!r})?.getBoundingClientRect(); return r ? [r.x + r.width / 2, r.y + r.height / 2] : null; }})()")
    if not box:
        raise AssertionError(f"nothing matches {selector}")
    for kind in ("mousePressed", "mouseReleased"):
        page.send("Input.dispatchMouseEvent", {"type": kind, "x": box[0], "y": box[1], "button": "left", "clickCount": 1})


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
    with s.step("GUI: the title bar's buttons, each named"):
        missing = []
        for prefix in ("New presentation from a template", "Open", "Save (Ctrl+S); hold to save as", "Export", "Print", "Settings",
                       "Undo", "Redo", "From Beginning", "Search commands", "Advanced"):
            if not [n for n in gui.tree() if (n["name"] or "").startswith(prefix) and n["box"][1] < 40]:
                missing.append(prefix)
        s.check(not missing, "not in the title bar", missing)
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
        try:
            s.wait("New slide's tooltip", lambda: [n for n in gui.tree() if n["role"] in ("tool tip", "window")], timeout=4)
            gui.shot("tooltip")
        except AssertionError:
            s.note("GUI: no tooltip seen on the accessibility bus after hovering New slide (the names above are the tooltips' words)")
            gui.shot("tooltip-hover")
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
        click(gui, gui.find("Layout", role="button")[0])
        row = menu_item(s, gui, "Two Content")
        gui.shot("layout-menu")
        click(gui, row)
        s.wait("the status bar says Two Content", lambda: "Two Content" in status(gui), seen=lambda: status(gui))
    with s.step("GUI: Duplicate slide"):
        before = len(slides(gui))
        gui.press("Duplicate slide", role="button")
        s.wait("one slide more", lambda: len(slides(gui)) == before + 1, seen=lambda: slides(gui))
    with s.step("GUI: Shapes › Rectangle draws one, typing on it while selected types into it"):
        before = len(shapes(gui))
        click(gui, node(s, gui, "Shapes", role="button"))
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
        click(gui, node(s, gui, "Shapes", role="button"))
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
        click(gui, node(s, gui, "Chart", role="button"))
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
        pick_file(s, gui, "Save As", docs / "gate.xdeck", "Save")
        s.wait_file(docs / "gate.xdeck")
        tab_shown(s, gui, "gate.xdeck")

    with s.step("GUI: New's menu lists the themes; Harbour makes a presentation"):
        tabs = len([n for n in gui.tree() if n["role"] == "page tab" and n["box"][1] < 75])
        click(gui, node(s, gui, "New presentation from a template"))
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
            pick_file(s, gui, "Open", docs / "features.pptx", "Open")
        tab_shown(s, gui, "features.pptx")
        s.wait("its slides", lambda: len(slides(gui)) >= 4, seen=lambda: slides(gui))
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
        pick_file(s, gui, "Save As", docs / "features-copy.xdeck", "Save")
        s.wait_file(docs / "features-copy.xdeck")
        tab_shown(s, gui, "features-copy.xdeck")
    with s.step("GUI: Open the native .xdeck"):
        click(gui, node(s, gui, "Open (Ctrl+O)"))
        pick_file(s, gui, "Open", docs / "talk.xdeck", "Open")
        tab_shown(s, gui, "talk.xdeck")
        s.wait("its slides", lambda: len(slides(gui)) >= 4, seen=lambda: slides(gui))
    with s.step("GUI: Export's menu lists the formats; PDF writes a PDF"):
        click(gui, node(s, gui, "Export a copy"))
        pdf = menu_item(s, gui, "PDF")
        gui.dump("export-menu")
        gui.shot("export-menu")
        s.check(gui.find("PowerPoint", exact=False), "a PowerPoint row in Export's menu", [n["name"] for n in gui.tree() if "menu" in n["role"]])
        click(gui, pdf)
        pick_file(s, gui, "Export as PDF", docs / "talk.pdf", "Save")
        s.wait("talk.pdf written, a PDF", lambda: (docs / "talk.pdf").exists() and (docs / "talk.pdf").stat().st_size > 1000
               and (docs / "talk.pdf").read_bytes()[:5] == b"%PDF-", timeout=20)
    with s.step("GUI: Print's menu; its slides row opens the print dialog, or says why it can't"):
        click(gui, node(s, gui, "Print (Ctrl+P)"))
        row = menu_item(s, gui, "Print slides")
        gui.dump("print-menu")
        gui.shot("print-menu")
        click(gui, row)

        def answered():
            others = [w for w in s.windows() if w["pid"] != gui.pid and w["pid"] not in [p.proc.pid for p in s.programs]]
            said = [n["name"] for n in gui.tree() if (n["name"] or "").startswith("Printing") or (n["name"] or "") == "Print"
                    and n["role"] in ("grouping", "dialog")]
            return others or len(gui.windows()) > 1 or said
        what = s.wait("a print dialog or a message", answered, timeout=15)
        gui.shot("print", window="all")
        s.note(f"GUI: Print answered with {what}")
        gui.key("Escape")

    with s.step("GUI: Settings › Appearance has Breeze light, the default"):
        theme = me.folder / ".config" / APP / f"{APP}-gui-theme.json"
        gui.press("Settings")
        node(s, gui, "Settings", role="grouping")
        gui.press("Appearance", role="page tab")
        time.sleep(0.5)
        gui.dump("appearance")
        gui.shot("appearance")
        s.check(not theme.exists(), "no theme file before a pick (the default is the app's own)")
        breeze = [n for n in gui.tree() if (n["name"] or "").startswith("Breeze") and n["role"] in ("table row", "list item", "radio button")]
        s.check(breeze, "Breeze in the themes' list", [n["name"] for n in gui.tree() if n["role"] == "table row"][:30])
        light = [n for n in breeze if "Dark" not in n["name"] and ({"selected", "checked"} & set(n["states"]))]
        s.check(light, "Breeze light chosen", [(n["name"], n["states"]) for n in breeze])
        if not [n for n in light if "showing" in n["states"]]:
            s.note("GUI: Appearance's list does not show the chosen theme (Breeze light is scrolled out of view)")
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
    with s.step("TUI: Export as PDF (F10, File, Export)"):
        tui.key("F10")
        time.sleep(0.4)
        tui.type("f")
        s.wait("File", lambda: "← Present" in tui.screen_text(), timeout=8, seen=lambda: tui.screen_text()[:400])
        tui.type("e")
        s.wait("Export", lambda: "Export as PDF" in tui.screen_text(), timeout=8)
        tui.key("Tab")
        tui.key("Return")
        s.wait("the name asked", lambda: "talk.pdf" in tui.screen_text(), timeout=8, seen=lambda: tui.screen_text()[-800:])
        (docs / "talk.pdf").unlink(missing_ok=True)
        tui.key("Return")
        s.wait("talk.pdf written", lambda: (docs / "talk.pdf").exists() and (docs / "talk.pdf").stat().st_size > 1000, timeout=20)
        tui.shot("exported", may_grow=True)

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
    with s.step("web: File › Save As writes the native .xdeck"):
        target = docs / "from-web.xdeck"
        page.click("#file-tab")
        page.wait("the backstage", "!document.querySelector('#backstage').hidden")
        page.eval("setTimeout(() => [...document.querySelectorAll('#backstage button')].find(b => b.textContent === 'Save As').click(), 50)")
        answer_prompt(s, page, str(target))
        s.wait_file(target)
    with s.step("web: File › Export downloads a PDF"):
        page.b.send("Browser.setDownloadBehavior", {"behavior": "allow", "downloadPath": str(downloads)})
        page.click("#file-tab")
        page.wait("the backstage", "!document.querySelector('#backstage').hidden")
        page.eval("[...document.querySelectorAll('#backstage button')].find(b => b.textContent === 'Export').click()")
        page.wait("Download as PDF", "[...document.querySelectorAll('#backstage button')].some(b => b.textContent === 'Download as PDF')")
        page.eval("[...document.querySelectorAll('#backstage button')].find(b => b.textContent === 'Download as PDF').click()")
        s.wait("a PDF downloaded", lambda: [p for p in downloads.glob("*.pdf") if p.stat().st_size > 1000], timeout=20,
               seen=lambda: [p.name for p in downloads.iterdir()])
        page.shot("exported")
    with s.step("web: Present shows the slides, Escape ends the show"):
        page.click("#present")
        page.wait("the show", "!document.querySelector('#show').hidden")
        page.shot("show")
        page.key("Escape")
        page.wait("the show ended", "document.querySelector('#show').hidden")
    with s.step("web: no console error or uncaught exception all along"):
        page.check_errors()

    with s.step("GUI: closing the window asks about the unsaved changes, or closes"):
        close = next(n for n in gui.tree() if n["name"] == "Close" and n["role"] == "button" and n["box"][1] < 40)
        click(gui, close)
        s.wait("asked, or closed", lambda: not gui.alive() or gui.find("Yes", role="button") or gui.find("Save", exact=False), timeout=8)
        if gui.alive():
            gui.shot("close-asks", window="all")
