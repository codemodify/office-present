// plain words an error for the person reading it, as office-shared's
// ui/problem does for the desktop and the terminal: the Go names a call's
// error carries ("github.com/…/api.Type.Method: ") go to the console, and
// the call it failed in becomes what could not be done: "Couldn't edit
// the slide: …" (the owner, 2026-11-15: a toast never shows a Go path).

const doing: Record<string, string> = {
	Edit: "edit %s", Do: "edit %s", Save: "save %s", SaveAs: "save %s",
	Open: "open the file", New: "start a new file", Export: "export %s",
	Convert: "convert the file", Close: "close %s", Snapshot: "load %s",
	State: "reach the service", View: "show %s", Recover: "recover %s",
	Undo: "undo", Redo: "redo", Find: "search", Replace: "replace",
	SetSettings: "save the settings", Templates: "list the templates",
	Files: "list the files", Picture: "insert the picture",
	Media: "load the picture", Present: "start the slide show",
	Copy: "copy", Paste: "paste", CopyShapes: "copy", Sort: "sort",
	Fill: "fill", InsertChart: "insert the chart", Pivot: "make the pivot table",
	MailMerge: "merge", SetTrack: "track changes",
};

// a Go name: "a/b/pkg.Type.Method", "pkg.Func", "protocol"
function goName(name: string): string | undefined {
	if (name === "protocol" || name === "remote") return "";
	if (/[\s"']/.test(name)) return undefined;
	const slash = name.lastIndexOf("/");
	const parts = name.slice(slash + 1).split(".");
	if (parts.length < 2 || !parts.every((p) => /^[A-Za-z_][A-Za-z0-9_]*$/.test(p))) return undefined;
	const last = parts[parts.length - 1];
	if (parts[0] !== parts[0].toLowerCase() || (!/^[A-Z]/.test(last) && slash < 0 && parts.length === 2)) return undefined;
	return last;
}

// plain is text (an error's words) as a sentence; doc is what the app
// edits ("the slide" for an edit is given in edit).
export function plain(text: string, doc: string, edit?: string): string {
	const kept: string[] = [];
	let method = "";
	let first = false;
	let rest = text;
	for (let n = 0; ; n++) {
		const i = rest.indexOf(": ");
		if (i <= 0) {
			kept.push(rest);
			break;
		}
		const m = goName(rest.slice(0, i));
		if (m === undefined) kept.push(rest.slice(0, i));
		else {
			if (n === 0) first = true;
			if (!method) method = m;
		}
		rest = rest.slice(i + 2);
	}
	const words = kept.join(": ");
	const capital = (s: string) => (s ? s[0].toUpperCase() + s.slice(1) : s);
	if (words === text) return capital(text);
	console.error(text);
	let what = method === "Edit" && edit ? edit : doing[method];
	if (!what || !first) return capital(words);
	what = what.replaceAll("%s", doc);
	return words ? `Couldn't ${what}: ${words}` : `Couldn't ${what}.`;
}
