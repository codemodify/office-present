// The office pages' File menu, Settings and theme (goframework R296, the
// GUI's File button and Settings in a browser). The same file in
// office-documents, office-sheets and office-present (wui/web/src/
// filemenu.ts), as plain.ts is: keep the three copies equal.
//
// showMenu drops a menu under an element: Up and Down walk it, Right or
// Enter open a submenu, Left or Escape close it, Enter runs a row, a
// row's letter (its mnemonic, underlined) runs or opens it, a click
// outside closes it; the classic menu bar (shell.ts) passes onSide, so
// Left and Right on the top menu go to the bar's next menu. showSettings
// is Settings: General (the app's) and Appearance (the page's theme:
// Light, the default, or Dark; kept in this browser). applyTheme puts the
// kept theme on the page at start.

export interface MenuItem {
	label?: string;
	sub?: string; // a second line, muted (a template's description)
	keys?: string; // the row's key, shown at its end
	disabled?: boolean;
	checked?: boolean; // a toggle's row: marked ✓ when on
	mnemonic?: number; // the index in label of the row's letter, underlined
	separator?: boolean;
	run?: () => void;
	submenu?: MenuItem[];
}

const css = `
.om-menu { position: fixed; z-index: 60; min-width: 220px; max-width: 420px; background: var(--panel); color: var(--text); border: 1px solid var(--line, var(--border)); border-radius: 6px; box-shadow: var(--shadow); padding: 4px 0; margin: 0; list-style: none; font-size: 13px; }
.om-menu li { display: flex; gap: 16px; align-items: baseline; padding: 4px 14px; cursor: default; white-space: nowrap; }
.om-menu li .om-check { width: 12px; flex: none; }
.om-menu li .om-text { flex: 1; display: flex; flex-direction: column; }
.om-menu li .om-sub { color: var(--muted); font-size: 12px; white-space: normal; }
.om-menu li .om-keys { color: var(--muted); font-size: 12px; }
.om-menu li[aria-disabled="true"] { color: var(--muted); }
.om-menu li.om-active { background: var(--accent); color: var(--accent-text); }
.om-menu li.om-active .om-sub, .om-menu li.om-active .om-keys { color: var(--accent-text); }
.om-menu li.om-sep { height: 1px; padding: 0; margin: 4px 0; background: var(--line, var(--border)); }
dialog.om-dialog { border: 1px solid var(--line, var(--border)); border-radius: 8px; background: var(--panel); color: var(--text); box-shadow: var(--shadow); padding: 0; width: min(560px, 94vw); }
dialog.om-dialog::backdrop { background: rgba(0,0,0,.35); }
dialog.om-dialog h3 { margin: 0; padding: 12px 18px 0; font-size: 15px; }
dialog.om-dialog .om-tabs { display: flex; gap: 2px; padding: 8px 14px 0; border-bottom: 1px solid var(--line, var(--border)); }
dialog.om-dialog .om-tabs button { border: 1px solid transparent; border-bottom: 0; background: transparent; color: var(--text); padding: 5px 12px; border-radius: 6px 6px 0 0; cursor: pointer; }
dialog.om-dialog .om-tabs button[aria-selected="true"] { border-color: var(--line, var(--border)); background: var(--bg); font-weight: 600; }
dialog.om-dialog .om-page { padding: 14px 18px; display: flex; flex-direction: column; gap: 10px; min-height: 180px; max-height: 60vh; overflow: auto; }
dialog.om-dialog .om-page label { display: flex; gap: 8px; align-items: center; }
dialog.om-dialog .om-page input[type=text] { padding: 5px 8px; border: 1px solid var(--line, var(--border)); border-radius: 4px; background: var(--panel); color: var(--text); }
dialog.om-dialog .om-note { color: var(--muted); font-size: 12px; margin: 0; }
dialog.om-dialog .om-buttons { display: flex; justify-content: flex-end; gap: 8px; padding: 10px 18px 14px; }
dialog.om-dialog .om-buttons button, dialog.om-dialog .om-page button { border: 1px solid var(--line, var(--border)); background: var(--panel); color: var(--text); border-radius: 4px; padding: 4px 14px; cursor: pointer; }
dialog.om-dialog .om-list { display: flex; flex-direction: column; }
dialog.om-dialog .om-list button { display: block; width: 100%; text-align: left; border: 0; border-bottom: 1px solid var(--line, var(--border)); border-radius: 0; background: transparent; padding: 7px 4px; cursor: pointer; }
dialog.om-dialog .om-list button:hover, dialog.om-dialog .om-list button:focus { background: var(--hover); outline: none; }
dialog.om-dialog .om-row { display: flex; gap: 8px; align-items: center; }
dialog.om-dialog .om-row input[type=text] { flex: 1; }
dialog.om-dialog .om-buttons button.primary { background: var(--accent); color: var(--accent-text); border-color: var(--accent); }
`;

let styled = false;
function style(): void {
	if (styled) return;
	styled = true;
	const element = document.createElement("style");
	element.textContent = css;
	document.head.appendChild(element);
}

let open: HTMLUListElement[] = []; // the menus shown, the first the File menu
let restore: HTMLElement | null = null;
let side: ((by: number) => void) | undefined; // the menu bar's: Left and Right on the top menu

function closeFrom(level: number): void {
	for (const m of open.splice(level)) m.remove();
	if (open.length === 0) {
		document.removeEventListener("mousedown", outside, true);
		document.removeEventListener("keydown", menuKey, true);
		restore?.focus();
		restore = null;
		side = undefined;
	}
}

/** closeMenus closes every menu shown. */
export function closeMenus(): void {
	closeFrom(0);
}

/** menuShown tells a menu is shown. */
export function menuShown(): boolean {
	return open.length > 0;
}

function outside(event: MouseEvent): void {
	if (!open.some((m) => m.contains(event.target as Node))) closeMenus();
}

function rows(menu: HTMLUListElement): HTMLLIElement[] {
	return [...menu.querySelectorAll<HTMLLIElement>(":scope > li[role^=menuitem]")];
}

function activate(menu: HTMLUListElement, row: HTMLLIElement | undefined): void {
	for (const r of rows(menu)) r.classList.toggle("om-active", r === row);
	row?.focus();
}

function current(menu: HTMLUListElement): HTMLLIElement | undefined {
	return rows(menu).find((r) => r.classList.contains("om-active"));
}

function menuKey(event: KeyboardEvent): void {
	const level = open.length - 1;
	const menu = open[level];
	if (!menu) return;
	const list = rows(menu).filter((r) => r.getAttribute("aria-disabled") !== "true");
	const at = current(menu);
	const i = at ? list.indexOf(at) : -1;
	switch (event.key) {
		case "ArrowDown":
			activate(menu, list[(i + 1) % list.length]);
			break;
		case "ArrowUp":
			activate(menu, list[(i - 1 + list.length) % list.length]);
			break;
		case "ArrowRight":
			if (at && (at as RowElement).items) choose(at, level, true);
			else if (side) side(1);
			break;
		case "ArrowLeft":
			if (level > 0) closeFrom(level);
			else if (side) side(-1);
			break;
		case "Enter":
		case " ":
			if (at) choose(at, level, true);
			break;
		case "Escape":
			closeFrom(level);
			break;
		case "Tab":
			closeMenus();
			break;
		default: {
			// a row's letter (its mnemonic) runs it, or opens its submenu
			const letter = event.key.length === 1 && !event.ctrlKey && !event.metaKey && !event.altKey ? event.key.toLowerCase() : "";
			const hit = letter ? list.find((r) => (r as RowElement).letter === letter) : undefined;
			if (!hit) return; // the page's own keys go on (none reach it while a menu is shown, but for these)
			activate(menu, hit);
			choose(hit, level, true);
		}
	}
	event.preventDefault();
	event.stopPropagation();
}

type RowElement = HTMLLIElement & { items?: MenuItem[]; run?: () => void; letter?: string };

function choose(row: RowElement, level: number, byKey: boolean): void {
	if (row.getAttribute("aria-disabled") === "true") return;
	if (row.items) {
		closeFrom(level + 1);
		const r = row.getBoundingClientRect();
		const sub = place(row.items, r.right - 2, r.top - 4, level + 1);
		if (byKey) activate(sub, rows(sub).find((x) => x.getAttribute("aria-disabled") !== "true"));
		return;
	}
	const run = row.run;
	closeMenus();
	run?.();
}

function place(items: MenuItem[], x: number, y: number, level: number): HTMLUListElement {
	const menu = document.createElement("ul");
	menu.className = "om-menu";
	menu.setAttribute("role", "menu");
	for (const item of items) {
		const li = document.createElement("li") as RowElement;
		if (item.separator) {
			li.className = "om-sep";
			li.setAttribute("role", "separator");
			menu.appendChild(li);
			continue;
		}
		li.setAttribute("role", item.checked === undefined ? "menuitem" : "menuitemcheckbox");
		if (item.checked !== undefined) li.setAttribute("aria-checked", String(item.checked));
		li.tabIndex = -1;
		if (items.some((i) => i.checked !== undefined)) {
			const check = document.createElement("span");
			check.className = "om-check";
			check.textContent = item.checked ? "✓" : "";
			li.appendChild(check);
		}
		const text = document.createElement("span");
		text.className = "om-text";
		const label = document.createElement("span");
		const words = item.label ?? "";
		const m = item.mnemonic;
		if (m !== undefined && m >= 0 && m < words.length) {
			const u = document.createElement("u");
			u.textContent = words[m];
			label.append(words.slice(0, m), u, words.slice(m + 1));
			li.letter = words[m].toLowerCase();
		} else {
			label.textContent = words;
		}
		text.appendChild(label);
		if (item.sub) {
			const sub = document.createElement("span");
			sub.className = "om-sub";
			sub.textContent = item.sub;
			text.appendChild(sub);
		}
		li.appendChild(text);
		const end = document.createElement("span");
		end.className = "om-keys";
		end.textContent = item.submenu ? "▸" : item.keys ?? "";
		li.appendChild(end);
		if (item.submenu) {
			li.items = item.submenu;
			li.setAttribute("aria-haspopup", "menu");
		}
		li.run = item.run;
		if (item.disabled) li.setAttribute("aria-disabled", "true");
		li.addEventListener("mouseenter", () => {
			activate(menu, li);
			if (li.items && li.getAttribute("aria-disabled") !== "true") choose(li, level, false);
			else closeFrom(level + 1);
		});
		li.addEventListener("click", () => choose(li, level, false));
		menu.appendChild(li);
	}
	document.body.appendChild(menu);
	const r = menu.getBoundingClientRect();
	menu.style.left = Math.max(0, Math.min(x, window.innerWidth - r.width - 4)) + "px";
	menu.style.top = Math.max(0, Math.min(y, window.innerHeight - r.height - 4)) + "px";
	open.push(menu);
	return menu;
}

/**
 * showMenu drops items under anchor (Alt+F, a click on File); byKey puts
 * the keyboard on its first row; onSide (the menu bar's) takes Left and
 * Right on the top menu (-1, 1).
 */
export function showMenu(anchor: HTMLElement, items: MenuItem[], byKey = true, onSide?: (by: number) => void): void {
	style();
	const keep = open.length > 0 ? restore : null; // a menu shown in place of another gives the keyboard back to the same
	closeMenus();
	restore = keep ?? document.activeElement as HTMLElement | null;
	side = onSide;
	const r = anchor.getBoundingClientRect();
	const menu = place(items, r.left, r.bottom + 2, 0);
	menu.setAttribute("aria-label", anchor.textContent ?? "Menu");
	document.addEventListener("mousedown", outside, true);
	document.addEventListener("keydown", menuKey, true);
	if (byKey) activate(menu, rows(menu).find((x) => x.getAttribute("aria-disabled") !== "true"));
	else menu.tabIndex = -1, menu.focus();
}

// giveBack hands the keyboard back as a dialog closes: blurred, then
// focused anew. Chrome restores focus to what had it before showModal but
// leaves typed text going nowhere (sheets' editor took keydown and no
// input after File › Open…, the pre-try gate 2026-11-17); a focus() on
// what is already the active element does nothing, so blur first.
function giveBack(before: Element | null): void {
	(document.activeElement as HTMLElement | null)?.blur();
	if (before instanceof HTMLElement && before.isConnected) before.focus();
}

// --- a dialog of the page's own ------------------------------------------------------------------

/**
 * showPanel opens a dialog titled title (File › Open…, a print's choices):
 * body is the app's to fill, Close at its foot; closed runs as it closes.
 */
export function showPanel(id: string, title: string, closed?: () => void): { dialog: HTMLDialogElement; body: HTMLElement } {
	style();
	const before = document.activeElement;
	const dialog = document.createElement("dialog");
	dialog.className = "om-dialog";
	dialog.id = id;
	dialog.setAttribute("aria-label", title);
	const h3 = document.createElement("h3");
	h3.textContent = title;
	const body = document.createElement("div");
	body.className = "om-page";
	const buttons = document.createElement("div");
	buttons.className = "om-buttons";
	const done = document.createElement("button");
	done.type = "button";
	done.textContent = "Close";
	done.addEventListener("click", () => dialog.close());
	buttons.appendChild(done);
	dialog.append(h3, body, buttons);
	dialog.addEventListener("close", () => {
		dialog.remove();
		giveBack(before);
		closed?.();
	});
	document.body.appendChild(dialog);
	dialog.showModal();
	return { dialog, body };
}

// --- the theme ---------------------------------------------------------------------------------

/** Themes are what Appearance offers: Light, the default, and Dark (the owner, 2026-11-18). */
export const themes: [string, string][] = [["light", "Light"], ["dark", "Dark"]];

function themeKey(program: string): string {
	return `${program}-wui-theme`;
}

/** keptTheme is the theme picked in this browser, "light" when none (or one no longer offered). */
export function keptTheme(program: string): string {
	try {
		const kept = localStorage.getItem(themeKey(program)) ?? "";
		if (themes.some(([id]) => id === kept)) return kept;
	} catch {
		// no storage (a private window): light
	}
	return "light";
}

/** applyTheme draws the page in the theme kept (at start, and on a pick). */
export function applyTheme(program: string): void {
	document.documentElement.dataset.theme = keptTheme(program);
}

// --- Settings -----------------------------------------------------------------------------------

/**
 * showSettings is Settings (File › Settings…): General, the app's own
 * settings (general), and Appearance, the page's theme, applied at once
 * and kept in this browser; closed runs as it closes.
 */
export function showSettings(program: string, _title: string, general: HTMLElement, closed?: () => void): HTMLDialogElement {
	style();
	const before = document.activeElement;
	const dialog = document.createElement("dialog");
	dialog.className = "om-dialog";
	dialog.id = "settings";
	dialog.setAttribute("aria-label", "Settings");
	const h3 = document.createElement("h3");
	h3.textContent = "Settings";
	const bar = document.createElement("div");
	bar.className = "om-tabs";
	bar.setAttribute("role", "tablist");
	const appearance = document.createElement("div");
	const note = document.createElement("p");
	note.className = "om-note";
	note.textContent = "Kept in this browser.";
	appearance.appendChild(note);
	for (const [id, label] of themes) {
		const row = document.createElement("label");
		const radio = document.createElement("input");
		radio.type = "radio";
		radio.name = "om-theme";
		radio.value = id;
		radio.checked = keptTheme(program) === id;
		radio.addEventListener("change", () => {
			try {
				localStorage.setItem(themeKey(program), id);
			} catch {
				// not kept (a private window): applied all the same
			}
			document.documentElement.dataset.theme = id;
		});
		row.append(radio, document.createTextNode(label));
		appearance.appendChild(row);
	}
	const pages: [string, HTMLElement][] = [["General", general], ["Appearance", appearance]];
	const tabs: HTMLButtonElement[] = [];
	for (const [i, [name, page]] of pages.entries()) {
		page.classList.add("om-page");
		page.setAttribute("role", "tabpanel");
		page.hidden = i !== 0;
		const tab = document.createElement("button");
		tab.type = "button";
		tab.setAttribute("role", "tab");
		tab.textContent = name;
		tab.setAttribute("aria-selected", String(i === 0));
		tab.addEventListener("click", () => {
			for (const [j, t] of tabs.entries()) {
				t.setAttribute("aria-selected", String(j === i));
				pages[j][1].hidden = j !== i;
			}
		});
		tabs.push(tab);
		bar.appendChild(tab);
	}
	const buttons = document.createElement("div");
	buttons.className = "om-buttons";
	const done = document.createElement("button");
	done.type = "button";
	done.className = "primary";
	done.textContent = "Close";
	done.addEventListener("click", () => dialog.close());
	buttons.appendChild(done);
	dialog.append(h3, bar, general, appearance, buttons);
	dialog.addEventListener("close", () => {
		dialog.remove();
		giveBack(before);
		closed?.();
	});
	document.body.appendChild(dialog);
	dialog.showModal();
	return dialog;
}
