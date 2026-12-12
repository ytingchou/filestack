// Pure-logic tests for the embedded UI. Extracts the marked PURE section
// from web/index.html so the tests always run against the shipped code.
// Run: node tests/js_logic.test.mjs
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { dirname, join } from "node:path";
import assert from "node:assert";

const here = dirname(fileURLToPath(import.meta.url));
const html = readFileSync(join(here, "..", "web", "index.html"), "utf8");
const m = html.match(/\/\/ ==PURE-BEGIN==([\s\S]*?)\/\/ ==PURE-END==/);
assert(m, "PURE section markers not found");
const pure = new Function(
  m[1] +
    ";return {esc,fmtSize,pathBase,parentOf,crumbsOf,fuzzyScore,mdToHtml,parseHotkey,hotkeyMatches,iconFor};"
)();
const { fmtSize, pathBase, parentOf, crumbsOf, fuzzyScore, mdToHtml, parseHotkey, hotkeyMatches } = pure;

// fmtSize
assert.equal(fmtSize(0), "0 B");
assert.equal(fmtSize(1536), "1.5 KB");
assert.equal(fmtSize(-1), "—");

// paths
assert.equal(pathBase("C:\\Users\\yuting\\Documents"), "Documents");
assert.equal(pathBase("::pc"), "本機");
assert.equal(parentOf("C:\\Users\\yuting"), "C:\\Users");
assert.equal(parentOf("C:\\"), "::pc");
assert.deepEqual(
  crumbsOf("C:\\Users\\yuting").map((c) => c.path),
  ["::pc", "C:\\", "C:\\Users", "C:\\Users\\yuting"]
);

// fuzzy
assert(fuzzyScore("doc", "Documents") > 0);
assert.equal(fuzzyScore("xyz", "Documents"), -1);
assert(fuzzyScore("文件", "我的文件夾") > 0);
assert(fuzzyScore("dl", "Downloads") > fuzzyScore("dl", "dxxxxxxl"));

// markdown
const md = [
  "# 標題",
  "",
  "這是 **粗體** 與 `code` 與 [連結](https://example.com)。",
  "",
  "- [x] 完成事項",
  "- [ ] 待辦事項",
  "",
  "| 名稱 | 值 |",
  "|---|---|",
  "| 甲 | 1 |",
  "",
  "```go",
  "fmt.Println(\"<hi>\")",
  "```",
  "",
  "> 引言",
  "",
  "---",
].join("\n");
const out = mdToHtml(md);
assert(out.includes("<h1>標題</h1>"), out);
assert(out.includes("<strong>粗體</strong>"));
assert(out.includes("<code>code</code>"));
assert(out.includes("checked"));
assert(out.includes("<table>") && out.includes("<td>甲</td>"));
assert(out.includes("&lt;hi&gt;"), "code block must be escaped");
assert(out.includes("<blockquote>引言</blockquote>"));
assert(out.includes("<hr>"));
// XSS: raw HTML in markdown is escaped, not injected.
assert(!mdToHtml("<script>alert(1)</script>").includes("<script>"));

// hotkeys
const hk = parseHotkey("Ctrl+Shift+H");
assert.deepEqual(hk, { ctrl: true, alt: false, shift: true, key: "h" });
assert(hotkeyMatches(hk, { ctrlKey: true, altKey: false, shiftKey: true, key: "H" }));
assert(!hotkeyMatches(hk, { ctrlKey: true, altKey: false, shiftKey: false, key: "h" }));
assert.equal(parseHotkey(""), null);

console.log("js_logic.test.mjs: all assertions passed");
