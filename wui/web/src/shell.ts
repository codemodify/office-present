// The GUI shell's pieces in an office page (office-shared ribbon/gui's
// Shell, the owner's rules of 2026-11-18): the classic menu bar (an
// Advanced option, built as ribbon.Menus() builds the GUI's), the ribbon
// collapsed (Ctrl+F1), key tips on Alt alone, and which of the GUI's keys
// a browser tab can take. The same file in office-documents, office-sheets
// and office-present (wui/web/src/shell.ts), as filemenu.ts is: keep the
// three copies equal.

import { menuShown, showMenu, type MenuItem } from "./filemenu.ts";

const css = `
.om-menubar { display: flex; flex-wrap: wrap; gap: 0; padding: 1px 6px; background: var(--panel); color: var(--text); border-bottom: 1px solid var(--line, var(--border)); font-size: 13px; }
.om-menubar[hidden] { display: none; }
.om-menubar button { border: 0; background: transparent; color: inherit; font: inherit; padding: 3px 9px; border-radius: 3px; cursor: default; }
.om-menubar button:hover, .om-menubar button:focus-visible, .om-menubar button.om-open { background: var(--hover); outline: none; }
.om-collapsed { display: none !important; }
`;

let styled = false;
function style(): void {
	if (styled) return;
	styled = true;
	const element = document.createElement("style");
	element.textContent = css;
	document.head.appendChild(element);
}

// --- the GUI's keys in a tab -------------------------------------------------------------------

// never are the GUI's keys a browser keeps from every page (the owner,
// 2026-11-18: no substitute, the buttons do it).
const never = new Set(["ctrl+n", "ctrl+t", "ctrl+w", "ctrl+tab", "ctrl+shift+tab", "ctrl+shift+t", "ctrl+shift+n", "ctrl+shift+w",
	"ctrl+pagedown", "ctrl+pageup"]);

/** tabKeys are the keys of keys (the GUI's) a page can take. */
export function tabKeys(keys?: string[]): string[] {
	return (keys ?? []).filter((k) => !never.has(k));
}

/** keyWords writes a key as the GUI's menus show it: "Ctrl+Shift+L". */
export function keyWords(key: string): string {
	const parts = key.endsWith("++") ? [...key.slice(0, -2).split("+"), "+"] : key.split("+");
	return parts.map((p) => p === "arrowdown" ? "Down" : p.length === 1 ? p.toUpperCase() : p[0].toUpperCase() + p.slice(1)).join("+");
}

/** firstKey is the words of the first of keys a page can take, "" when none. */
export function firstKey(keys?: string[]): string {
	const k = tabKeys(keys)[0];
	return k ? keyWords(k) : "";
}

// --- the classic menu bar ----------------------------------------------------------------------

/** BarItem is a ribbon control as the menu bar shows it. */
export interface BarItem {
	label: string;
	keys?: string; // the key's words, at the row's end
	run?: () => void;
	checked?: boolean; // a toggle's state
	disabled?: boolean;
	box?: boolean; // a box: "Label…", its run focuses it on its tab
	launcher?: boolean; // a group's launcher: "Label…"
	rows?: BarItem[]; // a drop-down's or a gallery's rows: a submenu
	separator?: boolean;
}

/**
 * BarTab is a ribbon tab: its groups, in order (contextual tabs left
 * out), read as its menu opens (its toggles and enabled rows live).
 */
export interface BarTab {
	label: string;
	groups: () => BarItem[][];
}

// mnemonic is the index of the first letter or digit of label not yet
// used (ribbon's mnemonic), -1 when none; it marks it used.
function mnemonic(label: string, used: Set<string>): number {
	for (let i = 0; i < label.length; i++) {
		const c = label[i].toLowerCase();
		if (/[a-z0-9]/.test(c) && !used.has(c)) {
			used.add(c);
			return i;
		}
	}
	return -1;
}

function entries(items: BarItem[], used: Set<string>): MenuItem[] {
	const out: MenuItem[] = [];
	for (const it of items) {
		if (it.separator) {
			out.push({ separator: true });
			continue;
		}
		let label = it.label;
		if ((it.box || it.launcher) && !label.endsWith("…")) label += "…";
		if (it.rows) {
			out.push({ label, mnemonic: mnemonic(label, used), disabled: it.disabled, submenu: entries(it.rows, new Set()) });
			continue;
		}
		out.push({ label, mnemonic: mnemonic(label, used), keys: it.keys, checked: it.checked, disabled: it.disabled, run: it.run });
	}
	return out;
}

/** titles are the bar's titles, each with its mnemonic (the index of its letter). */
export function titles(tabs: BarTab[]): { title: string; mnemonic: number }[] {
	const used = new Set<string>();
	return tabs.map((t) => ({ title: t.label, mnemonic: mnemonic(t.label, used) }));
}

/** menuOf is a tab's menu: its groups parted by separators. */
export function menuOf(tab: BarTab): MenuItem[] {
	const inner = new Set<string>();
	const items: MenuItem[] = [];
	for (const g of tab.groups()) {
		const es = entries(g, inner);
		if (es.length === 0) continue;
		if (items.length > 0) items.push({ separator: true });
		items.push(...es);
	}
	return items;
}

let bar: HTMLElement | null = null;
let source: (() => BarTab[]) | null = null;
let shown: { at: number; menu: Element | null } = { at: -1, menu: null };
let pressedOpen = false; // a press on the title of the menu shown: the click closes it

document.addEventListener("mousedown", (event) => {
	const title = (event.target as Element | null)?.closest?.(".om-menubar button");
	pressedOpen = !!title && barMenuShown() && bar?.children[shown.at] === title;
}, true);

function barMenuShown(): boolean {
	return menuShown() && !!shown.menu?.isConnected;
}

function openAt(at: number, byKey: boolean): void {
	if (!bar || !source) return;
	const all = source();
	const n = all.length;
	if (n === 0) return;
	at = (at + n) % n;
	const button = bar.children[at] as HTMLElement | undefined;
	if (!button) return;
	showMenu(button, menuOf(all[at]), byKey, (by) => openAt(at + by, true));
	const list = document.querySelectorAll(".om-menu");
	shown = { at, menu: list[list.length - 1] ?? null };
	for (const [i, b] of [...bar.children].entries()) b.classList.toggle("om-open", i === at);
	// the title stays marked while its menu shows (filemenu.ts closes it)
	const menu = shown.menu;
	setTimeout(function watch() {
		if (menuShown() && menu?.isConnected) setTimeout(watch, 150);
		else if (shown.menu === menu) for (const b of bar?.children ?? []) b.classList.remove("om-open");
	}, 150);
}

/**
 * setMenuBar shows the classic menu bar in host, its menus from source
 * (read anew as a menu opens, so its toggles and enabled rows are live),
 * or hides it (source null: the option off, or Basic).
 */
export function setMenuBar(host: HTMLElement, from: (() => BarTab[]) | null): void {
	style();
	bar = host;
	source = from;
	host.classList.add("om-menubar");
	host.setAttribute("role", "menubar");
	host.setAttribute("aria-label", "Menu bar");
	if (!from) {
		host.hidden = true;
		host.replaceChildren();
		return;
	}
	host.hidden = false;
	const all = titles(from());
	const same = host.childElementCount === all.length && all.every((m, i) => host.children[i]?.getAttribute("data-title") === m.title);
	if (same) return;
	host.replaceChildren();
	all.forEach((m, i) => {
		const button = document.createElement("button");
		button.type = "button";
		button.setAttribute("role", "menuitem");
		button.setAttribute("aria-haspopup", "menu");
		button.dataset.title = m.title;
		if (m.mnemonic >= 0) {
			const u = document.createElement("u");
			u.textContent = m.title[m.mnemonic];
			button.append(m.title.slice(0, m.mnemonic), u, m.title.slice(m.mnemonic + 1));
		} else {
			button.textContent = m.title;
		}
		button.addEventListener("mousedown", (event) => event.preventDefault()); // the page keeps its selection
		button.addEventListener("click", (event) => {
			if (pressedOpen) {
				pressedOpen = false;
				return; // the outside press closed it
			}
			openAt(i, event.detail === 0);
		});
		button.addEventListener("mouseenter", () => {
			if (barMenuShown() && shown.at !== i) openAt(i, false);
		});
		host.appendChild(button);
	});
}

/**
 * menuBarKey opens the bar's menu of an Alt+letter (its mnemonic), but
 * Alt+F and Alt+Q (the GUI's File and search win); true when it took it.
 */
export function menuBarKey(event: KeyboardEvent): boolean {
	if (!bar || !source || bar.hidden) return false;
	if (!event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return false;
	const code = /^Key([A-Z])$/.exec(event.code)?.[1] ?? /^Digit(\d)$/.exec(event.code)?.[1];
	if (!code) return false;
	const letter = code.toLowerCase();
	if (letter === "f" || letter === "q") return false;
	const at = titles(source()).findIndex((m) => m.mnemonic >= 0 && m.title[m.mnemonic].toLowerCase() === letter);
	if (at < 0) return false;
	event.preventDefault();
	event.stopPropagation();
	openAt(at, true);
	return true;
}

// --- the ribbon collapsed (Ctrl+F1) ------------------------------------------------------------

let ribbonElement: HTMLElement | null = null;
let collapsed = false;
let dropped = false; // a collapsed ribbon dropped open by a click on a tab
let collapseKey = "";

function drawCollapsed(): void {
	ribbonElement?.classList.toggle("om-collapsed", collapsed && !dropped);
}

/**
 * setupCollapse makes ribbon collapsible (Ctrl+F1, remembered in this
 * browser, as the GUI keeps it): collapsed, a click on a tab in tabs drops
 * it open (again on the same tab: closes it), and a command run from it
 * folds it back.
 */
export function setupCollapse(program: string, ribbon: HTMLElement, tabs: HTMLElement): void {
	style();
	ribbonElement = ribbon;
	collapseKey = `${program}-wui-collapsed`;
	try {
		collapsed = localStorage.getItem(collapseKey) === "1";
	} catch {
		// no storage: expanded
	}
	tabs.addEventListener("click", (event) => {
		const t = (event.target as Element).closest("[data-tab]");
		if (!t || !collapsed) return;
		dropped = !(dropped && t.getAttribute("aria-selected") === "true");
		drawCollapsed();
	}, true);
	const fold = () => {
		if (collapsed && dropped) {
			dropped = false;
			drawCollapsed();
		}
	};
	ribbon.addEventListener("click", (event) => {
		if ((event.target as Element).closest("button")) fold();
	});
	ribbon.addEventListener("change", fold);
	drawCollapsed();
}

/** toggleCollapsed is Ctrl+F1: the ribbon collapsed to its tabs, or back. */
export function toggleCollapsed(): void {
	collapsed = !collapsed;
	dropped = false;
	try {
		localStorage.setItem(collapseKey, collapsed ? "1" : "0");
	} catch {
		// kept for this page only
	}
	drawCollapsed();
}

/** dropRibbon shows a collapsed ribbon for a moment (key tips on its controls). */
export function dropRibbon(): void {
	if (collapsed && !dropped) {
		dropped = true;
		drawCollapsed();
	}
}

/** ribbonCollapsed tells the ribbon is collapsed. */
export function ribbonCollapsed(): boolean {
	return collapsed;
}

// --- Alt alone ---------------------------------------------------------------------------------

/**
 * onAltAlone runs run when Alt is pressed and let go with nothing between
 * (the GUI's key tips; F10 too), and keeps the browser from taking it.
 */
export function onAltAlone(run: () => void): void {
	let alone = false;
	document.addEventListener("keydown", (event) => {
		if (event.key === "Alt") {
			if (!event.repeat) alone = !event.ctrlKey && !event.shiftKey && !event.metaKey;
			if (alone) event.preventDefault();
			return;
		}
		alone = false;
	}, true);
	document.addEventListener("keyup", (event) => {
		if (event.key !== "Alt" || !alone) return;
		alone = false;
		event.preventDefault();
		run();
	}, true);
	document.addEventListener("mousedown", () => (alone = false), true);
	window.addEventListener("blur", () => (alone = false));
}
