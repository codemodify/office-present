// The web UI's page (office-ux.md 5.8): the decks office-presentd owns,
// in a browser. It connects to the daemon through the server that serves
// it (/clients), draws a slide from the daemon's picture of it with its
// shapes over it, and sends every edit as a command at a place (the slide,
// the shapes selected, the text selection: deckapi's Edit), as the
// desktop and terminal UIs do, so the three show the same deck and share
// its undo history. A shape's text is edited in place (the daemon's
// blocks drawn as DOM text over the shape), the notes under the slide.
// The ribbon is PowerPoint's (Basic and Advanced, Ctrl+Alt+A, remembered
// for every UI), with the classic menu bar in Advanced as an option. The
// keys are the GUI's alone (the owner, 2026-11-18): those a browser keeps
// (Ctrl+N, Ctrl+W, Ctrl+Tab) have no substitute, the buttons do them.
//
// Presenting: F5 shows the daemon's show full screen (the slides as
// pictures the daemon draws); the presenter view (#presenter/<session>)
// is a second window or a phone: the notes, the next slide, the timer and
// big buttons, a remote control; both follow the daemon's show.

import { connect, NotConnectedError, RemoteError, type Status } from "app-client-typescript";
import { plain } from "./plain.ts";
import {
	CommandAnimate, CommandBackspace, CommandCut, CommandDelete, CommandEnter, CommandGeometry, CommandLayout, CommandLineBreak, CommandLink,
	CommandChart, CommandChartData, CommandMoveSlide, CommandNewSlide, CommandNudge, CommandPaste, CommandPasteShapes, CommandPasteSlides, CommandPicture, CommandSection, CommandShape, CommandShapes, CommandSize,
	CodeNeedsPassword, CodeWrongPassword,
	CommandTab, CommandTable, CommandTableCells, CommandTheme, CommandTransition, CommandTransitionAll, CommandType, newPresentations, presentationsStates,
	CommandFill, CommandFont, CommandFontSize, CommandOutline, CommandOutlineWidth,
	ShowBlack, ShowEnd, ShowGoTo, ShowNext, ShowPause, ShowPrev, ShowReset, ShowResume, ShowStart, ShowWhite, Stale, StateEvent, Unsaved,
} from "./deckapi.ts";
import type { Block, EditInput, OpenInput, Place, Presentations, Run, Session, Shape, Show, State, Template, Text, View } from "./deckapi.ts";
import { endOf, placeSelection, render, selectionOf } from "./editor.ts";
import { applyTheme, closeMenus, menuShown, showMenu, showPanel, showSettings, type MenuItem } from "./filemenu.ts";
import { commands as commandList, itemTips, tabs as tabsInfo, type CommandInfo } from "./commands.ts";
import { dropRibbon, firstKey, menuBarKey, onAltAlone, setMenuBar, setupCollapse, toggleCollapsed, type BarItem, type BarTab } from "./shell.ts";

const $ = (id: string) => document.getElementById(id) as HTMLElement;
const stage = $("stage");
const notesText = $("notesText");

let api: Presentations | undefined;
let state: State | undefined;
let templates: Template[] = [];
let current = ""; // the session shown
let view: View | undefined;
let slide = 0; // the slide shown
let rev = 0;
let selected: number[] = [];
let editing: { shape: number; element: HTMLElement } | null = null; // a shape's text being edited
let link = { text: "connecting…", problem: false };
let launched = false;
let made = "";
let queue: Promise<void> = Promise.resolve();
let moved = false; // the person put the place anew since the last command
let touched = 0; // counts the person's moves: an answer to an older command leaves a newer place alone

function touch(): void {
	moved = true;
	touched++;
}

// ahead is the caret after the keys typed into a shape's editor and sent,
// not yet drawn: the next key goes there, not at the DOM's caret, which
// stays where it was until the daemon's answer is drawn (the pre-try
// gate, 2026-11-15: keys typed faster than the answers went in reversed,
// before the first, or were lost). A move of the person's (a click, an
// arrow), another command, or editing begun or ended forgets it; with
// nothing in flight the DOM's caret is right again.
let ahead: { element: HTMLElement; selection: NonNullable<Place["selection"]> } | null = null;

function placeAhead(element: HTMLElement, p: Place): Place {
	return ahead && ahead.element === element && inflight > 0 ? { ...p, selection: ahead.selection } : p;
}

function typedAhead(element: HTMLElement, p: Place, text: string): void {
	const s = p.selection;
	if (!s || s.anchor.c !== s.head.c || s.anchor.at !== s.head.at) {
		ahead = null;
		return;
	}
	const at = s.head.at + [...text].length;
	ahead = { element, selection: { anchor: { c: s.head.c, at }, head: { c: s.head.c, at } } };
}
let tab = "home";
const dismissedCompat = new Set<string>();
let mode: "edit" | "show" | "presenter" = "edit";
let digits = "";

// --- the connection ------------------------------------------------------------

function start(): void {
	route();
	renderStatus();
	const url = `${location.protocol === "https:" ? "wss" : "ws"}://${location.host}/clients`;
	connect({
		url,
		name: "web",
		reconnect: true,
		onConnected: (connection) => {
			api ??= newPresentations(connection);
			if (state && !launched) void showState(state); // the state came first
		},
		onStatus: (status) => {
			link = statusText(status);
			renderStatus();
			if (status.phase !== "connected") void daemonStatus();
		},
		onReload: async () => {
			if (!api) return;
			templates = (await api.Templates()) ?? [];
		},
		states: presentationsStates({
			[StateEvent]: (next, _revision, deleted) => {
				if (deleted) return;
				void showState(next);
			},
		}),
	}).catch((error) => toast(plain(message(error), "the presentation", "edit the slide")));
}

// route reads the page's place from its address: #<session> edits it,
// #show/<session> is its audience's screen, #presenter/<session> its
// presenter's.
function route(): void {
	const hash = location.hash.slice(1);
	const [kind, id] = hash.split("/");
	if ((kind === "show" || kind === "presenter") && id) {
		mode = kind;
		current = id;
	} else {
		mode = "edit";
		if (hash) current = hash;
	}
	document.body.classList.toggle("showing", mode !== "edit");
}

function statusText(status: Status): { text: string; problem: boolean } {
	switch (status.phase) {
		case "connecting":
			return (status.attempt ?? 0) > 1 ? { text: "can't reach the daemon, retrying…", problem: true } : { text: "connecting…", problem: false };
		case "waiting":
			return { text: "can't reach the daemon, retrying", problem: true };
		case "closed":
			return { text: "not connected to the daemon", problem: status.error !== undefined };
	}
	return { text: "", problem: false };
}

async function daemonStatus(): Promise<void> {
	try {
		const response = await fetch("/daemon", { cache: "no-store" });
		if (!response.ok) return;
		const daemon = (await response.json()) as { text: string; problem: boolean };
		if (daemon.text && link.text !== "") {
			link = { text: daemon.text, problem: daemon.problem };
			renderStatus();
		}
	} catch {
		// the web UI itself is away
	}
}

function failed(error: unknown): void {
	toast(error instanceof NotConnectedError ? "not connected to the daemon" : plain(message(error), "the presentation", "edit the slide"));
}

function message(error: unknown): string {
	return error instanceof Error ? error.message : String(error);
}

// --- the state --------------------------------------------------------------------

function session(): Session | undefined {
	return state?.sessions?.find((s) => s.id === current);
}

function running(): Show | undefined {
	const told = state?.shows?.find((s) => s.session === current);
	if (told) {
		starting = false;
		latest = undefined;
		return told;
	}
	// a show this page started or stepped, before the state tells it
	return starting && latest?.session === current ? latest : undefined;
}

let starting = false; // a show started here, its state not yet come
let latest: Show | undefined; // the show as Present answered last

async function showState(next: State): Promise<void> {
	state = next;
	const sessions = next.sessions ?? [];
	if (!launched && api) {
		launched = true;
		if (mode === "edit") {
			if (!sessions.some((s) => s.id === current)) current = sessions[0]?.id ?? "";
			if (!current) {
				try {
					current = made = (await api.New({})).id;
				} catch (error) {
					failed(error);
				}
			}
		}
	}
	if (mode !== "edit") {
		renderShow();
		return;
	}
	const now = state.sessions ?? [];
	if (current && current !== made && !now.some((s) => s.id === current)) current = now[0]?.id ?? "";
	renderSessions();
	renderBars();
	renderTabs();
	renderRibbon();
	renderFooter();
	const s = session();
	if (s && inflight === 0 && (!view || view.session !== s.id || s.rev > rev)) {
		if (view && view.session === s.id && s.rev > rev) staleAll = true; // another UI's change
		await refreshView();
	}
	renderQuick();
	if (!$("show").hidden) renderShow();
}

// --- pictures ---------------------------------------------------------------------------

const pictures = new Map<string, string>(); // a key's object URL
let thumbs = new Map<string, { rev: number; url: string }>(); // a slide id's thumbnail
let staleAll = false;

async function picture(index: number, width: number, building = false, done = 0): Promise<string> {
	if (!api || !current) return "";
	const id = view?.slides?.[index]?.id ?? String(index);
	const key = `${current}/${rev}/${id}/${width}/${building ? done : "all"}`;
	const cached = pictures.get(key);
	if (cached) return cached;
	const result = await api.Picture({ session: current, slide: index, width, building, done });
	const url = URL.createObjectURL(new Blob([fromBase64(result.data ?? "")], { type: result.type }));
	if (pictures.size > 40) {
		for (const [k, u] of pictures) {
			URL.revokeObjectURL(u);
			pictures.delete(k);
			if (pictures.size <= 20) break;
		}
	}
	pictures.set(key, url);
	return url;
}

// --- the view -------------------------------------------------------------------------

async function refreshView(): Promise<void> {
	if (!api || !current) {
		stage.replaceChildren();
		$("rail").replaceChildren();
		return;
	}
	try {
		view = await api.View({ session: current, slide });
	} catch (error) {
		failed(error);
		return;
	}
	rev = view.rev;
	slide = view.slide;
	if (mode === "edit" && location.hash.slice(1) !== current) history.replaceState(null, "", "#" + current);
	selected = selected.filter((i) => i < (view?.shapes?.length ?? 0));
	if (editing && editing.shape >= (view.shapes?.length ?? 0)) editing = null;
	await renderStage();
	renderNotes();
	void renderRail();
	renderRibbon();
	renderFooter();
}

async function renderRail(): Promise<void> {
	const rail = $("rail");
	if (!view) return;
	const slides = view.slides ?? [];
	if (staleAll) {
		thumbs = new Map();
		staleAll = false;
	}
	const buttons: HTMLElement[] = [];
	slides.forEach((info, i) => {
		if (info.section) {
			const label = document.createElement("div");
			label.className = "section";
			label.textContent = info.section;
			buttons.push(label);
		}
		const button = document.createElement("button");
		button.className = "thumb" + (info.hidden ? " hidden" : "");
		button.setAttribute("role", "option");
		button.setAttribute("aria-current", String(i === slide));
		button.setAttribute("aria-label", `Slide ${i + 1}${info.title ? ": " + info.title : ""}${info.hidden ? " (hidden)" : ""}`);
		const n = document.createElement("span");
		n.className = "n";
		n.textContent = String(i + 1);
		const known = thumbs.get(info.id);
		let img: HTMLElement;
		if (known) {
			img = document.createElement("img");
			(img as HTMLImageElement).src = known.url;
			(img as HTMLImageElement).alt = "";
		} else {
			img = document.createElement("div");
			img.className = "ph";
		}
		button.append(n, img);
		button.addEventListener("click", () => goTo(i));
		button.addEventListener("dblclick", () => { if (sorter) setSorter(false); });
		button.draggable = true;
		button.addEventListener("dragstart", (event) => {
			goTo(i);
			event.dataTransfer?.setData("text/x-office-present-slide", String(i));
			if (event.dataTransfer) event.dataTransfer.effectAllowed = "move";
		});
		button.addEventListener("dragover", (event) => {
			if (!event.dataTransfer?.types.includes("text/x-office-present-slide")) return;
			event.preventDefault();
			button.classList.add("drop");
		});
		button.addEventListener("dragleave", () => button.classList.remove("drop"));
		button.addEventListener("drop", (event) => {
			button.classList.remove("drop");
			const from = Number(event.dataTransfer?.getData("text/x-office-present-slide"));
			event.preventDefault();
			if (!Number.isNaN(from) && from === slide) moveSlide(i);
		});
		buttons.push(button);
	});
	rail.replaceChildren(...buttons);
	// the thumbnails missing, and the shown slide's (it may have changed)
	for (let i = 0; i < slides.length; i++) {
		const info = slides[i];
		const known = thumbs.get(info.id);
		if (known && (i !== slide || known.rev === rev)) continue;
		try {
			const url = await picture(i, 260);
			thumbs.set(info.id, { rev, url });
			const button = rail.querySelectorAll<HTMLElement>(".thumb")[i];
			if (!button) continue;
			const holder = button.querySelector(".ph, img");
			const img = document.createElement("img");
			img.src = url;
			img.alt = "";
			holder?.replaceWith(img);
		} catch {
			break; // the view moved on
		}
	}
}

function goTo(i: number): void {
	if (!view || i < 0 || i >= (view.slides?.length ?? 0) || i === slide) return;
	slide = i;
	selected = [];
	editing = null;
	touch();
	void refreshView();
}

// fitStage sizes the slide to the space it has, at its proportions.
function fitStage(): number {
	const wrap = $("stagewrap");
	if (!view) return 1;
	const w = Math.max(wrap.clientWidth - 32, 100), h = Math.max(wrap.clientHeight - 32, 60);
	const scale = Math.min(w / view.width, h / view.height);
	stage.style.width = `${view.width * scale}px`;
	stage.style.height = `${view.height * scale}px`;
	return scale;
}

// renderStage draws the slide's shapes and the text being edited at once
// (keys typed meanwhile reach the right element), the slide's picture as
// soon as the daemon has drawn it.
async function renderStage(): Promise<void> {
	if (!view) return;
	const scale = fitStage();
	const width = Math.min(Math.round(view.width * scale * (window.devicePixelRatio || 1)), 2560);
	const img = stage.querySelector<HTMLImageElement>("img.slide") ?? document.createElement("img");
	img.className = "slide";
	img.alt = view.slides?.[slide]?.title ?? "";
	img.draggable = false;
	const nodes: HTMLElement[] = [img];
	(view.shapes ?? []).forEach((shape, i) => nodes.push(shapeElement(shape, i, scale)));
	if (editing) {
		const shape = view.shapes?.[editing.shape];
		if (shape) nodes.push(editorElement(shape, scale));
	}
	stage.replaceChildren(...nodes);
	if (editing) editing.element.focus();
	const shown = view;
	try {
		const url = await picture(slide, width);
		if (view === shown) img.src = url;
	} catch (error) {
		failed(error);
	}
}

function shapeElement(shape: Shape, i: number, scale: number): HTMLElement {
	const element = document.createElement("div");
	element.className = "shape " + shape.kind + (selected.includes(i) ? " selected" : "");
	position(element, shape, scale);
	element.setAttribute("aria-label", shape.name);
	element.title = shape.name;
	const tag = document.createElement("span");
	tag.className = "tag";
	tag.textContent = shape.kind === "slot" ? "placeholder" : shape.animation ? `box · ${shape.animation}` : "box";
	element.appendChild(tag);
	element.addEventListener("mousedown", (event) => pressShape(event, i, element, scale));
	element.addEventListener("dblclick", () => beginEditing(i));
	return element;
}

function position(element: HTMLElement, shape: Shape, scale: number): void {
	element.style.left = `${shape.x * scale}px`;
	element.style.top = `${shape.y * scale}px`;
	element.style.width = `${shape.w * scale}px`;
	element.style.height = `${shape.h * scale}px`;
	if (shape.rotate) element.style.transform = `rotate(${shape.rotate}deg)`;
}

// pressShape selects a shape, puts the caret in an already selected
// placeholder, or drags a box: its new place sent when it is let go.
function pressShape(event: MouseEvent, i: number, element: HTMLElement, scale: number): void {
	if (event.button !== 0 || !view) return;
	event.preventDefault();
	const shape = view.shapes?.[i];
	if (!shape) return;
	if (selected.length === 1 && selected[0] === i && shape.kind === "slot") {
		beginEditing(i);
		return;
	}
	if (!selected.includes(i) || editing) {
		selected = event.shiftKey ? [...selected, i] : [i];
		editing = null;
		touch();
		void renderStage();
		renderRibbon();
	}
	if (shape.kind === "slot") return;
	const x0 = event.clientX, y0 = event.clientY;
	let dx = 0, dy = 0;
	const move = (e: MouseEvent) => {
		dx = e.clientX - x0;
		dy = e.clientY - y0;
		const live = stage.querySelectorAll<HTMLElement>(".shape")[i];
		if (live) live.style.translate = `${dx}px ${dy}px`;
	};
	const up = () => {
		window.removeEventListener("mousemove", move);
		window.removeEventListener("mouseup", up);
		if (Math.abs(dx) < 2 && Math.abs(dy) < 2) return;
		const pt = (v: number) => `${Math.round(v * 100) / 100}pt`;
		edit(CommandGeometry, { boxes: [{ ref: shape.ref, x: pt(shape.x + dx / scale), y: pt(shape.y + dy / scale), w: pt(shape.w), h: pt(shape.h), rotate: shape.rotate ? String(shape.rotate) : "" }] });
	};
	window.addEventListener("mousemove", move);
	window.addEventListener("mouseup", up);
	void element;
}

// --- editing text ------------------------------------------------------------------------

function beginEditing(i: number): void {
	ahead = null;
	const shape = view?.shapes?.[i];
	if (shape?.chart || shape?.table) {
		// a table's cells and a chart's data are edited in a dialog
		selected = [i];
		touch();
		void renderStage();
		renderRibbon();
		editGrid(i);
		return;
	}
	if (!shape || !shape.text.c) {
		toast("This shape has no text to edit");
		return;
	}
	selected = [i];
	touch();
	editing = { shape: i, element: document.createElement("div") };
	void renderStage(); // its text's element is there at once
	placeSelection(editing.element, endOf(shape.text.c ?? "", shape.text.blocks));
	renderRibbon();
}

function stopEditing(): void {
	ahead = null;
	if (!editing) return;
	editing = null;
	touch();
	void renderStage();
	renderRibbon();
}

function editorElement(shape: Shape, scale: number): HTMLElement {
	const element = editing!.element;
	element.className = "edit";
	element.contentEditable = "true";
	element.spellcheck = false;
	element.setAttribute("role", "textbox");
	element.setAttribute("aria-multiline", "true");
	element.setAttribute("aria-label", shape.name);
	position(element, shape, scale);
	element.style.fontSize = `${Math.max(18 * scale, 10)}px`;
	const at = element.isConnected ? selectionOf(element) : null;
	render(element, shape.text.c ?? "", shape.text.blocks);
	if (at) placeSelection(element, at);
	const i = editing!.shape;
	wireText(element, () => ({ slide, shapes: [i], text: true, selection: selectionOf(element) ?? endOf(shape.text.c ?? "", shape.text.blocks) }),
		() => editing?.element === element);
	return element;
}

function renderNotes(): void {
	const c = view?.notes.c ?? "";
	const blocks = view?.notes.blocks;
	const empty = !blocks || blocks.length === 0 || blocks.every((b) => !b.runs || b.runs.length === 0);
	notesText.classList.toggle("empty", empty && document.activeElement !== notesText);
	if (document.activeElement === notesText && notesWired) {
		const at = selectionOf(notesText);
		render(notesText, c, blocks);
		if (at) placeSelection(notesText, at);
		return;
	}
	render(notesText, c, blocks);
}

let notesWired = false;
function wireNotes(): void {
	if (notesWired) return;
	notesWired = true;
	notesText.addEventListener("focus", () => {
		notesText.classList.remove("empty");
		editing = null;
		selected = [];
		touch();
	});
	wireText(notesText, () => ({ slide, notes: true, selection: selectionOf(notesText) ?? endOf(view?.notes.c ?? "", view?.notes.blocks) }), () => true);
}

// wireText sends what is typed in an element as commands at its place.
function wireText(element: HTMLElement, place: () => Place, live: () => boolean): void {
	if (element.dataset.wired) return;
	element.dataset.wired = "1";
	let composing: Place | null = null;
	element.addEventListener("beforeinput", (event) => {
		if (!live()) {
			event.preventDefault(); // an editor left behind: its text is gone
			return;
		}
		const input = event as InputEvent;
		const text = input.data ?? input.dataTransfer?.getData("text/plain") ?? "";
		const send = (command: string, extra: Partial<EditInput> = {}) => {
			event.preventDefault();
			const p = placeAhead(element, place());
			if (command === CommandType) typedAhead(element, p, extra.text ?? "");
			else ahead = null;
			edit(command, extra, p);
		};
		switch (input.inputType) {
			case "insertCompositionText":
				return;
			case "insertText":
			case "insertReplacementText":
				if (text) send(CommandType, { text });
				else event.preventDefault();
				return;
			case "insertParagraph":
				return send(CommandEnter);
			case "insertLineBreak":
				return send(CommandLineBreak);
			case "deleteContentBackward":
			case "deleteWordBackward":
			case "deleteSoftLineBackward":
				return send(CommandBackspace);
			case "deleteContentForward":
			case "deleteWordForward":
				return send(CommandDelete);
			case "deleteByCut":
				return send(CommandCut);
			case "insertFromPaste":
				if (text) send(CommandPaste, { text });
				else event.preventDefault();
				return;
			case "historyUndo":
				event.preventDefault();
				return undoRedo(true);
			case "historyRedo":
				event.preventDefault();
				return undoRedo(false);
			case "formatBold":
				return send("home.bold");
			case "formatItalic":
				return send("home.italic");
			case "formatUnderline":
				return send("home.underline");
		}
		event.preventDefault();
	});
	element.addEventListener("compositionstart", () => {
		composing = place();
	});
	element.addEventListener("compositionend", (event) => {
		const at = composing;
		composing = null;
		const text = (event as CompositionEvent).data;
		if (text) edit(CommandType, { text }, at);
		else void refreshView();
	});
	element.addEventListener("cut", (event) => {
		const text = window.getSelection()?.toString() ?? "";
		event.clipboardData?.setData("text/plain", text);
		event.preventDefault();
		if (text) edit(CommandCut, {}, place());
	});
	element.addEventListener("drop", (event) => event.preventDefault());
	element.addEventListener("keydown", (event) => {
		if (event.key.startsWith("Arrow") || event.key === "Home" || event.key === "End" || event.key === "PageUp" || event.key === "PageDown") ahead = null;
		if (event.key === "Tab" && !event.ctrlKey && !event.altKey && !event.shiftKey) {
			event.preventDefault();
			edit(CommandTab, {}, place);
		}
		if (event.key === "Escape" && element !== notesText) {
			event.preventDefault();
			event.stopPropagation();
			stopEditing();
		}
	});
	element.addEventListener("mouseup", () => {
		ahead = null;
		touch();
	});
}

// --- commands -------------------------------------------------------------------------

function currentPlace(): Place {
	if (editing) {
		const shape = view?.shapes?.[editing.shape];
		return { slide, shapes: [editing.shape], text: true, selection: selectionOf(editing.element) ?? endOf(shape?.text.c ?? "", shape?.text.blocks) };
	}
	if (document.activeElement === notesText) {
		return { slide, notes: true, selection: selectionOf(notesText) ?? endOf(view?.notes.c ?? "", view?.notes.blocks) };
	}
	return { slide, shapes: selected, selection: { anchor: { c: "", at: 0 }, head: { c: "", at: 0 } } };
}

// edit sends a command at a place (the page's own by default), after the
// commands before it, then draws the slide again where the daemon's editor
// is now.
// edit sends a command at a place: given, else the page's now; a
// function is asked for it only when the command's turn comes, after the
// edits before it were drawn and their caret placed, so keys typed faster
// than the daemon answers go in order (the pre-try gate, 2026-11-15: after
// Tab or Enter, the first character landed and the rest went in reversed
// at the text's start).
function edit(command: string, extra: Partial<EditInput> = {}, at?: Place | null | (() => Place)): void {
	const fixed = typeof at === "function" ? null : at ?? currentPlace();
	inflight++;
	queue = queue.then(() => send(command, extra, typeof at === "function" ? at() : fixed!, true)).catch(failed).finally(() => {
		inflight--;
	});
}

let inflight = 0; // edits sent and not yet drawn

async function send(command: string, extra: Partial<EditInput>, place: Place, retry: boolean): Promise<void> {
	if (!api || !current) return;
	const input: EditInput = { session: current, rev, place, reselect: moved, command, ...extra };
	moved = false;
	const mark = touched;
	try {
		const result = await api.Edit(input);
		rev = result.rev;
		const before = view?.slides?.map((s) => s.id).join(",");
		const wasNotes = !!place.notes;
		if (touched === mark) {
			// the daemon's place is the page's: no move came since
			slide = result.place.slide;
			selected = result.place.shapes ?? [];
			if (result.place.text && selected.length === 1) {
				if (!editing || editing.shape !== selected[0]) editing = { shape: selected[0], element: document.createElement("div") };
			} else {
				editing = null;
			}
		}
		view = await api.View({ session: current, slide });
		if (view.slides?.map((s) => s.id).join(",") !== before) staleAll = true;
		// a table's cells and a chart's data are edited in a dialog, not
		// in place: the caret the daemon put in a new table's first cell
		// leaves the table selected here
		if (editing && (view.shapes?.[editing.shape]?.table || view.shapes?.[editing.shape]?.chart)) editing = null;
		await renderStage();
		if (editing && touched === mark) placeSelection(editing.element, result.place.selection);
		if (touched === mark && (wasNotes || result.place.notes)) {
			notesText.focus();
			render(notesText, view.notes.c ?? "", view.notes.blocks);
			placeSelection(notesText, result.place.selection);
		} else {
			renderNotes();
		}
		void renderRail();
		renderRibbon();
		renderFooter();
	} catch (error) {
		if (retry && message(error).startsWith(Stale)) {
			await refreshView();
			return send(command, extra, place, false);
		}
		throw error;
	}
}

function undoRedo(undo: boolean): void {
	queue = queue.then(async () => {
		if (!api || !current) return;
		if (undo) await api.Undo({ session: current });
		else await api.Redo({ session: current });
		editing = null;
		staleAll = true;
		await refreshView();
	}).catch(failed);
}

// --- keys -----------------------------------------------------------------------------

function keyName(event: KeyboardEvent): string {
	let key = event.key.toLowerCase();
	if (key === " ") key = "space";
	if (key === "+") key = "=";
	if (event.code.startsWith("Digit")) key = event.code.slice(5);
	if (event.code === "BracketRight") key = "]";
	if (event.code === "BracketLeft") key = "[";
	const parts: string[] = [];
	if (event.ctrlKey || event.metaKey) parts.push("ctrl");
	if (event.altKey) parts.push("alt");
	if (event.shiftKey && key.length > 1 || event.shiftKey && (event.ctrlKey || event.altKey)) parts.push("shift");
	parts.push(key);
	return parts.join("+");
}

// keys are the editor's shortcuts: the GUI's (9.1, 9.4; the owner,
// 2026-11-18), captured from the browser.
const keys: Record<string, () => void> = {
	"ctrl+b": () => edit("home.bold"),
	"ctrl+i": () => edit("home.italic"),
	"ctrl+u": () => edit("home.underline"),
	"ctrl+e": () => edit("home.align.center"),
	"ctrl+l": () => edit("home.align.left"),
	"ctrl+r": () => edit("home.align.right"),
	"ctrl+j": () => edit("home.align.justify"),
	"ctrl+alt+s": () => edit("home.strike"),
	"ctrl+=": () => edit("home.subscript"),
	"ctrl+shift+=": () => edit("home.superscript"),
	"ctrl+shift+l": () => edit("home.bullets"),
	"ctrl+z": () => undoRedo(true),
	"ctrl+y": () => undoRedo(false),
	"ctrl+shift+z": () => undoRedo(false),
	"ctrl+m": () => edit(CommandNewSlide),
	"ctrl+d": () => edit("home.duplicate"),
	"ctrl+k": () => insertLink(),
	"ctrl+]": () => edit("arrange.forward"),
	"ctrl+shift+]": () => edit("arrange.front"),
	"ctrl+[": () => edit("arrange.backward"),
	"ctrl+shift+[": () => edit("arrange.back"),
	"ctrl+s": () => save(),
	"f12": () => saveAs(),
	"ctrl+o": () => showOpen(),
	"ctrl+f6": () => stepDeck(1),
	"ctrl+shift+f6": () => stepDeck(-1),
	"ctrl+p": () => printPDF(0, false),
	"ctrl+alt+a": () => setAdvanced(!state?.settings.advanced),
	"ctrl+f1": () => toggleCollapsed(),
	"alt+f": () => showFileMenu(),
	"alt+q": () => search(),
	"f10": () => startTips(),
	"f5": () => present(-1),
	"shift+f5": () => present(slide),
	"pagedown": () => goTo(slide + 1),
	"pageup": () => goTo(slide - 1),
};

// --- shapes on the clipboard ---------------------------------------------------------

// copiedShapes is the app's form of the shapes copied last in this page
// (deckapi's CopyShapes), pasted when the system's clipboard holds no
// newer copy of them.
let copiedShapes = "";

// copyShapes copies the selected shapes: the app's form, kept here and put
// on the system's clipboard as HTML (a picture of the shapes carrying the
// app's form, which Present pages and other programs paste) with a PNG of
// them; cut then deletes them.
async function copyShapes(cut: boolean): Promise<void> {
	if (!api || !current || selected.length === 0) return;
	await queue;
	const clip = await api.CopyShapes({ session: current, place: currentPlace() });
	if (!clip.native) return;
	copiedShapes = clip.native;
	const html = `<img alt="Shapes copied from Present" src="data:image/png;base64,${clip.png ?? ""}" data-office-present-shapes="${clip.native}">`;
	try {
		const items: Record<string, Blob> = { "text/html": new Blob([html], { type: "text/html" }) };
		if (clip.png) items["image/png"] = new Blob([fromBase64(clip.png)], { type: "image/png" });
		await navigator.clipboard.write([new ClipboardItem(items)]);
	} catch {
		// the browser keeps its clipboard: the page's own copy still pastes here
	}
	if (cut) edit(CommandShapes);
}

// copiedSlides is the app's form of the slides copied last in this page.
let copiedSlides = "";

// copySlides copies the shown slide (the sorter's Ctrl+C): kept here and
// put on the system's clipboard as HTML carrying it, with its picture;
// cut then deletes it.
async function copySlides(cut: boolean): Promise<void> {
	if (!api || !current) return;
	await queue;
	const clip = await api.CopyShapes({ session: current, place: currentPlace(), slides: [slide] });
	if (!clip.native) return;
	copiedSlides = clip.native;
	const html = `<p data-office-present-slides="${clip.native}">Slide copied from Present</p>`;
	try {
		await navigator.clipboard.write([new ClipboardItem({ "text/html": new Blob([html], { type: "text/html" }) })]);
	} catch {
		// the page's own copy still pastes here
	}
	if (cut && (view?.slides?.length ?? 0) > 1) edit("home.deleteslide");
}

// a paste in the sorter: slides copied from Present, after the shown one
document.addEventListener("paste", (event) => {
	if (mode !== "edit" || !sorter || !current) return;
	const html = event.clipboardData?.getData("text/html") ?? "";
	const carried = /data-office-present-slides="([A-Za-z0-9+/=]+)"/.exec(html)?.[1] ?? (html ? "" : copiedSlides);
	event.preventDefault();
	event.stopImmediatePropagation();
	if (carried) edit(CommandPasteSlides, { data: carried });
	else toast("The sorter pastes slides; shapes paste in the Normal view");
}, true);

// a paste with no caret in a text: shapes copied from Present (from the
// HTML that carries them, else the page's own copy), else a picture
// another program copied
document.addEventListener("paste", (event) => {
	if (mode !== "edit" || editing || document.activeElement === notesText || !current) return;
	const target = event.target as HTMLElement;
	if (target.closest?.("input, select, textarea, [contenteditable]")) return;
	const data = event.clipboardData;
	const html = data?.getData("text/html") ?? "";
	const carried = /data-office-present-shapes="([A-Za-z0-9+/=]+)"/.exec(html)?.[1];
	if (carried) {
		event.preventDefault();
		edit(CommandPasteShapes, { data: carried });
		return;
	}
	const file = Array.from(data?.files ?? []).find((f) => /^image\/(png|jpeg|gif)$/.test(f.type));
	if (file) {
		event.preventDefault();
		void file.arrayBuffer().then((b) => edit(CommandPicture, { data: toBase64(new Uint8Array(b)), name: file.name || "pasted.png", text: "Pasted picture" }));
		return;
	}
	if (copiedShapes && !(data?.getData("text/plain"))) {
		event.preventDefault();
		edit(CommandPasteShapes, { data: copiedShapes });
	}
});

document.addEventListener("keydown", (event) => {
	const name = keyName(event);
	if (mode !== "edit" || !$("show").hidden) {
		showKeys(event, name);
		return;
	}
	if (tipKey(event)) {
		event.preventDefault();
		return;
	}
	if (menuBarKey(event)) return; // Alt and a menu's letter: the classic menu bar's
	if (menuShown() || document.querySelector("dialog.om-dialog[open]")) return; // a menu's or a dialog's
	const inText = !!editing || document.activeElement === notesText;
	if (name === "escape" && editing) {
		event.preventDefault();
		stopEditing();
		return;
	}
	const run = keys[name];
	if (run) {
		event.preventDefault();
		run();
		return;
	}
	if (inText) return; // the text's own keys
	const target = event.target as HTMLElement;
	if (target.closest("input, select, textarea")) return;
	if (sorter) {
		const n = view?.slides?.length ?? 0, cols = sorterColumns();
		const by: Record<string, number> = { arrowleft: -1, arrowright: 1, arrowup: -cols, arrowdown: cols, home: -slide, end: n - 1 - slide };
		const plain = name.replace(/^ctrl\+/, "");
		if (plain in by) {
			event.preventDefault();
			if (name.startsWith("ctrl+")) moveSlide(slide + by[plain]);
			else goTo(Math.max(0, Math.min(n - 1, slide + by[plain])));
		} else if (name === "delete" || name === "backspace") {
			event.preventDefault();
			if (n > 1) edit("home.deleteslide");
		} else if (name === "enter") {
			event.preventDefault();
			setSorter(false);
		} else if (name === "ctrl+c" || name === "ctrl+x") {
			event.preventDefault();
			void copySlides(name === "ctrl+x").catch(failed);
		}
		return;
	}
	const step = event.ctrlKey ? 1 : 6;
	switch (name) {
		case "arrowleft": case "arrowright": case "arrowup": case "arrowdown":
		case "ctrl+arrowleft": case "ctrl+arrowright": case "ctrl+arrowup": case "ctrl+arrowdown":
			if (selected.length > 0) {
				event.preventDefault();
				const dx = name.endsWith("left") ? -step : name.endsWith("right") ? step : 0;
				const dy = name.endsWith("up") ? -step : name.endsWith("down") ? step : 0;
				edit(CommandNudge, { x: dx, y: dy });
			} else if (name === "ctrl+arrowup" || name === "ctrl+arrowdown") {
				event.preventDefault();
				edit(CommandMoveSlide, { by: name === "ctrl+arrowup" ? -1 : 1 });
			} else if (name === "arrowup" || name === "arrowleft") {
				goTo(slide - 1);
			} else {
				goTo(slide + 1);
			}
			return;
		case "ctrl+c":
		case "ctrl+x":
			if (selected.length > 0) {
				event.preventDefault();
				void copyShapes(name === "ctrl+x").catch(failed);
			}
			return;
		case "delete":
		case "backspace":
			if (selected.length > 0) {
				event.preventDefault();
				edit(CommandShapes);
			}
			return;
		case "tab":
		case "shift+tab": {
			event.preventDefault();
			const n = view?.shapes?.length ?? 0;
			if (n === 0) return;
			const at = selected[0] ?? -1;
			selected = [((name === "tab" ? at + 1 : at - 1) + n) % n];
			touch();
			void renderStage();
			renderRibbon();
			return;
		}
		case "enter":
		case "f2":
			if (selected.length === 1) {
				event.preventDefault();
				beginEditing(selected[0]);
			}
			return;
		case "escape":
			if (selected.length > 0) {
				selected = [];
				touch();
				void renderStage();
				renderRibbon();
			}
			return;
	}
	if (event.key.length === 1 && !event.ctrlKey && !event.altKey && !event.metaKey && selected.length === 1) {
		// typing on a selected shape types into it, as PowerPoint does
		event.preventDefault();
		const i = selected[0];
		const shape = view?.shapes?.[i];
		if (shape && shape.text.c && !shape.chart && !shape.table) {
			// editing begins here and now, as Enter begins it: the next keys
			// go into the shape's editor in order (the pre-try gate,
			// 2026-11-15: they raced the daemon's answer to the first and
			// went in reversed, or were lost)
			beginEditing(i);
			const p: Place = { slide, shapes: [i], text: true, selection: endOf(shape.text.c ?? "", shape.text.blocks) };
			if (editing) typedAhead(editing.element, p, event.key);
			edit(CommandType, { text: event.key }, p);
			return;
		}
		edit(CommandType, { text: event.key }, { slide, shapes: [i], selection: { anchor: { c: "", at: 0 }, head: { c: "", at: 0 } } });
	}
});

window.addEventListener("resize", () => {
	if (mode === "edit" && view) void renderStage();
	if (!$("show").hidden || mode !== "edit") renderShow();
});

// --- the ribbon ---------------------------------------------------------------------------

interface Item {
	id: string;
	label: string;
	title?: string;
	class?: string;
	basic?: boolean;
	swatch?: string[];
	run: () => void;
	checked?: () => boolean;
	enabled?: () => boolean;
	choices?: { value: string; label: string }[]; // a drop-down
	pick?: (value: string) => void; // a drop-down's choice (else by its id)
	options?: () => [string, string][]; // a value box (font, size): its values and words
	value?: () => string; // a value box's value now
	gallery?: string; // a gallery's command (its first item carries the gallery's key tip)
}

// fontColours are the font colour menu's (office-shared docedit's
// FontColors: "home.color.<id>", the daemon's text commands).
const fontColours: [string, string][] = [["darkred", "Dark red"], ["red", "Red"], ["orange", "Orange"], ["yellow", "Yellow"],
	["lightgreen", "Light green"], ["green", "Green"], ["lightblue", "Light blue"], ["blue", "Blue"], ["darkblue", "Dark blue"], ["purple", "Purple"]];

// shapeColours are Shape Fill's and Shape Outline's (appui's ShapeColours):
// the theme's, then the standard ones.
const shapeColours: [string, string][] = [["var(--dark1)", "Text (theme)"], ["var(--light1)", "Background (theme)"],
	...[1, 2, 3, 4, 5, 6].map((n): [string, string] => [`var(--accent${n})`, `Accent ${n} (theme)`]),
	["#c00000", "Dark red"], ["#ff0000", "Red"], ["#ffc000", "Orange"], ["#ffff00", "Yellow"], ["#92d050", "Light green"],
	["#00b050", "Green"], ["#00b0f0", "Light blue"], ["#0070c0", "Blue"], ["#002060", "Dark blue"], ["#7030a0", "Purple"]];

// outlineWidths are Outline Weight's (office-shared slideedit's
// OutlineWidths).
const outlineWidths = ["0.25pt", "0.5pt", "0.75pt", "1pt", "1.5pt", "2.25pt", "3pt", "4.5pt", "6pt"];

// fontSizes are the size box's (appui's FontSizes).
const fontSizes = ["8", "9", "10", "10.5", "11", "12", "14", "16", "18", "20", "22", "24", "26", "28", "36", "48", "54", "60", "66", "72", "80", "96"];

// fontOptions are the font box's families: the generic ones first, each
// shown with the face the daemon draws it in ("Noto Sans (sans-serif)";
// the deck keeps the generic name, R180b), then the daemon's.
function fontOptions(): [string, string][] {
	const generics = Object.entries(state?.generics ?? {}).map(([kind, face]): [string, string] => [kind, `${face} (${kind})`]);
	return [...generics, ...(state?.fonts ?? []).map((f): [string, string] => [f, f])];
}

// textAt is the block and run the font boxes read: at the caret, else
// the selected shape's first.
function textAt(): { block?: Block; run?: Run } {
	const place = currentPlace();
	let text: Text | undefined;
	if (place.notes) text = view?.notes;
	else if (place.shapes?.length === 1) text = view?.shapes?.[place.shapes[0]]?.text;
	const blocks = text?.blocks ?? [];
	if (blocks.length === 0) return {};
	const head = place.selection.head;
	let block = blocks[0];
	let at = block.at + 1;
	if ((place.text || place.notes) && head.c) {
		block = blocks.find((b) => b.c === head.c && b.at < head.at && head.at <= b.end) ?? block;
		at = Math.max(head.at - 1, block.at + 1); // the character before the caret
	}
	let pos = block.at + 1;
	for (const run of block.runs ?? []) {
		const n = Array.from(run.text).length;
		if (at < pos + n) return { block, run };
		pos += n;
	}
	return { block, run: block.runs?.[block.runs.length - 1] };
}

// refreshBoxes shows the font and size at the caret as it moves in a
// text (the ribbon is drawn again on other changes).
function refreshBoxes(): void {
	if (!editing && document.activeElement !== notesText) return;
	const now = fontAt();
	for (const [id, value] of [["home.font", now.font], ["home.fontsize", now.size]]) {
		const select = document.querySelector<HTMLSelectElement>(`#ribbon select[data-id="${id}"]`);
		if (!select || select.value === value) continue;
		if (![...select.options].some((o) => o.value === value)) {
			const option = document.createElement("option");
			option.value = value;
			option.textContent = value;
			select.prepend(option);
		}
		select.value = value;
	}
}
document.addEventListener("selectionchange", refreshBoxes);

function fontAt(): { font: string; size: string; color: string } {
	const { block, run } = textAt();
	return { font: run?.font || block?.font || "", size: run?.size || block?.size || "", color: run?.color || block?.color || "" };
}

const layouts: [string, string][] = [["title", "Title Slide"], ["title-content", "Title and Content"], ["two-content", "Two Content"],
	["section-header", "Section Header"], ["title-only", "Title Only"], ["blank", "Blank"]];
const shapes: [string, string][] = [["rect", "Rectangle"], ["rounded-rect", "Rounded rectangle"], ["ellipse", "Oval"], ["triangle", "Triangle"],
	["arrow", "Arrow"], ["chevron", "Chevron"], ["star", "Star"], ["callout", "Callout"]];
const transitions = ["none", "fade", "push", "wipe", "split", "reveal", "cover", "zoom"];
const effects = ["none", "appear", "fade", "fly-in", "zoom", "wipe"];

const tableSizes = ["2x2", "2x3", "3x3", "3x4", "4x4", "5x3", "5x5"];
const chartTypes = ["column", "bar", "line", "area", "pie", "doughnut", "scatter"];

// editGrid edits the selected table's cells, or chart's type, title and
// data, in a dialog of inputs (the page draws no caret in a table's
// cells): rows and columns added or taken away, OK sends them as one
// command (one undo step), Cancel or Escape nothing.
function editGrid(i: number): void {
	const shape = view?.shapes?.[i];
	const chart = shape?.chart ?? null;
	const table = shape?.table ?? null;
	if (!shape || (!chart && !table)) {
		toast("Select a table or a chart first");
		return;
	}
	const at: Place = { slide, shapes: [i], selection: { anchor: { c: "", at: 0 }, head: { c: "", at: 0 } } };
	let rows: string[][] = ((chart ? chart.rows : table) ?? []).map((r) => [...(r ?? [])]);
	const dialog = $("grid") as HTMLDialogElement;
	const cells = $("gridCells");
	const kind = $("gridType") as HTMLSelectElement;
	const name = $("gridName") as HTMLInputElement;
	$("gridTitle").textContent = chart ? "Edit Data" : "Edit Table";
	$("gridText").textContent = chart ? "The series across, a category a row (values are numbers):" : "The first row is the header:";
	$("gridHead").hidden = !chart;
	$("gridAddRow").textContent = chart ? "Add category" : "Add row";
	$("gridAddCol").textContent = chart ? "Add series" : "Add column";
	$("gridDelRow").textContent = chart ? "Remove category" : "Remove row";
	$("gridDelCol").textContent = chart ? "Remove series" : "Remove column";
	$("gridProblem").textContent = "";
	if (chart) {
		kind.replaceChildren(...[...new Set([...chartTypes, chart.type])].map((v) => {
			const o = document.createElement("option");
			o.value = v;
			o.textContent = title(v);
			return o;
		}));
		kind.value = chart.type;
		name.value = chart.title ?? "";
	}
	const minRows = chart ? 2 : 1, minCols = chart ? 2 : 1;
	const draw = () => {
		cells.replaceChildren();
		rows.forEach((row, r) => {
			const tr = document.createElement("tr");
			row.forEach((v, c) => {
				const td = document.createElement("td");
				if (chart && r === 0 && c === 0) {
					tr.appendChild(td);
					return;
				}
				const input = document.createElement("input");
				input.value = v;
				input.autocomplete = "off";
				input.setAttribute("aria-label", chart ? (r === 0 ? `Series ${c} name` : c === 0 ? `Category ${r} name` : `Category ${r}, series ${c}`) : `Row ${r + 1}, column ${c + 1}`);
				input.addEventListener("input", () => { rows[r][c] = input.value; });
				td.appendChild(input);
				tr.appendChild(td);
			});
			cells.appendChild(tr);
		});
	};
	draw();
	const change = (f: () => void) => () => { f(); draw(); };
	const addRow = change(() => {
		const row = rows[0].map(() => "");
		if (chart) row[0] = `Category ${rows.length}`;
		rows.push(row);
	});
	const addCol = change(() => { rows = rows.map((row, r) => [...row, chart && r === 0 ? `Series ${row.length}` : ""]); });
	const delRow = change(() => { if (rows.length > minRows) rows.pop(); });
	const delCol = change(() => { if (rows[0].length > minCols) rows = rows.map((row) => row.slice(0, -1)); });
	const finish = () => {
		dialog.removeEventListener("keydown", keys);
		dialog.removeEventListener("cancel", cancel);
		for (const [id, f] of handlers) $(id).removeEventListener("click", f);
		if (dialog.open) dialog.close();
	};
	const ok = () => {
		if (chart) {
			const bad = rows.slice(1).flatMap((row) => row.slice(1)).find((v) => v.trim() !== "" && isNaN(Number(v.replace(/,/g, ""))));
			if (bad !== undefined) {
				$("gridProblem").textContent = `“${bad}” is not a number.`;
				return;
			}
			finish();
			edit(CommandChartData, { text: JSON.stringify({ type: kind.value, title: name.value, rows }) }, at);
		} else {
			finish();
			edit(CommandTableCells, { text: JSON.stringify(rows) }, at);
		}
	};
	const cancel = (event?: Event) => {
		event?.preventDefault();
		finish();
	};
	const keys = (event: KeyboardEvent) => {
		event.stopPropagation(); // the page's shortcuts stay out of it
		if (event.key === "Enter" && (event.target as HTMLElement).tagName === "INPUT") {
			event.preventDefault();
			ok();
		}
	};
	const handlers: [string, () => void][] = [["gridAddRow", addRow], ["gridAddCol", addCol], ["gridDelRow", delRow], ["gridDelCol", delCol], ["gridOK", ok], ["gridCancel", cancel]];
	for (const [id, f] of handlers) $(id).addEventListener("click", f);
	dialog.addEventListener("keydown", keys);
	dialog.addEventListener("cancel", cancel);
	dialog.showModal();
	(cells.querySelector("input") as HTMLInputElement | null)?.focus();
}

function title(s: string): string {
	return s.charAt(0).toUpperCase() + s.slice(1).replace("-", " ");
}

function groups(of: string = tab): Item[][] {
	const has = () => !!current && !!view;
	const textHere = () => !!editing || document.activeElement === notesText || selected.length === 1;
	const mark = (id: string, label: string, t: string, cls: string, basic = true): Item =>
		({ id, label, title: t, class: cls, basic, run: () => edit(id), enabled: textHere });
	const plain = (id: string, label: string, t?: string, basic = true): Item => ({ id, label, title: t, basic, run: () => edit(id), enabled: textHere });
	const box = () => selected.length === 1 && view?.shapes?.[selected[0]]?.kind !== "slot";
	const formattable = () => selected.some((i) => view?.shapes?.[i]?.kind === "box");
	const info = () => view?.slides?.[slide];
	switch (of) {
		case "home":
			return [
				[{ id: "home.paste", label: "Paste", title: "Paste (Ctrl+V)", basic: true, run: () => toast("Paste with Ctrl+V: browsers keep the clipboard to the keyboard") },
					{ id: "home.cut", label: "Cut", title: "Cut (Ctrl+X)", basic: true, run: () => clipboard(true), enabled: has },
					{ id: "home.copy", label: "Copy", title: "Copy (Ctrl+C)", basic: true, run: () => clipboard(false), enabled: has }],
				[{ id: "home.newslide", label: "New slide", title: "New slide (Ctrl+M)", basic: true, run: () => edit(CommandNewSlide), enabled: has },
					{ id: "home.newslidegallery", label: "Layouts", basic: true, run: () => undefined, enabled: has, choices: layouts.map(([value, label]) => ({ value, label })) },
					{ id: "home.layout", label: "Layout", basic: true, run: () => undefined, enabled: has, choices: layouts.map(([value, label]) => ({ value, label })) },
					{ id: "home.duplicate", label: "Duplicate", title: "Duplicate slide (Ctrl+D)", basic: true, run: () => edit("home.duplicate"), enabled: has },
					{ id: "home.deleteslide", label: "Delete slide", run: () => edit("home.deleteslide"), enabled: () => (view?.slides?.length ?? 0) > 1 },
					{ id: "home.section", label: "Section", run: section, enabled: has }],
				[{ id: "home.font", label: "Font", basic: true, options: fontOptions, value: () => fontAt().font,
					pick: (v) => edit(CommandFont, { text: v }), run: () => undefined, enabled: textHere },
				{ id: "home.fontsize", label: "Font size", basic: true, options: () => fontSizes.map((v): [string, string] => [v, v]), value: () => fontAt().size,
					pick: (v) => edit(CommandFontSize, { text: v }), run: () => undefined, enabled: textHere },
				mark("home.bold", "B", "Bold (Ctrl+B)", "b"), mark("home.italic", "I", "Italic (Ctrl+I)", "i"), mark("home.underline", "U", "Underline (Ctrl+U)", "u"),
					mark("home.strike", "S", "Strikethrough (Ctrl+Alt+S)", "s", false), mark("home.subscript", "x₂", "Subscript (Ctrl+=)", "", false),
					mark("home.superscript", "x²", "Superscript (Ctrl+Shift+=)", "", false),
					{ id: "home.color", label: "Font colour", basic: true, run: () => undefined, enabled: textHere, pick: (v) => edit("home.color." + v),
						choices: [{ value: "auto", label: "Automatic" }, ...fontColours.map(([value, label]) => ({ value, label }))] }],
				[plain("home.bullets", "Bullets", "Bullets (Ctrl+Shift+L)"), plain("home.numbering", "Numbering"),
					plain("home.align.left", "Left", "Align left (Ctrl+L)"), plain("home.align.center", "Center", "Center (Ctrl+E)"),
					plain("home.align.right", "Right", "Align right (Ctrl+R)"), plain("home.align.justify", "Justify", "Justify (Ctrl+J)", false)],
				[{ id: "home.shapes", label: "Shapes", basic: true, run: () => undefined, enabled: has, choices: shapes.map(([value, label]) => ({ value, label })) },
					{ id: "arrange.front", label: "To front", title: "Bring to front (Ctrl+Shift+])", basic: true, run: () => edit("arrange.front"), enabled: box },
					{ id: "arrange.forward", label: "Forward", title: "Bring forward (Ctrl+])", run: () => edit("arrange.forward"), enabled: box },
					{ id: "arrange.backward", label: "Backward", title: "Send backward (Ctrl+[)", run: () => edit("arrange.backward"), enabled: box },
					{ id: "arrange.back", label: "To back", title: "Send to back (Ctrl+Shift+[)", basic: true, run: () => edit("arrange.back"), enabled: box },
					{ id: "format.fill", label: "Shape Fill", basic: true, run: () => undefined, enabled: formattable, pick: (v) => edit(CommandFill, { text: v }),
						choices: [{ value: "none", label: "No fill" }, ...shapeColours.map(([value, label]) => ({ value, label }))] },
					{ id: "format.outline", label: "Shape Outline", basic: true, run: () => undefined, enabled: formattable, pick: (v) => edit(CommandOutline, { text: v }),
						choices: [{ value: "none", label: "No outline" }, ...shapeColours.map(([value, label]) => ({ value, label }))] },
					{ id: "format.weight", label: "Outline Weight", run: () => undefined, enabled: formattable, pick: (v) => edit(CommandOutlineWidth, { text: v }),
						choices: outlineWidths.map((w) => ({ value: w, label: w.replace("pt", " pt") })) }],
			];
		case "insert": {
			// the GUI's Insert (appui.tabs): Slides, Tables, Images,
			// Illustrations, Text, Links, Table Layout
			const tableSelected = () => selected.length === 1 && !!view?.shapes?.[selected[0]]?.table;
			const tableEdit = (id: string, label: string, title: string, basic: boolean): Item =>
				({ id, label, title, basic, run: () => tableLayout(id), enabled: tableSelected });
			return [
				[{ id: "home.newslide", label: "New slide", title: "New slide (Ctrl+M)", basic: true, run: () => edit(CommandNewSlide), enabled: has }],
				[{ id: "insert.tables", label: "Table", basic: true, run: () => undefined, enabled: has, choices: tableSizes.map((v) => ({ value: v, label: v.replace("x", " × ") + " table" })) }],
				[{ id: "insert.picture", label: "Picture", basic: true, run: () => $("picture").click(), enabled: has }],
				[{ id: "insert.shapes", label: "Shapes", basic: true, run: () => undefined, enabled: has, choices: shapes.map(([value, label]) => ({ value, label })) },
					{ id: "insert.charts", label: "Chart", basic: true, run: () => undefined, enabled: has, choices: chartTypes.map((v) => ({ value: v, label: title(v) + " chart" })) },
					{ id: "chart.editdata", label: "Edit Data", title: "The selected chart's type, title and data (Enter)", basic: true, run: () => editGrid(selected[0]), enabled: () => selected.length === 1 && !!view?.shapes?.[selected[0]]?.chart }],
				[{ id: "insert.textbox", label: "Text box", basic: true, run: () => edit("insert.textbox"), enabled: has }],
				[{ id: "insert.link", label: "Link", title: "Link (Ctrl+K)", basic: true, run: insertLink, enabled: () => !!editing }],
				[tableEdit("table.insertrow", "Row below", "Insert row below", true), tableEdit("table.insertrowabove", "Row above", "Insert row above", false),
					tableEdit("table.insertcolumn", "Column right", "Insert column right", true), tableEdit("table.deleterow", "Delete row", "Delete row", true)],
			];
		}
		case "design":
			return [
				templates.map((t) => ({ id: "theme." + t.id, label: t.title, title: t.description, basic: true, swatch: t.colors ?? [], gallery: "design.themes",
					run: () => edit(CommandTheme, { text: t.id }), checked: () => view?.theme === t.id, enabled: has })),
				[{ id: "design.size16x9", label: "Widescreen (16:9)", basic: true, run: () => edit(CommandSize, { text: "16:9" }), checked: () => view?.slideSize === "16:9", enabled: has },
					{ id: "design.size4x3", label: "Standard (4:3)", basic: true, run: () => edit(CommandSize, { text: "4:3" }), checked: () => view?.slideSize === "4:3", enabled: has }],
			];
		case "transitions":
			return [
				transitions.map((t) => ({ id: "transition." + t, label: title(t), gallery: "transitions.gallery", run: () => edit(CommandTransition, { text: t }),
					checked: () => (info()?.transition || "none") === t, enabled: has })),
				[{ id: "transitions.applyall", label: "Apply to all", run: () => edit(CommandTransitionAll, { text: info()?.transition || "none" }), enabled: has }],
			];
		case "animations":
			return [effects.map((e) => ({ id: "animate." + e, label: title(e), gallery: "animations.gallery", run: () => edit(CommandAnimate, { text: e }),
				checked: () => box() && (view?.shapes?.[selected[0]]?.animation || "none") === e, enabled: () => box() && !editing }))];
		case "slideshow":
			return [
				[{ id: "slideshow.frombeginning", label: "From Beginning", title: "From beginning (F5)", basic: true, run: () => present(-1), enabled: has },
					{ id: "slideshow.fromcurrent", label: "From Current Slide", title: "From current slide (Shift+F5)", basic: true, run: () => present(slide), enabled: has }],
				[{ id: "slideshow.setup", label: "Set Up Slide Show", basic: true, run: setUpShow, enabled: () => !!state },
					{ id: "slideshow.presenter", label: "Presenter View", title: "The presenter view when a show starts (the notes, the next slide, the timer)", basic: true,
						run: () => setPresenter(!state?.settings.presenter), checked: () => !!state?.settings.presenter, enabled: () => !!state },
					{ id: "slideshow.hide", label: "Hide slide", basic: true, run: () => edit("slideshow.hide"), checked: () => !!info()?.hidden, enabled: has }],
			];
		case "view":
			return [
				[{ id: "view.normal", label: "Normal", basic: true, run: () => setSorter(false), checked: () => !sorter, enabled: has },
					{ id: "view.sorter", label: "Slide Sorter", basic: true, run: () => setSorter(true), checked: () => sorter, enabled: has }],
				[{ id: "view.switchwindows", label: "Switch Windows", title: "Show another open presentation (Ctrl+F6, Ctrl+Shift+F6)", basic: true, run: () => switchWindows(), enabled: () => (state?.sessions?.length ?? 0) > 1 },
					{ id: "view.menubar", label: "Menu bar", title: "The classic menu bar above the ribbon", run: () => setMenuBarOption(!state?.settings.menuBar),
						checked: () => !!state?.settings.menuBar, enabled: () => !!state }],
			];
	}
	return [];
}

// sorter: View > Slide sorter (office-ux.md 5.5 task 4): the slides'
// thumbnails as a grid filling the page; a click shows a slide, a drag
// puts it elsewhere, the arrows show one, Ctrl+arrows move it, Delete
// deletes it, Ctrl+D duplicates it, Enter or a double click opens it.
let sorter = false;

function setSorter(on: boolean): void {
	sorter = on;
	$("work").classList.toggle("sorter", on);
	if (on) {
		selected = [];
		stopEditing();
		$("rail").tabIndex = -1;
		$("rail").focus();
	} else {
		void renderStage();
	}
	renderRibbon();
	void renderRail();
}

// sorterColumns is how many thumbnails a row of the sorter holds.
function sorterColumns(): number {
	const thumbs = [...$("rail").querySelectorAll<HTMLElement>(".thumb")];
	if (thumbs.length < 2) return 1;
	const top = thumbs[0].offsetTop;
	const n = thumbs.findIndex((t) => t.offsetTop !== top);
	return n < 0 ? thumbs.length : n;
}

// moveSlide moves the shown slide to another place (after the slide
// shown is the one moved).
function moveSlide(to: number): void {
	const n = view?.slides?.length ?? 0;
	to = Math.max(0, Math.min(n - 1, to));
	if (to === slide) return;
	edit(CommandMoveSlide, { by: to - slide });
}

function renderTabs(): void {
	const advanced = !!state?.settings.advanced;
	for (const button of document.querySelectorAll<HTMLElement>("nav.tabs [data-tab]")) {
		button.hidden = button.dataset.advanced === "true" && !advanced;
		button.setAttribute("aria-selected", String(button.dataset.tab === tab));
	}
	if (!advanced && (tab === "transitions" || tab === "animations")) tab = "home";
}

function renderRibbon(): void {
	const ribbon = $("ribbon");
	const advanced = !!state?.settings.advanced;
	ribbon.replaceChildren();
	for (const group of groups()) {
		const items = group.filter((item) => advanced || item.basic);
		if (items.length === 0) continue;
		const element = document.createElement("div");
		element.className = "group";
		for (const item of items) {
			if (item.options) {
				const select = document.createElement("select");
				select.dataset.id = item.id;
				select.title = item.title ?? item.label;
				select.setAttribute("aria-label", item.label);
				const value = item.value?.() ?? "";
				const options = item.options();
				if (value && !options.some(([v]) => v === value)) options.unshift([value, value]);
				if (!value) options.unshift(["", ""]);
				for (const [v, label] of options) {
					const option = document.createElement("option");
					option.value = v;
					option.textContent = label;
					select.appendChild(option);
				}
				select.value = value;
				select.disabled = item.enabled ? !item.enabled() : !current;
				select.addEventListener("change", () => {
					if (select.value) item.pick?.(select.value);
				});
				element.appendChild(select);
				continue;
			}
			if (item.choices) {
				const select = document.createElement("select");
				select.dataset.id = item.id;
				select.setAttribute("aria-label", item.label);
				const first = document.createElement("option");
				first.textContent = item.label;
				first.value = "";
				select.appendChild(first);
				for (const choice of item.choices) {
					const option = document.createElement("option");
					option.value = choice.value;
					option.textContent = choice.label;
					select.appendChild(option);
				}
				select.disabled = item.enabled ? !item.enabled() : !current;
				select.addEventListener("change", () => {
					const value = select.value;
					select.value = "";
					if (value) choose(item, value);
				});
				element.appendChild(select);
				continue;
			}
			const button = document.createElement("button");
			if (item.swatch && item.swatch.length > 0) {
				for (const color of item.swatch.slice(0, 3)) {
					const swatch = document.createElement("span");
					swatch.className = "swatch";
					swatch.style.background = color;
					button.appendChild(swatch);
				}
			}
			button.appendChild(document.createTextNode(item.label));
			button.dataset.id = item.id;
			if (item.gallery && !element.querySelector(`[data-gallery="${item.gallery}"]`)) button.dataset.gallery = item.gallery;
			button.title = item.title ?? item.label;
			if (item.class) button.className = item.class;
			if (item.checked) button.setAttribute("aria-pressed", String(item.checked()));
			button.disabled = item.enabled ? !item.enabled() : !current;
			button.addEventListener("mousedown", (event) => event.preventDefault()); // the text keeps its selection
			button.addEventListener("click", () => item.run());
			element.appendChild(button);
		}
		ribbon.appendChild(element);
	}
	renderTabs();
	renderMenuBar();
}

// choose runs a drop-down's choice (the ribbon's select, the menu bar's row).
function choose(item: Item, value: string): void {
	if (item.pick) item.pick(value);
	else if (item.id === "home.newslidegallery") edit(CommandNewSlide, { text: value });
	else if (item.id === "home.layout") edit(CommandLayout, { text: value });
	else if (item.id === "home.shapes" || item.id === "insert.shapes") edit(CommandShape, { text: value });
	else if (item.id === "insert.tables") edit(CommandTable, { text: value });
	else if (item.id === "insert.charts") edit(CommandChart, { text: value });
}

// clipboard is Home › Cut and Copy (the GUI's buttons; Ctrl+X, Ctrl+C):
// the text selected where a caret is (the browser's own cut and copy, so
// the text's cut goes through the daemon as Ctrl+X does), else the
// shapes selected, else in the sorter the slide shown.
function clipboard(cut: boolean): void {
	if (editing || document.activeElement === notesText) {
		document.execCommand(cut ? "cut" : "copy");
		return;
	}
	if (sorter) void copySlides(cut).catch(failed);
	else if (selected.length > 0) void copyShapes(cut).catch(failed);
}

// tableLayout is Insert › Table Layout on the selected table (the GUI's
// table.insertrow, table.insertrowabove, table.insertcolumn,
// table.deleterow, which act at the caret's cell): the page puts no caret
// in a table's cells (they are edited in Edit Table), so they act as with
// the caret in the table's last cell, as one command (one undo step).
function tableLayout(id: string): void {
	const i = selected[0];
	const table = view?.shapes?.[i]?.table;
	if (selected.length !== 1 || !table || table.length === 0) return;
	let rows = table.map((r) => [...(r ?? [])]);
	const width = Math.max(...rows.map((r) => r.length));
	const empty = () => Array.from({ length: width }, () => "");
	switch (id) {
		case "table.insertrow":
			rows.push(empty());
			break;
		case "table.insertrowabove":
			rows.splice(rows.length - 1, 0, empty());
			break;
		case "table.insertcolumn":
			rows = rows.map((r) => [...r, ""]);
			break;
		case "table.deleterow":
			if (rows.length < 2) return;
			rows.pop();
			break;
	}
	edit(CommandTableCells, { text: JSON.stringify(rows) }, { slide, shapes: [i], selection: { anchor: { c: "", at: 0 }, head: { c: "", at: 0 } } });
}

// setPresenter is Slide Show › Presenter View (the GUI's toggle, kept in
// the daemon's settings): a show starts in the presenter view.
function setPresenter(on: boolean): void {
	if (!api || !state) return;
	const next = { ...state.settings, presenter: on };
	state.settings = next;
	renderRibbon();
	api.SetSettings(next).catch(failed);
}

// setUpShow is Slide Show › Set Up Slide Show (the GUI's dialog): where
// the slides show, and the presenter view. A browser shows the slides in
// its window, full screen; a second screen or a phone takes the presenter
// view in a window of its own.
function setUpShow(): void {
	if (!state || document.querySelector("dialog#setup")) return;
	const { dialog, body } = showPanel("setup", "Set Up Slide Show");
	const where = document.createElement("p");
	where.textContent = "Show the slides on: this window, full screen.";
	const row = document.createElement("label");
	const box = document.createElement("input");
	box.type = "checkbox";
	box.id = "setupPresenter";
	box.checked = !!state.settings.presenter;
	row.append(box, document.createTextNode(" Presenter view (the notes, the next slide, the timer)"));
	const hint = document.createElement("p");
	hint.className = "om-note";
	hint.textContent = "With one window the presenter view is a switch in the show (V or Alt+F5). For another screen or a phone:";
	const other = document.createElement("button");
	other.type = "button";
	other.textContent = "Presenter view in a new window";
	other.addEventListener("click", () => {
		dialog.close();
		openPresenter();
	});
	const buttons = dialog.querySelector(".om-buttons") as HTMLElement; // the panel's: OK and Cancel, as the GUI's
	const ok = document.createElement("button");
	ok.type = "button";
	ok.className = "primary";
	ok.textContent = "OK";
	ok.addEventListener("click", () => {
		dialog.close();
		if (box.checked !== !!state?.settings.presenter) setPresenter(box.checked);
	});
	const cancel = document.createElement("button");
	cancel.type = "button";
	cancel.textContent = "Cancel";
	cancel.addEventListener("click", () => dialog.close());
	buttons.replaceChildren(ok, cancel);
	body.append(where, row, hint, other);
	box.focus();
}

// --- key tips: Alt alone (pressed and let go) or F10, then letters (the GUI's) ---

let tipsLevel = 0; // 0: none, 1: the tabs, 2: the tab's controls
let tipsTyped = "";

function layerName(): string {
	return state?.settings.advanced ? "advanced" : "basic";
}

// tipTargets are the elements the level's tips sit on, with their tips (a
// gallery's on its first item).
function tipTargets(): [HTMLElement, string][] {
	const out: [HTMLElement, string][] = [];
	if (tipsLevel === 1) {
		for (const t of tabsInfo[layerName()] ?? []) {
			if (t.id === "file") continue; // no key tip on File: Alt+F (the GUI's, the owner 2026-11-15/17)
			const element = document.querySelector<HTMLElement>(`nav.tabs [data-tab="${t.id}"]`);
			if (element && !element.hidden) out.push([element, t.tip]);
		}
	} else if (tipsLevel === 2) {
		const tips = itemTips[layerName()]?.[tab] ?? {};
		for (const element of $("ribbon").querySelectorAll<HTMLElement>("[data-id]")) {
			const tip = tips[element.dataset.gallery ?? element.dataset.id ?? ""];
			if (tip) out.push([element, tip]);
		}
	}
	return out;
}

function drawTips(): void {
	for (const badge of document.querySelectorAll(".keytip")) badge.remove();
	for (const [element, tip] of tipTargets()) {
		if (!tip.startsWith(tipsTyped)) continue;
		const badge = document.createElement("span");
		badge.className = "keytip";
		badge.textContent = tip;
		badge.setAttribute("aria-hidden", "true");
		const r = element.getBoundingClientRect();
		badge.style.left = `${r.left + r.width / 2 - 8}px`;
		badge.style.top = `${r.bottom - 6}px`;
		document.body.appendChild(badge);
	}
	document.body.classList.toggle("tips", tipsLevel > 0);
}

function startTips(): void {
	if (mode !== "edit" || !$("show").hidden) return;
	tipsLevel = 1;
	tipsTyped = "";
	drawTips();
}

function stopTips(): void {
	tipsLevel = 0;
	tipsTyped = "";
	drawTips();
}

// tipKey takes a key while the tips show: a letter of a tip, Escape a
// level back; true when it took it.
function tipKey(event: KeyboardEvent): boolean {
	if (tipsLevel === 0) return false;
	if (event.key === "Escape") {
		tipsTyped = "";
		tipsLevel--;
		drawTips();
		return true;
	}
	if (event.key.length !== 1 || event.ctrlKey || event.metaKey) {
		if (event.key !== "Alt") stopTips();
		return event.key === "Alt";
	}
	tipsTyped += event.key.toUpperCase();
	const targets = tipTargets();
	const hit = targets.find(([, tip]) => tip === tipsTyped);
	if (hit) {
		const [element] = hit;
		if (tipsLevel === 1) {
			tab = element.dataset.tab ?? tab;
			renderRibbon();
			dropRibbon(); // a collapsed ribbon shows its controls' tips
			tipsLevel = 2;
			tipsTyped = "";
			drawTips();
			return true;
		}
		stopTips();
		if (element.tagName === "SELECT") {
			element.focus();
			try {
				(element as HTMLSelectElement & { showPicker?: () => void }).showPicker?.();
			} catch {
				// a picker shown only on a click: the focus says where it is
			}
		} else if (element.dataset.gallery) {
			element.focus(); // a gallery: its items, to pick from
		} else {
			element.click();
		}
		return true;
	}
	if (!targets.some(([, tip]) => tip.startsWith(tipsTyped))) tipsTyped = "";
	drawTips();
	return true;
}

// Alt alone (pressed, then let go with nothing between) shows the tips, or
// takes them away; so does F10.
onAltAlone(() => {
	if (mode !== "edit" || !$("show").hidden || menuShown() || document.querySelector("dialog[open]")) return;
	if (tipsLevel > 0) stopTips();
	else startTips();
});
window.addEventListener("blur", stopTips);
window.addEventListener("resize", () => tipsLevel > 0 && drawTips());

for (const button of document.querySelectorAll<HTMLElement>("nav.tabs [data-tab]")) {
	button.addEventListener("click", () => {
		tab = button.dataset.tab ?? "home";
		renderRibbon();
	});
}
setupCollapse("office-present", $("ribbon"), $("tabs"));

// --- the classic menu bar (an Advanced option, the GUI's: ribbon.Menus()) ---------------------
//
// A menu per tab, its groups parted by separators; a drop-down's choices
// as a submenu, a box (font, size) as "Label…" focusing it on its tab.

const tabNames: [string, string][] = [["home", "Home"], ["insert", "Insert"], ["design", "Design"], ["transitions", "Transitions"],
	["animations", "Animations"], ["slideshow", "Slide Show"], ["view", "View"]];

// itemWords are an item's words as the GUI's menus say them: its
// command's label (the registry's, commands.ts), else its own.
function itemWords(id: string, label: string): string {
	return commandList.find((c) => c.id === id)?.label ?? label.replace(/…$/, "");
}

// itemKey is the item's command's first GUI key a tab can take.
function itemKey(id: string): string | undefined {
	return firstKey(commandList.find((c) => c.id === id)?.keys) || undefined;
}

function barTabs(): BarTab[] {
	return tabNames.map(([id, label]) => ({
		label,
		groups: () => groups(id).map((group) => {
			const out: BarItem[] = [];
			for (const item of group) {
				const disabled = item.enabled ? !item.enabled() : !current;
				const row: BarItem = item.options
					? { label: itemWords(item.id, item.label), box: true, disabled, run: () => {
						tab = id;
						renderRibbon();
						dropRibbon();
						$("ribbon").querySelector<HTMLElement>(`select[data-id="${item.id}"]`)?.focus();
					} }
					: item.choices
						? { label: itemWords(item.id, item.label), disabled, rows: item.choices.map((c) => ({ label: c.label, run: () => choose(item, c.value) })) }
						: { label: itemWords(item.id, item.label), keys: itemKey(item.id), checked: item.checked?.(), disabled, run: () => item.run() };
				// a gallery's items are one submenu, as the GUI's Menus() makes it
				if (item.gallery) {
					const last = out[out.length - 1];
					const gallery = last?.rows && last.label === itemWords(item.gallery, item.gallery) ? last : undefined;
					if (gallery) gallery.rows!.push(row);
					else out.push({ label: itemWords(item.gallery, item.gallery), rows: [row] });
					continue;
				}
				out.push(row);
			}
			return out;
		}),
	}));
}

function renderMenuBar(): void {
	setMenuBar($("menubar"), state?.settings.advanced && state.settings.menuBar ? barTabs : null);
}

// setMenuBarOption turns the classic menu bar on or off (Settings, View ›
// Menu bar), kept in the daemon's settings for every UI.
function setMenuBarOption(on: boolean): void {
	if (!api || !state) return;
	const settings = { ...state.settings, menuBar: on };
	state.settings = settings;
	renderRibbon();
	api.SetSettings(settings).catch(failed);
}
$("file-tab").addEventListener("click", (event) => showFileMenu(event.detail === 0));
$("present").addEventListener("click", () => present(-1));

function setAdvanced(on: boolean): void {
	if (!api || !state) return;
	const settings = { ...state.settings, advanced: on };
	state.settings = settings;
	renderRibbon();
	renderQuick();
	api.SetSettings(settings).catch(failed);
}

// --- bars, sessions, footer ----------------------------------------------------------------

function renderSessions(): void {
	const select = $("sessions") as HTMLSelectElement;
	select.replaceChildren();
	for (const s of state?.sessions ?? []) {
		const option = document.createElement("option");
		option.value = s.id;
		option.textContent = (s.dirty ? "• " : "") + s.title;
		select.appendChild(option);
	}
	select.value = current;
	const s = session();
	$("title").textContent = s ? s.title + (s.imported ? ` (imported from .${s.imported})` : "") : "No presentation";
	$("saved").textContent = s ? (s.dirty ? "Unsaved changes" : s.path ? "Saved" : "") : "";
	document.title = (s?.title ?? "Present") + " - Present";
}

$("sessions").addEventListener("change", (event) => showDeck((event.target as HTMLSelectElement).value));

// stepDeck shows the next open deck (by 1) or the previous (-1):
// Ctrl+F6 and Ctrl+Shift+F6 (the browser keeps Ctrl+Tab).
function stepDeck(by: number): void {
	const sessions = state?.sessions ?? [];
	if (sessions.length < 2) return;
	const at = sessions.findIndex((s) => s.id === current);
	showDeck(sessions[(at + by + sessions.length) % sessions.length].id);
}

// switchWindows is View > Switch Windows: the switcher of open decks (the
// GUI's tabs), opened.
function switchWindows(): void {
	const select = $("sessions") as HTMLSelectElement & { showPicker?: () => void };
	select.focus();
	try {
		select.showPicker?.();
	} catch {
		// a picker shown only on a click: the focus says where it is
	}
}

// showDeck shows an open deck.
function showDeck(id: string): void {
	current = id;
	slide = 0;
	selected = [];
	editing = null;
	staleAll = true;
	void refreshView().then(() => {
		renderSessions();
		renderBars();
	});
}

function renderBars(): void {
	const bars = $("bars");
	bars.replaceChildren();
	const s = session();
	const bar = (text: string, ...buttons: [string, () => void][]) => {
		const element = document.createElement("div");
		element.className = "bar";
		const label = document.createElement("span");
		label.textContent = text;
		element.appendChild(label);
		const grow = document.createElement("span");
		grow.className = "grow";
		element.appendChild(grow);
		for (const [t, run] of buttons) {
			const button = document.createElement("button");
			button.textContent = t;
			button.addEventListener("click", run);
			element.appendChild(button);
		}
		bars.appendChild(element);
	};
	if (s && ((s.compat && s.compat.length > 0) || s.imported) && !dismissedCompat.has(s.id)) {
		const lines = s.compat ?? [];
		const more = lines.length > 0 ? `${lines[0]}${lines.length > 1 ? ` (and ${lines.length - 1} more)` : ""}` : "";
		// a format only read (.ppt, .key): it opens read only
		const intro = s.imported ? `A .${s.imported} file is only read here: Save As writes another format, the original is never written over.` +
			(lines.length > 0 ? " What it holds that can't be read or edited exactly:" : "")
			: "Saving keeps the file's format. What it holds that can't be edited or written exactly:";
		bar(s.imported ? `This .${s.imported} file opens read only (Save As writes another format)${more ? ": " + more : ""}.` : `This file holds what can't be saved back exactly: ${more}.`,
			["Details", () => window.alert(intro + (lines.length > 0 ? "\n\n- " + lines.join("\n- ") : ""))],
			["Dismiss", () => { dismissedCompat.add(s.id); renderBars(); }]);
	}
	if (s?.notice) bar(s.notice);
	for (const r of state?.recovered ?? []) {
		bar(`Recovered: ${r.title} had changes that were not saved when the app stopped.`,
			["Open", () => recover(r.id, false)], ["Discard", () => recover(r.id, true)]);
	}
	const show = running();
	if (show && $("show").hidden) {
		bar(`A slide show of this presentation is running (slide ${show.number} of ${show.total}).`,
			["Show it here", () => enterShow()], ["Presenter view", openPresenter], ["End it", () => step(ShowEnd)]);
	}

}

function renderFooter(): void {
	const s = session();
	const info = view?.slides?.[slide];
	$("where").textContent = view ? `Slide ${slide + 1} of ${view.slides?.length ?? 0}${info?.hidden ? " (hidden)" : ""}` : "";
	$("layoutName").textContent = layouts.find(([id]) => id === info?.layout)?.[1] ?? info?.layout ?? "";
	const format = state?.formats?.find((f) => f.id === s?.format);
	$("format").textContent = format ? `${format.name} (${format.ext})` : "";
	renderStatus();
}

function renderStatus(): void {
	const status = $("status");
	status.classList.toggle("problem", link.problem);
	status.textContent = link.text || (state && state.clients > 1 ? `${state.clients} UIs open` : "");
}

let toastTimer = 0;
function toast(text: string): void {
	const element = $("toast");
	element.textContent = text;
	element.classList.add("shown");
	clearTimeout(toastTimer);
	toastTimer = window.setTimeout(() => element.classList.remove("shown"), 4000);
}

// --- actions -------------------------------------------------------------------------------

function newDeck(template: string): void {
	if (!api) return;
	api.New({ template }).then((s) => {
		current = s.id;
		slide = 0;
		selected = [];
		editing = null;
		return refreshView();
	}).catch(failed);
}

function save(): void {
	queue = queue.then(async () => {
		if (!api || !current) return;
		const result = await api.Save({ session: current });
		if (result.needsSaveAs) saveAs();
		else toast("Saved " + baseName(result.path ?? ""));
	}).catch(failed);
}

function baseName(path: string): string {
	return path.split(/[\\/]/).pop() ?? path;
}

// saveSuggestion is Save As's first answer: the file's path, else, for a
// deck never saved, its title (with .xdeck) in the daemon's SaveFolder (the
// user's Documents folder, else home: the owner, 2026-11-19), as the GUI
// and the TUI suggest.
function saveSuggestion(s: Session): string {
	if (s.path) return s.path;
	const name = /\.[^./\\]+$/.test(s.title) ? s.title : s.title + ".xdeck";
	const folder = state?.saveFolder;
	if (!folder) return name;
	const separator = folder.includes("\\") && !folder.includes("/") ? "\\" : "/";
	return folder.replace(/[\\/]+$/, "") + separator + name;
}

function saveAs(path?: string, confirm = false): void {
	const s = session();
	if (!api || !s) return;
	const suggested = path ?? saveSuggestion(s);
	const name = path ?? window.prompt("Save As: the file's path on the daemon's machine (its extension picks the format: .xdeck .pptx .odp)", suggested.includes(".") ? suggested : suggested + ".xdeck");
	if (!name) return;
	queue = queue.then(async () => {
		if (!api) return;
		const result = await api.SaveAs({ session: s.id, path: name, confirm });
		if (result.saved) {
			toast("Saved " + baseName(result.path ?? name));
			return;
		}
		if (result.lost && result.lost.length > 0) {
			// as the GUI's: Yes, No (the .xdeck), Cancel; it opens on No (the owner, 2026-11-20)
			const format = (result.path ?? name).replace(/^.*\./, "").toUpperCase();
			const choice = await askLossy(`Save as ${format}?`, `${format} can't hold some of this presentation:\n\n- ${result.lost.join("\n- ")}\n\nYes saves as ${format}; No keeps the Presentation format (.xdeck).`, true);
			if (choice === "yes") saveAs(result.path ?? name, true);
			else if (choice === "no") saveAs((result.path ?? name).replace(/\.[^./\\]+$/, "") + ".xdeck", true);
		}
	}).catch(failed);
}

// download saves a copy to the person's machine: a format, PDF (handouts,
// notes pages) or the shown slide's picture.
function download(format: string, handouts = 0, notes = false): void {
	const s = session();
	if (!api || !s) return;
	queue = queue.then(async () => {
		if (!api) return;
		const result = await api.Export({ session: s.id, format, handouts, notes, slide });
		const type = format === "pdf" ? "application/pdf" : format === "png" ? "image/png" : format === "svg" ? "image/svg+xml" : "application/octet-stream";
		const url = URL.createObjectURL(new Blob([fromBase64(result.data ?? "")], { type }));
		const a = document.createElement("a");
		a.href = url;
		a.download = result.name;
		document.body.appendChild(a);
		a.click();
		a.remove();
		setTimeout(() => URL.revokeObjectURL(url), 30000);
		// what the PDF could not hold, in the GUI's words (goframework R180)
		if (result.notes?.length) toast(`Exported ${result.name}${result.pages ? `, ${result.pages} ${result.pages === 1 ? "page" : "pages"}` : ""}. ${result.notes.join("; ")}`);
	}).catch(failed);
}

// printPDF opens the deck's PDF (slides, handouts, notes pages) in a new
// tab, whose viewer prints it.
function printPDF(handouts: number, notes: boolean): void {
	const s = session();
	if (!api || !s) return;
	const opened = window.open("", "_blank");
	queue = queue.then(async () => {
		if (!api) return;
		const result = await api.Export({ session: s.id, format: "pdf", handouts, notes });
		const url = URL.createObjectURL(new Blob([fromBase64(result.data ?? "")], { type: "application/pdf" }));
		if (opened) opened.location.href = url;
		else window.open(url, "_blank");
	}).catch(failed);
}

function fromBase64(text: string): Uint8Array<ArrayBuffer> {
	const binary = atob(text);
	const out = new Uint8Array(binary.length);
	for (let i = 0; i < binary.length; i++) out[i] = binary.charCodeAt(i);
	return out;
}

// openFile opens a file by the daemon. An encrypted one (.ppt, .odp)
// asks for its password (askPassword), again while it is wrong; Cancel
// opens nothing (undefined). The password is sent once a try, in Open's
// input over the session's connection (never in a URL), and dropped.
async function openFile(input: OpenInput, name: string): Promise<Session | undefined> {
	let wrong = false;
	for (;;) {
		try {
			return await api!.Open(input);
		} catch (error) {
			if (!(error instanceof RemoteError) || !(error.is(CodeNeedsPassword) || error.is(CodeWrongPassword))) throw error;
			wrong = error.is(CodeWrongPassword);
		} finally {
			delete input.password;
		}
		const typed = await askPassword(name, wrong);
		if (typed === null) return undefined;
		input.password = toBase64(new TextEncoder().encode(typed));
	}
}

// askPassword shows the password dialog: a masked input the browser keeps
// no history of (autocomplete off, in no form); the password typed, or
// null for Cancel (or Escape). wrong says the last one did not open it.
function askPassword(name: string, wrong: boolean): Promise<string | null> {
	const dialog = $("password") as HTMLDialogElement;
	const input = $("passwordInput") as HTMLInputElement;
	$("passwordText").textContent = `“${name}” is protected by a password. Type it to open the file.`;
	$("passwordProblem").textContent = wrong ? "That password doesn't open it. Try again." : "";
	input.value = "";
	return new Promise((resolve) => {
		const finish = (typed: string | null) => {
			dialog.removeEventListener("keydown", keys);
			$("passwordOpen").removeEventListener("click", open);
			$("passwordCancel").removeEventListener("click", cancel);
			dialog.removeEventListener("cancel", cancel);
			input.value = "";
			if (dialog.open) dialog.close();
			resolve(typed);
		};
		const open = () => {
			if (input.value !== "") finish(input.value);
		};
		const cancel = (event?: Event) => {
			event?.preventDefault();
			finish(null);
		};
		const keys = (event: KeyboardEvent) => {
			event.stopPropagation(); // the page's shortcuts stay out of it
			if (event.key === "Enter" && event.target === input) {
				event.preventDefault();
				open();
			}
		};
		dialog.addEventListener("keydown", keys);
		$("passwordOpen").addEventListener("click", open);
		$("passwordCancel").addEventListener("click", cancel);
		dialog.addEventListener("cancel", cancel);
		dialog.showModal();
		input.focus();
	});
}

function toBase64(data: Uint8Array): string {
	let binary = "";
	for (let i = 0; i < data.length; i += 0x8000) binary += String.fromCharCode(...data.subarray(i, i + 0x8000));
	return btoa(binary);
}

// askLossy asks before a save in a format that cannot hold all of it:
// Yes, No and (withCancel) Cancel, as the GUI's question; it opens on No,
// Yes keeping its accent (the owner, 2026-11-20: a lossy save is
// destructive). Escape is Cancel (No where there is no Cancel).
function askLossy(title: string, text: string, withCancel: boolean): Promise<"yes" | "no" | "cancel"> {
	const dialog = $("lossyAsk") as HTMLDialogElement;
	$("lossyAskTitle").textContent = title;
	$("lossyAskText").textContent = text;
	$("lossyAskCancel").hidden = !withCancel;
	return new Promise((resolve) => {
		const finish = (choice: "yes" | "no" | "cancel") => {
			$("lossyAskYes").removeEventListener("click", yes);
			$("lossyAskNo").removeEventListener("click", no);
			$("lossyAskCancel").removeEventListener("click", cancel);
			dialog.removeEventListener("cancel", cancel);
			dialog.removeEventListener("keydown", keys);
			if (dialog.open) dialog.close();
			resolve(choice);
		};
		const yes = () => finish("yes");
		const no = () => finish("no");
		const cancel = (event?: Event) => {
			event?.preventDefault();
			finish(withCancel ? "cancel" : "no");
		};
		const keys = (event: KeyboardEvent) => event.stopPropagation(); // the page's shortcuts stay out of it
		$("lossyAskYes").addEventListener("click", yes);
		$("lossyAskNo").addEventListener("click", no);
		$("lossyAskCancel").addEventListener("click", cancel);
		dialog.addEventListener("cancel", cancel);
		dialog.addEventListener("keydown", keys);
		dialog.showModal();
		$("lossyAskNo").focus();
	});
}

// askClose asks what to do with a changed deck's changes as it closes, as
// the GUI and the TUI do: "save", "discard" (Don't save), or "cancel"
// (Cancel or Escape).
function askClose(title: string): Promise<"save" | "discard" | "cancel"> {
	const dialog = $("closeAsk") as HTMLDialogElement;
	$("closeAskText").textContent = `Save changes to “${title}”?`;
	return new Promise((resolve) => {
		const finish = (choice: "save" | "discard" | "cancel") => {
			$("closeAskSave").removeEventListener("click", save_);
			$("closeAskDiscard").removeEventListener("click", discard);
			$("closeAskCancel").removeEventListener("click", cancel);
			dialog.removeEventListener("cancel", cancel);
			dialog.removeEventListener("keydown", keys);
			if (dialog.open) dialog.close();
			resolve(choice);
		};
		const save_ = () => finish("save");
		const discard = () => finish("discard");
		const cancel = (event?: Event) => {
			event?.preventDefault();
			finish("cancel");
		};
		const keys = (event: KeyboardEvent) => event.stopPropagation(); // the page's shortcuts stay out of it
		$("closeAskSave").addEventListener("click", save_);
		$("closeAskDiscard").addEventListener("click", discard);
		$("closeAskCancel").addEventListener("click", cancel);
		dialog.addEventListener("cancel", cancel);
		dialog.addEventListener("keydown", keys);
		dialog.showModal();
		$("closeAskSave").focus();
	});
}

// saveForClose saves a deck before it closes: in its file, else by Save
// As (a name asked); true once saved.
async function saveForClose(s: Session): Promise<boolean> {
	if (!api) return false;
	const result = await api.Save({ session: s.id });
	if (!result.needsSaveAs) return true;
	const suggested = saveSuggestion(s);
	const name = window.prompt("Save As: the file's path on the daemon's machine (its extension picks the format: .xdeck .pptx .odp)", suggested.includes(".") ? suggested : suggested + ".xdeck");
	if (!name) return false;
	let saved = await api.SaveAs({ session: s.id, path: name, confirm: false });
	if (!saved.saved && saved.lost && saved.lost.length > 0) {
		const format = (saved.path ?? name).replace(/^.*\./, "").toUpperCase();
		if (await askLossy(`Save as ${format}?`, `${format} can't hold some of this presentation:\n\n- ${saved.lost.join("\n- ")}\n\nYes saves in it anyway.`, false) !== "yes") return false;
		saved = await api.SaveAs({ session: s.id, path: saved.path ?? name, confirm: true });
	}
	return !!saved.saved;
}

// closeDeck closes the deck shown; a changed one asks Save, Don't save or
// Cancel first (Save closes it once saved).
async function closeDeck(): Promise<void> {
	const s = session();
	if (!api || !s) return;
	let discard = false;
	if (s.dirty) {
		const choice = await askClose(s.title);
		if (choice === "cancel") return;
		if (choice === "discard") discard = true;
		else {
			try {
				if (!(await saveForClose(s))) return;
			} catch (error) {
				failed(error);
				return;
			}
		}
	}
	queue = queue.then(async () => {
		if (!api) return;
		try {
			const next = await api.Close({ session: s.id, discard });
			current = next.sessions?.[0]?.id ?? "";
			slide = 0;
			staleAll = true;
			await refreshView();
		} catch (error) {
			if (message(error).startsWith(Unsaved)) toast("Save it first, or close without saving");
			else throw error;
		}
	}).catch(failed);
}

function recover(id: string, discard: boolean): void {
	if (!api) return;
	api.Recover({ id, discard }).then((next) => {
		if (!discard && next.sessions?.length) current = next.sessions[next.sessions.length - 1].id;
		return refreshView();
	}).catch(failed);
}

function insertLink(): void {
	if (!editing) {
		toast("Select the text to link first");
		return;
	}
	const place = currentPlace();
	const address = window.prompt("Link address", "https://");
	if (address && address.trim() !== "https://") edit(CommandLink, { text: address.trim() }, place);
}

function section(): void {
	const name = window.prompt("The section starting at this slide (empty: none)", view?.slides?.[slide]?.section ?? "");
	if (name !== null) edit(CommandSection, { text: name.trim() });
}

$("picture").addEventListener("change", async (event) => {
	const input = event.target as HTMLInputElement;
	const file = input.files?.[0];
	input.value = "";
	if (!file) return;
	const data = toBase64(new Uint8Array(await file.arrayBuffer()));
	edit(CommandPicture, { data, name: file.name, text: file.name.replace(/\.[^.]+$/, "") });
});

$("upload").addEventListener("change", async (event) => {
	const input = event.target as HTMLInputElement;
	const file = input.files?.[0];
	input.value = "";
	if (!file || !api) return;
	try {
		const s = await openFile({ name: file.name, data: toBase64(new Uint8Array(await file.arrayBuffer())) }, file.name);
		if (!s) return; // its password not given: nothing opened
		current = s.id;
		slide = 0;
		closeOpen();
		await refreshView();
	} catch (error) {
		failed(error);
	}
});

// extra are the registry's commands no ribbon item of the page runs, by id.
const extra: Record<string, () => void> = {
	"file.new": () => newDeck(""), "file.open": () => showOpen(), "file.save": () => save(), "file.saveas": () => saveAs(),
	"file.exportpdf": () => download("pdf"), "file.handouts": () => download("pdf", 3), "file.notespages": () => download("pdf", 0, true),
	"file.pictures": () => download("png"), "file.print": () => printPDF(0, false), "file.close": () => void closeDeck(),
	"file.options": () => settings(), "edit.undo": () => undoRedo(true), "edit.redo": () => undoRedo(false),
	"view.nextwindow": () => stepDeck(1), "view.previouswindow": () => stepDeck(-1), "transitions.applyall": () => edit(CommandTransitionAll, { text: view?.slides?.[slide]?.transition || "none" }),
};

// byPrefix are the commands of a family (a drop-down's or a gallery's
// rows): the edit its id's last part makes.
const byPrefix: [string, (rest: string) => void][] = [
	["newslide.", (v) => edit(CommandNewSlide, { text: v })], ["layout.", (v) => edit(CommandLayout, { text: v })],
	["theme.", (v) => edit(CommandTheme, { text: v })], ["shape.", (v) => edit(CommandShape, { text: v })],
	["transition.", (v) => edit(CommandTransition, { text: v })], ["animate.", (v) => edit(CommandAnimate, { text: v })],
	["design.size", (v) => edit(CommandSize, { text: v.replace("x", ":") })], ["format.weight.", (v) => edit(CommandOutlineWidth, { text: v })],
	["home.color.", (v) => edit("home.color." + v)],
];

// action is what the page does for a command of the registry (the GUI's);
// undefined for one it does not offer.
function action(id: string): (() => void) | undefined {
	if (extra[id]) return extra[id];
	for (const [t] of tabNames) for (const group of groups(t)) for (const item of group) {
		if (item.id !== id) continue;
		if (item.options || item.choices) return () => openControl(t, id); // a box or a drop-down: shown on its tab
		return item.run;
	}
	for (const [prefix, run] of byPrefix) if (id.startsWith(prefix)) return () => run(id.slice(prefix.length));
	if (/^table\.\d+x\d+$/.test(id)) return () => edit(CommandTable, { text: id.slice(6) });
	if (/^chart\./.test(id) && chartTypes.includes(id.slice(6))) return () => edit(CommandChart, { text: id.slice(6) });
	const fill = /^format\.(fill|outline)\.(.+)$/.exec(id);
	if (fill) {
		const label = commandList.find((c) => c.id === id)?.label;
		const value = fill[2] === "none" ? "none" : shapeColours.find(([, l]) => l === label)?.[0];
		if (value) return () => edit(fill[1] === "fill" ? CommandFill : CommandOutline, { text: value });
	}
	if (id.startsWith("home.")) return () => edit(id); // the text's own (Highlight): the daemon's, at the place
	return undefined;
}

// openControl shows a tab and opens a box or a drop-down of it.
function openControl(tabID: string, id: string): void {
	tab = tabID;
	renderRibbon();
	dropRibbon();
	const element = $("ribbon").querySelector<HTMLSelectElement & { showPicker?: () => void }>(`select[data-id="${id}"]`);
	if (!element) return;
	element.focus();
	try {
		element.showPicker?.();
	} catch {
		// a picker shown only on a click: the focus says where it is
	}
}

// search is the command search (Alt+Q, the GUI's): every command of the
// registry the page offers, found by its words, keywords and place, with
// its key; Up and Down walk them, Enter or a click runs one.
function search(): void {
	if (document.querySelector("dialog#search")) return;
	const advanced = !!state?.settings.advanced;
	const offered = commandList.filter((c) => action(c.id));
	const { dialog, body } = showPanel("search", "Search for a command");
	const input = document.createElement("input");
	input.type = "text";
	input.placeholder = "Search for a command";
	input.setAttribute("aria-label", "Search for a command");
	input.setAttribute("role", "combobox");
	input.autocomplete = "off";
	const list = document.createElement("div");
	list.className = "om-list";
	list.setAttribute("role", "listbox");
	body.append(input, list);
	let shown: CommandInfo[] = [];
	let at = 0;
	const rank = (c: CommandInfo, q: string): number => {
		const label = c.label.toLowerCase();
		if (!q) return 5;
		if (label.startsWith(q)) return 0;
		if (label.split(/\s+/).some((w) => w.startsWith(q))) return 1;
		if (q.split(/\s+/).every((w) => label.includes(w))) return 2;
		if ((c.keywords ?? []).some((k) => k.startsWith(q) || q.split(/\s+/).every((w) => k.includes(w)))) return 3;
		if ((c.place ?? "").toLowerCase().includes(q)) return 4;
		return -1;
	};
	const run = (c: CommandInfo) => {
		dialog.close();
		action(c.id)?.();
	};
	const draw = () => {
		const q = input.value.trim().toLowerCase();
		shown = offered.map((c) => ({ c, r: rank(c, q) })).filter((x) => x.r >= 0)
			.sort((a, b) => a.r - b.r || a.c.label.localeCompare(b.c.label)).map((x) => x.c).slice(0, 12);
		at = Math.min(at, Math.max(shown.length - 1, 0));
		list.replaceChildren(...shown.map((c, i) => {
			const row = document.createElement("button");
			row.type = "button";
			row.setAttribute("role", "option");
			row.setAttribute("aria-selected", String(i === at));
			const name = document.createElement("span");
			name.textContent = c.label;
			const where = document.createElement("span");
			where.className = "om-note";
			where.textContent = (c.place ? "  " + c.place : "") + (c.advanced && !advanced ? " (Advanced)" : "");
			const key = document.createElement("kbd");
			key.textContent = firstKey(c.keys);
			row.append(name, where, key);
			if (i === at) row.style.background = "var(--checked)";
			row.addEventListener("click", () => run(c));
			return row;
		}));
		if (!shown.length && q) list.append(Object.assign(document.createElement("p"), { className: "om-note", textContent: `No command called “${input.value.trim()}”` }));
	};
	input.addEventListener("input", () => {
		at = 0;
		draw();
	});
	input.addEventListener("keydown", (event) => {
		if (event.key === "ArrowDown" || event.key === "ArrowUp") {
			event.preventDefault();
			at = Math.max(0, Math.min(shown.length - 1, at + (event.key === "ArrowDown" ? 1 : -1)));
			draw();
		} else if (event.key === "Enter" && shown[at]) {
			event.preventDefault();
			run(shown[at]);
		}
	});
	draw();
	input.focus();
}

// --- File, the title bar's buttons, Open, Settings, the search (goframework R296) -------------
//
// File drops the GUI's File menu (its File button, office-shared
// titlebar.Bar.FileMenu): New ▸ (Blank, then the themes), Open…, Save,
// Save as…, Export ▸ (PDF, handouts, notes pages, this slide as a
// picture, then every format a copy can be saved in), Print ▸ (slides,
// handouts, notes pages: the browser's PDF viewer prints), Settings…;
// Alt+F (the owner, 2026-11-17) and a click on File open it. No backstage,
// as the GUI (the owner, 2026-11-15). The header carries the GUI title
// bar's buttons in its order (Office XP's, the default): New ▾, Open,
// Save, Export ▾, Print ▾, Undo, Redo, Present, then Search, Advanced and
// Settings.

function newItems(): MenuItem[] {
	const items: MenuItem[] = [{ label: "Blank presentation", run: () => newDeck("") }];
	if (templates.length > 0) items.push({ separator: true });
	for (const t of templates) items.push({ label: t.title, sub: t.description, run: () => newDeck(t.id) });
	return items;
}

function exportItems(): MenuItem[] {
	const has = !!session();
	const items: MenuItem[] = [
		{ label: "PDF (.pdf)…", disabled: !has, run: () => download("pdf") },
		{ label: "Handouts, 3 slides a page (.pdf)…", disabled: !has, run: () => download("pdf", 3) },
		{ label: "Notes pages (.pdf)…", disabled: !has, run: () => download("pdf", 0, true) },
		{ label: "This slide as a picture (.png)…", disabled: !has, run: () => download("png") },
		{ label: "This slide as a picture (.svg)…", disabled: !has, run: () => download("svg") },
	];
	for (const f of state?.formats ?? []) if (f.save && f.id !== "pdf") items.push({ label: `${f.name} (${f.ext})…`, disabled: !has, run: () => download(f.id) });
	return items;
}

function printItems(): MenuItem[] {
	const has = !!session();
	return [
		{ label: "Print slides…", keys: "Ctrl+P", disabled: !has, run: () => printPDF(0, false) },
		{ label: "Print handouts (3 slides a page, room for notes)…", disabled: !has, run: () => printPDF(3, false) },
		{ label: "Print notes pages…", disabled: !has, run: () => printPDF(0, true) },
	];
}

function fileItems(): MenuItem[] {
	const has = !!session();
	return [
		{ label: "New", submenu: newItems() },
		{ label: "Open…", keys: "Ctrl+O", run: () => showOpen() },
		{ label: "Save", keys: "Ctrl+S", disabled: !has, run: () => save() },
		{ label: "Save as…", keys: "F12", disabled: !has, run: () => saveAs() },
		{ label: "Export", submenu: exportItems() },
		{ label: "Print", submenu: printItems() },
		{ separator: true },
		{ label: "Settings…", run: () => settings() },
	];
}

/** showFileMenu drops File's menu (Alt+F, a click on File). */
function showFileMenu(byKey = true): void {
	if (menuShown()) {
		closeMenus();
		return;
	}
	showMenu($("file-tab"), fileItems(), byKey);
}

function quickButton(label: string, title: string, run: (button: HTMLButtonElement) => void, enabled: () => boolean = () => true): HTMLButtonElement {
	const button = document.createElement("button");
	button.type = "button";
	button.textContent = label;
	button.title = title;
	button.addEventListener("mousedown", (event) => event.preventDefault());
	button.addEventListener("click", () => run(button));
	(button as HTMLButtonElement & { enabled?: () => boolean }).enabled = enabled;
	return button;
}

function renderQuick(): void {
	const quick = $("quick");
	if (quick.childElementCount === 0) {
		const has = () => !!session();
		quick.append(
			quickButton("New ▾", "New presentation, blank or from a template", (b) => showMenu(b, newItems(), false)),
			quickButton("Open", "Open (Ctrl+O)", () => showOpen()),
			quickButton("Save", "Save (Ctrl+S); Save as: F12", () => save(), has),
			quickButton("Export ▾", "Export a copy", (b) => showMenu(b, exportItems(), false), has),
			quickButton("Print ▾", "Print (Ctrl+P: the slides)", (b) => showMenu(b, printItems(), false), has),
			quickButton("Undo", "Undo (Ctrl+Z)", () => undoRedo(true), has),
			quickButton("Redo", "Redo (Ctrl+Y)", () => undoRedo(false), has),
		);
	}
	for (const button of quick.querySelectorAll<HTMLButtonElement & { enabled?: () => boolean }>("button")) button.disabled = !(button.enabled?.() ?? true);
	$("advancedButton").setAttribute("aria-pressed", String(!!state?.settings.advanced));
	($("closeButton") as HTMLButtonElement).disabled = !session();
}

$("advancedButton").addEventListener("click", () => setAdvanced(!state?.settings.advanced));
$("settingsButton").addEventListener("click", () => settings());
// the GUI tab's ×: Close (the browser keeps Ctrl+W)
$("closeButton").addEventListener("click", () => void closeDeck());
$("searchButton").addEventListener("click", () => search());

// Open… (Ctrl+O): a file from this computer, or one the daemon can reach.
let openShown: { dialog: HTMLDialogElement; body: HTMLElement } | undefined;

function showOpen(): void {
	if (openShown) return;
	openShown = showPanel("open", "Open", () => {
		openShown = undefined;
	});
	void renderOpen();
}

function closeOpen(): void {
	openShown?.dialog.close();
}

async function renderOpen(): Promise<void> {
	if (!openShown) return;
	const body = openShown.body;
	if (body.childElementCount > 0) return;
	const row = document.createElement("div");
	row.className = "om-row";
	const upload = document.createElement("button");
	upload.type = "button";
	upload.textContent = "Upload a file from this computer…";
	upload.addEventListener("click", () => $("upload").click());
	row.appendChild(upload);
	const note = document.createElement("p");
	note.className = "om-note";
	note.textContent = "Or a file the daemon can reach:";
	body.append(row, note);
	await folder(body, "");
}

// Settings… (the GUI's Settings): General, Advanced and the presenter
// view; Appearance, the page's theme.
let settingsShown = false;

function settings(): void {
	if (settingsShown || !state) return;
	settingsShown = true;
	const general = document.createElement("div");
	const check = (id: string, label: string, on: boolean, change: (on: boolean) => void) => {
		const row = document.createElement("label");
		const box = document.createElement("input");
		box.type = "checkbox";
		box.id = id;
		box.checked = on;
		box.addEventListener("change", () => change(box.checked));
		row.append(box, document.createTextNode(label));
		general.appendChild(row);
	};
	check("settingsAdvanced", "Advanced: the full ribbon, every tool (Ctrl+Alt+A)", !!state.settings.advanced, (on) => setAdvanced(on));
	check("settingsMenuBar", "A classic menu bar above the ribbon (in Advanced)", !!state.settings.menuBar, (on) => setMenuBarOption(on));
	check("settingsPresenter", "Presenter view when a slide show starts (notes, next slide, timer)", !!state.settings.presenter, (on) => {
		if (!api || !state) return;
		const next = { ...state.settings, presenter: on };
		state.settings = next;
		api.SetSettings(next).catch(failed);
	});
	showSettings("office-present", "Present", general, () => {
		settingsShown = false;
	});
}

applyTheme("office-present");

// folder lists a folder of the daemon's machine for Open.
async function folder(content: HTMLElement, path: string): Promise<void> {
	if (!api) return;
	let listing;
	try {
		listing = await api.Files(path);
	} catch (error) {
		failed(error);
		return;
	}
	let list = content.querySelector<HTMLElement>(".list.files");
	if (!list) {
		list = document.createElement("div");
		list.className = "list files";
		content.appendChild(list);
	}
	list.replaceChildren();
	const where = document.createElement("p");
	where.className = "note";
	where.textContent = listing.path;
	list.appendChild(where);
	const item = (label: string, run: () => void) => {
		const button = document.createElement("button");
		button.textContent = label;
		button.addEventListener("click", run);
		list!.appendChild(button);
	};
	if (listing.parent) item("↑ ..", () => void folder(content, listing.parent!));
	for (const entry of listing.entries ?? []) {
		if (entry.folder) item("📁 " + entry.name, () => void folder(content, entry.path));
		else item(entry.name, () => {
			openFile({ path: entry.path }, entry.name).then((s) => {
				if (!s) return; // its password not given: nothing opened
				current = s.id;
				slide = 0;
				staleAll = true;
				closeOpen();
				return refreshView();
			}).catch(failed);
		});
	}
}

// --- presenting ------------------------------------------------------------------------------

// present starts the daemon's show from a slide (-1: the beginning) and
// shows it full screen here.
function present(from: number): void {
	if (!api || !current) return;
	editing = null;
	starting = true;
	latest = undefined;
	stopTips();
	// Slide Show › Presenter View on: the show starts in the presenter
	// view (the GUI's with one screen; V or Alt+F5 switches)
	showPresenter = !!state?.settings.presenter;
	enterShow();
	api.Present({ session: current, action: ShowStart, slide: from }).then((show) => {
		latest = show;
		renderShow();
	}).catch((error) => {
		starting = false;
		leaveShow();
		failed(error);
	});
}

function enterShow(): void {
	const show = $("show");
	show.hidden = false;
	// the page full screen, not the show alone: the presenter view (V,
	// Alt+F5) draws over the show in the same window
	document.documentElement.requestFullscreen?.().catch(() => undefined);
	renderShow();
}

// hideShow hides the show's screen and leaves full screen: the page
// behind it takes the pointer again.
function hideShow(): void {
	$("show").hidden = true;
	if (mode === "edit") {
		showPresenter = false;
		$("presenter").hidden = true;
	}
	if (document.fullscreenElement) document.exitFullscreen().catch(() => undefined);
}

function leaveShow(): void {
	hideShow();
	if (mode === "edit") {
		renderBars();
		void refreshView();
	}
}

document.addEventListener("fullscreenchange", () => {
	// Escape leaves full screen before the page hears it: the show goes on
	// in the window until Escape is pressed again
});

// step steps the show of the deck shown.
function step(action: string, n = 0): void {
	if (!api || !current) return;
	api.Present({ session: current, action, n }).then(() => {
		if (action === ShowEnd && mode === "edit") leaveShow();
	}).catch(failed);
}

function openPresenter(): void {
	if (!current) return;
	window.open(`${location.pathname}#presenter/${current}`, `presenter-${current}`);
}

// showPresenter: the presenter view in the show's window (the GUI's with
// one screen: V or Alt+F5 switches it, Slide Show › Presenter View starts
// the show in it).
let showPresenter = false;

// notesScale is the presenter view's notes' size (+ and -, the GUI's).
let notesScale = 1;

function togglePresenter(): void {
	if (mode !== "edit") return; // the audience's and the presenter's own windows
	showPresenter = !showPresenter;
	presenterKey = "";
	if (!showPresenter) $("presenter").hidden = true;
	showKey = "";
	renderShow();
}

// showKeys are the show's keys (the GUI's, office-ux.md 5.4).
function showKeys(event: KeyboardEvent, name: string): void {
	const show = running();
	switch (name) {
		case "v": case "alt+f5":
			event.preventDefault();
			togglePresenter();
			return;
		case "p":
			event.preventDefault();
			step(show?.paused ? ShowResume : ShowPause);
			return;
		case "r":
			event.preventDefault();
			step(ShowReset);
			return;
		case "=": case "shift+=":
			notesScale = Math.min(notesScale * 1.15, 4);
			presenterKey = "";
			renderShow();
			return;
		case "-":
			notesScale = Math.max(notesScale / 1.15, 0.8);
			presenterKey = "";
			renderShow();
			return;
		case "space": case "arrowright": case "arrowdown": case "pagedown": case "n":
			event.preventDefault();
			step(ShowNext);
			return;
		case "enter":
			event.preventDefault();
			if (digits) {
				step(ShowGoTo, Number(digits));
				digits = "";
			} else step(ShowNext);
			return;
		case "backspace": case "arrowleft": case "arrowup": case "pageup":
			event.preventDefault();
			if (digits && name === "backspace") digits = digits.slice(0, -1);
			else step(ShowPrev);
			return;
		case "home":
			step(ShowGoTo, 1);
			return;
		case "end":
			step(ShowGoTo, show?.total ?? 1);
			return;
		case "b": case ".":
			step(ShowBlack);
			return;
		case "w": case ",":
			step(ShowWhite);
			return;
		case "escape":
			event.preventDefault();
			if (digits) {
				digits = "";
				return;
			}
			if (mode === "edit") step(ShowEnd);
			else step(ShowEnd);
			return;
	}
	if (/^[0-9]$/.test(name)) digits += name;
}

$("show").addEventListener("click", () => step(ShowNext));
$("show").addEventListener("contextmenu", (event) => {
	event.preventDefault();
	step(ShowPrev);
});

let showKey = "";
// renderShow draws the audience's screen or the presenter's from the
// daemon's show.
function renderShow(): void {
	const show = running();
	if (mode === "presenter") {
		renderPresenter(show);
		return;
	}
	const screen = $("show");
	if (mode === "show") screen.hidden = false;
	if (screen.hidden) return;
	if (showPresenter && show && mode === "edit") renderPresenter(show);
	if (!show) {
		if (starting) return; // the show's state is on its way
		if (mode === "edit") leaveShow();
		else screen.replaceChildren(text("end", "The slide show is not running."));
		showKey = "";
		return;
	}
	if (show.ended) {
		screen.replaceChildren(text("end", "End of slide show. Click or press Escape to exit."));
		showKey = "";
		return;
	}
	if (show.screen) {
		const blank = document.createElement("div");
		blank.className = "screen";
		blank.style.background = show.screen === "white" ? "#fff" : "#000";
		screen.replaceChildren(blank);
		showKey = "";
		return;
	}
	const width = Math.min(Math.round(screen.clientWidth * (window.devicePixelRatio || 1)), 3840) || 1280;
	const key = `${show.rev}/${show.slide}/${show.done}/${width}`;
	if (key === showKey) return;
	showKey = key;
	void showPicture(show.slide, width, show.done).then((url) => {
		if (showKey !== key) return;
		const img = document.createElement("img");
		img.src = url;
		img.alt = show.title || `Slide ${show.number}`;
		screen.replaceChildren(img);
		screen.setAttribute("aria-label", `Slide ${show.number} of ${show.total}${show.title ? ": " + show.title : ""}`);
	}).catch(failed);
}

// showPicture is a slide of the show drawn as after done build steps,
// whatever view the page holds (the audience's and the presenter's pages
// have none).
async function showPicture(index: number, width: number, done: number): Promise<string> {
	if (!api) return "";
	const result = await api.Picture({ session: current, slide: index, width, building: true, done });
	return URL.createObjectURL(new Blob([fromBase64(result.data ?? "")], { type: result.type }));
}

function text(cls: string, t: string): HTMLElement {
	const element = document.createElement("div");
	element.className = cls;
	element.textContent = t;
	return element;
}

function clock(ms: number): string {
	const s = Math.floor(ms / 1000);
	const pad = (n: number) => String(n).padStart(2, "0");
	return s >= 3600 ? `${Math.floor(s / 3600)}:${pad(Math.floor(s / 60) % 60)}:${pad(s % 60)}` : `${pad(Math.floor(s / 60))}:${pad(s % 60)}`;
}

let told = { at: Date.now(), key: "" };
let presenterKey = "";
// renderPresenter draws the presenter's screen, a remote control on a
// phone: the slide and the next, the notes, the times, big buttons.
function renderPresenter(show: Show | undefined): void {
	const page = $("presenter");
	page.hidden = false;
	if (!show) {
		page.replaceChildren(text("top", "Presenter view: waiting for the slide show to start (F5 in any office-present window)."));
		presenterKey = "";
		return;
	}
	const stamp = `${show.elapsedMs}/${show.paused}`;
	if (told.key !== stamp) told = { at: Date.now(), key: stamp };
	const key = `${show.rev}/${show.slide}/${show.done}/${show.next}/${show.nextDone}/${show.screen}/${show.ended}/${show.paused}`;
	if (key !== presenterKey) {
		presenterKey = key;
		const top = document.createElement("div");
		top.className = "top";
		const where = text("", show.ended ? "End of slide show" : `Slide ${show.number} of ${show.total}`);
		const timer = text("timer", "");
		timer.id = "timer";
		const time = text("muted", "");
		time.id = "clock";
		top.append(where, text("grow", ""), timer, time);
		const body = document.createElement("div");
		body.className = "body";
		const now = document.createElement("div");
		now.className = "now";
		const side = document.createElement("div");
		side.className = "side";
		const next = document.createElement("div");
		next.className = "next";
		const notes = text("notes", show.notes || "(no notes)");
		notes.style.fontSize = `${Math.round(20 * notesScale)}px`;
		side.append(text("muted", show.next >= 0 ? `Next: ${show.nextTitle || (show.next === show.slide ? "a build on this slide" : "")}` : "Next: end of slide show"), next,
			text("muted", show.section ? `Notes · ${show.section}` : "Notes"), notes);
		body.append(now, side);
		const controls = document.createElement("div");
		controls.className = "controls";
		const button = (label: string, run: () => void, big = false) => {
			const b = document.createElement("button");
			b.textContent = label;
			if (big) b.className = "big";
			b.addEventListener("click", run);
			controls.appendChild(b);
		};
		button("◀ Back", () => step(ShowPrev));
		button("Next ▶", () => step(ShowNext), true);
		button(show.screen === "black" ? "Show" : "Black", () => step(ShowBlack));
		button(show.paused ? "Resume" : "Pause", () => step(show.paused ? ShowResume : ShowPause));
		button("Reset timer", () => step(ShowReset));
		button("Audience window", () => window.open(`${location.pathname}#show/${current}`, `show-${current}`));
		button("End", () => step(ShowEnd));
		page.replaceChildren(top, body, controls);
		const width = Math.min(Math.round(Math.max(page.clientWidth * 0.6, 320) * (window.devicePixelRatio || 1)), 1920);
		if (!show.ended) {
			void showPicture(show.slide, width, show.done).then((url) => {
				const img = document.createElement("img");
				img.src = url;
				img.alt = show.title;
				now.replaceChildren(img);
			}).catch(() => undefined);
		}
		if (show.next >= 0) {
			void showPicture(show.next, Math.round(width / 2), show.nextDone).then((url) => {
				const img = document.createElement("img");
				img.src = url;
				img.alt = show.nextTitle ?? "";
				next.replaceChildren(img);
			}).catch(() => undefined);
		}
	}
	tick();
}

function tick(): void {
	const show = running();
	const timer = document.getElementById("timer");
	const now = document.getElementById("clock");
	if (!show || !timer || !now) return;
	const elapsed = show.elapsedMs + (show.paused ? 0 : Date.now() - told.at);
	timer.textContent = clock(elapsed) + (show.paused ? " (paused)" : "");
	now.textContent = new Date().toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
}

setInterval(() => {
	if (mode === "presenter" || showPresenter) tick();
}, 1000);

window.addEventListener("hashchange", () => {
	route();
	if (mode === "edit") {
		hideShow();
		$("presenter").hidden = true;
		void refreshView();
	} else {
		if (mode === "presenter") hideShow();
		renderShow();
	}
});

wireNotes();
start();
