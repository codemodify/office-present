// The page's text editor: a text container's blocks from the daemon's
// View (a slide's placeholder, a box, the notes) drawn as DOM text (one
// element a block, one span a run), and the DOM's selection read back as
// the deck's positions (deckapi.Pos: a container and a place in it), so
// that every edit goes to the daemon as a command at a place, as the
// desktop and terminal UIs send theirs.

import type { Block, Pos, Run, Selection } from "./deckapi.ts";

const breakChar = "\u2028";

// chars is a string's code points (positions count code points).
function chars(text: string): string[] {
	return Array.from(text);
}

// render draws a container's blocks into an element; an empty container
// gets an empty paragraph to put the caret in.
export function render(into: HTMLElement, c: string, blocks: Block[] | null | undefined): void {
	const fragment = document.createDocumentFragment();
	for (const block of blocks ?? []) fragment.appendChild(blockElement(block));
	if (!blocks || blocks.length === 0) {
		const empty = document.createElement("p");
		empty.className = "blk";
		empty.dataset.c = c;
		empty.dataset.at = "0";
		empty.dataset.end = "1";
		empty.appendChild(document.createElement("br"));
		fragment.appendChild(empty);
	}
	into.replaceChildren(fragment);
}

function blockElement(block: Block): HTMLElement {
	let tag = "p";
	if (/^h[1-6]$/.test(block.type)) tag = "div";
	const element = document.createElement(tag);
	element.className = "blk";
	if (/^h[1-6]$/.test(block.type)) element.classList.add("heading");
	element.dataset.c = block.c;
	element.dataset.at = String(block.at);
	element.dataset.end = String(block.end);
	if (block.align) element.style.textAlign = block.align;
	if (block.list) {
		element.classList.add("li");
		element.style.marginLeft = `${(block.depth ?? 1) * 1.4}em`;
		element.dataset.mark = block.list === "bullet" ? (block.depth ?? 1) % 2 === 1 ? "•" : "◦" : `${block.number ?? 1}.`;
	}
	let at = block.at + 1;
	for (const run of block.runs ?? []) {
		element.appendChild(runElement(run, at));
		at += chars(run.text).length;
	}
	if (!block.runs || block.runs.length === 0) element.appendChild(document.createElement("br"));
	return element;
}

function runElement(run: Run, from: number): HTMLElement {
	let element: HTMLElement;
	if (run.object) {
		element = document.createElement("span");
		element.className = "obj";
		element.contentEditable = "false";
		element.textContent = run.object;
		element.title = run.object;
		element.dataset.len = "1";
	} else {
		element = document.createElement(run.link ? "a" : "span");
		if (run.link) (element as HTMLAnchorElement).href = run.link;
		element.textContent = run.text.replaceAll(breakChar, "\n");
		element.dataset.len = String(chars(run.text).length);
		const style = element.style;
		if (run.bold) style.fontWeight = "700";
		if (run.italic) style.fontStyle = "italic";
		const lines: string[] = [];
		if (run.underline) lines.push("underline");
		if (run.strike) lines.push("line-through");
		if (lines.length) style.textDecoration = lines.join(" ");
		if (run.sup) style.verticalAlign = "super";
		if (run.sub) style.verticalAlign = "sub";
		if (run.sup || run.sub) style.fontSize = "0.75em";
		if (run.code) element.style.fontFamily = "ui-monospace, monospace";
	}
	element.dataset.from = String(from);
	return element;
}

// --- positions --------------------------------------------------------------------

// blockOf is the block element holding a node.
function blockOf(node: Node | null): HTMLElement | null {
	let element: HTMLElement | null = node instanceof HTMLElement ? node : node?.parentElement ?? null;
	while (element && !(element.classList.contains("blk") && element.dataset.c !== undefined)) element = element.parentElement;
	return element;
}

// posOf is the deck position of a DOM point.
export function posOf(node: Node, offset: number): Pos | null {
	const block = blockOf(node);
	if (!block) return null;
	const c = block.dataset.c ?? "";
	const start = Number(block.dataset.at) + 1;
	if (node.nodeType === Node.TEXT_NODE) {
		const run = node.parentElement?.closest<HTMLElement>("[data-from]");
		if (!run) return { c, at: start };
		const before = chars((node.textContent ?? "").slice(0, offset)).length;
		if (run.classList.contains("obj")) return { c, at: Number(run.dataset.from) + (offset > 0 ? 1 : 0) };
		return { c, at: Number(run.dataset.from) + before };
	}
	const element = node as HTMLElement;
	if (element === block) {
		const runs = Array.from(block.children).filter((child) => (child as HTMLElement).dataset.from !== undefined) as HTMLElement[];
		if (offset <= 0 || runs.length === 0) return { c, at: start };
		const child = block.childNodes[Math.min(offset, block.childNodes.length) - 1] as HTMLElement;
		if (child?.dataset?.from !== undefined) return { c, at: Number(child.dataset.from) + Number(child.dataset.len ?? 0) };
		return { c, at: start };
	}
	const run = element.closest<HTMLElement>("[data-from]");
	if (run) return { c, at: Number(run.dataset.from) + (offset > 0 ? Number(run.dataset.len ?? 0) : 0) };
	return { c, at: start };
}

// selectionOf is the DOM's selection in an element, as the deck's.
export function selectionOf(into: HTMLElement): Selection | null {
	const selection = window.getSelection();
	if (!selection || selection.rangeCount === 0 || !into.contains(selection.anchorNode)) return null;
	const anchor = posOf(selection.anchorNode!, selection.anchorOffset);
	const head = posOf(selection.focusNode!, selection.focusOffset);
	if (!anchor || !head) return null;
	return { anchor, head: head.c === anchor.c ? head : anchor };
}

// domPoint is the DOM point of a position.
function domPoint(into: HTMLElement, pos: Pos): [Node, number] | null {
	const blocks = Array.from(into.querySelectorAll<HTMLElement>(".blk[data-c]")).filter((b) => b.dataset.c === pos.c);
	for (const block of blocks) {
		const at = Number(block.dataset.at);
		const end = Number(block.dataset.end ?? at + 1);
		if (pos.at < at + 1 || pos.at > end) continue;
		const runs = Array.from(block.querySelectorAll<HTMLElement>(":scope > [data-from]"));
		for (const run of runs) {
			const from = Number(run.dataset.from);
			const len = Number(run.dataset.len ?? 0);
			if (pos.at < from || pos.at > from + len) continue;
			if (run.classList.contains("obj")) {
				const index = Array.from(block.childNodes).indexOf(run);
				return [block, pos.at > from ? index + 1 : index];
			}
			const text = run.firstChild;
			if (!text) return [run, 0];
			const units = chars(text.textContent ?? "").slice(0, pos.at - from).join("").length;
			return [text, units];
		}
		return [block, 0];
	}
	return null;
}

// placeSelection puts the DOM's selection at the deck's.
export function placeSelection(into: HTMLElement, selection: Selection): void {
	const anchor = domPoint(into, selection.anchor);
	const head = domPoint(into, selection.head);
	if (!anchor || !head) return;
	const dom = window.getSelection();
	if (!dom) return;
	dom.setBaseAndExtent(anchor[0], anchor[1], head[0], head[1]);
}

// endOf is a caret at the end of a container's last block.
export function endOf(c: string, blocks: Block[] | null | undefined): Selection {
	const last = blocks && blocks.length > 0 ? blocks[blocks.length - 1] : undefined;
	const at = last ? last.end : 1;
	return { anchor: { c, at }, head: { c, at } };
}
