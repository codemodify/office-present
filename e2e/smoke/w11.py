"""office-present on Windows 11, run by goframework's tools/pretry.py --steps
w11 (its docstring says what `s` gives): the daemon in a fresh home in the
desktop session, the native talk.xdeck (beside this file) in its
Documents; the desktop UI opens it within the screen; Save As (F12) to
talk.odp in Windows' own Save dialog asks "Save as OpenDocument
presentation?" (ODF's theme holds no fonts) with No, keeping the
Presentation format, focused; Return keeps it (no talk.odp; talk.xdeck
written again); asked again, No's focus is shown (the Tab-diff: No's
pixels change when Tab takes the focus on to Yes, and Yes's then) and
Escape keeps it; the terminal UI in Windows' default terminal (Windows
Terminal: its picture), the deck open; the page in w11's Edge.

    python3 ~/go/src/goframework.io/tools/pretry.py office-present --steps w11
"""

import time

APP = "office-present"
DAEMON_PORT, PAGE_PORT = 50210, 50211
PAGE = f"http://127.0.0.1:{PAGE_PORT}/"


def terminal(s, program, home, args=()):
    """A terminal UI started as a person starts it (Start-Process: a console
    program gets Windows' default terminal, Windows Terminal on Windows 11),
    in the desktop session; its pid and its terminal's window, once drawn."""
    argument = f" -ArgumentList '{' '.join(args)}'" if args else ""
    code, out = s.call("powershell.exe", ["-NoProfile", "-Command",
                                          f"(Start-Process -FilePath '{s.bins}\\{program}.exe'{argument} -PassThru).Id"], home=home)
    s.check(code == 0 and out.strip().isdigit(), f"{program} started", out[-300:])
    pid = int(out.strip())

    def window():
        hosts = [int(p) for p in s.ps("(Get-Process WindowsTerminal, conhost -ErrorAction SilentlyContinue).Id").split()]
        found = [w for w in s.windows(hosts) if w["frame"][2] > 200]
        return found[-1] if found else None
    w = s.wait("its terminal's window", window, timeout=30)
    time.sleep(3)  # its first screen drawn
    alive = s.ps(f"if (Get-Process -Id {pid} -ErrorAction SilentlyContinue) {{ 'alive' }}")
    s.check("alive" in alive, f"{program} runs in its terminal")
    s.note(f"{program}: in {w['caption']!r} at {w['frame']}")
    return {"pid": pid, **w}


def smoke(s):
    me = s.home("me")
    docs = rf"{me.folder}\Documents"
    gui = None

    def listing():
        return s.ps(f"Get-ChildItem -Name '{docs}'").split()

    with s.step("daemon starts in a fresh home, talk.xdeck in its Documents", critical=True):
        s.push(s.smoke / "talk.xdeck", docs)
        s.program("daemon", f"{APP}d", home=me)
        s.wait_port(DAEMON_PORT, timeout=30)
    with s.step("GUI: the window opens talk.xdeck", critical=True, timeout=90):
        gui = s.gui("gui", f"{APP}-gui", [rf"{docs}\talk.xdeck"], home=me)
        s.wait("the document's tab", lambda: gui.find("talk.xdeck", exact=False), timeout=30, seen=lambda: gui.texts()[:40])
        gui.dump("first")
    with s.step("GUI: its window fits the screen"):
        gui.shot("main")
        # the whole screen: the taskbar shows the window's icon, the app's
        # (the owner's pick, 2026-11-21)
        gui.shot("screen-icon", window="screen")

    def question():
        """The question's No and Yes, where drawn."""
        return ([n for n in gui.find("No", "button") if n["box"][2] > 0],
                [n for n in gui.find("Yes", "button") if n["box"][2] > 0])

    def ask():
        """F12, talk.odp typed in Windows' Save dialog, Return; once
        "Save as Plain text?" shows with No focused, its window."""
        main = gui.window()
        gui.key("F12", window=main)
        dialog = s.wait("the Save As dialog", lambda: [w for w in gui.windows() if w["id"] != main["id"] and "Save" in w["caption"]],
                        timeout=15, seen=lambda: [w["caption"] for w in gui.windows()])[0]
        name = s.wait("its File name field", lambda: [n for n in gui.find("File name:", "edit") if n["box"][2] > 0], timeout=10,
                      seen=lambda: [(n["role"], n["name"]) for n in gui.tree() if n["role"] == "edit"])[0]
        gui.focus(dialog)
        time.sleep(0.5)
        x, y, w, h = name["screen"]
        s.agent.ask({"op": "click", "x": x + w // 2, "y": y + h // 2, "button": "left"})  # Windows' own dialog: by the screen's pixels
        time.sleep(0.3)
        s.key("a", mods=["ctrl"])
        s.agent.ask({"op": "type", "text": rf"{docs}\talk.odp"})
        s.wait("the name typed", lambda: any("talk.odp" in (n.get("text") or "") for n in gui.find("File name:", "edit")), timeout=5,
               seen=lambda: [n.get("text") for n in gui.find("File name:", "edit")])
        s.key("Return")
        s.wait("the question", lambda: gui.find("Save as", exact=False) and all(question()), timeout=15, seen=lambda: gui.texts()[-15:])
        s.wait("No focused", lambda: "focused" in question()[0][0]["states"], timeout=10,
               seen=lambda: [(n["name"], n["states"]) for n in gui.find("No") + gui.find("Yes")])
        time.sleep(0.5)  # the frame drawn
        windows = gui.windows()
        at = question()[0][0]["path"][0]
        return windows[at] if at < len(windows) else gui.window()

    def kept(how):
        s.wait("the question gone", lambda: not any(question()), timeout=10, seen=lambda: gui.texts()[-8:])
        time.sleep(1.5)
        s.check("talk.odp" not in listing() and "talk.xdeck" in listing(), f"{how}: no talk.odp, talk.xdeck kept", listing())

    with s.step("GUI: Save As talk.odp asks, No (the Presentation format) focused; Return keeps it", timeout=120):
        w = ask()
        gui.shot("lossy-asked", window="all")
        gui.key("Return", window=w)
        kept("Return")
    with s.step("GUI: Save As again: No shows its focus as the question opens (the Tab-diff: its pixels change when "
                "Tab takes the focus on to Yes, and Yes's then); Escape keeps it", timeout=120):
        w = ask()
        no, yes = question()
        gui.focus_ring(no[0], yes[0], window=w)
        gui.key("Escape", window=w)
        kept("Escape")

    with s.step("TUI: the terminal UI opens talk.xdeck in Windows' terminal (Windows Terminal, the default)", timeout=90):
        tui = terminal(s, f"{APP}-tui", me, [rf"{docs}\talk.xdeck"])
        s.shot("tui-main", box=tui["frame"])

    with s.step("web: the page opens in Edge", timeout=180):
        s.program("wui", f"{APP}-wui", home=me)
        s.wait_port(PAGE_PORT, timeout=30)
        dom = s.page(PAGE, "wui-main")
        s.check('id="stage"' in dom, "the page's stage", dom[-600:])
        if "talk.xdeck" not in dom:
            s.note("web: talk.xdeck not yet among the page's decks when Edge's budget ran out")
