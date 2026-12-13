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
    ";return {esc,fmtSize,pathBase,parentOf,crumbsOf,fuzzyScore,mdToHtml,parseHotkey,hotkeyMatches,iconFor,CLASS_CATEGORIES,WAREHOUSE_FOLDERS,joinPath,destForCategory,classifyEntry,isCredentialLike,suggestName,learnKeyword,healthScore,ttlStatus,ageBucket,duplicateCandidates,smartFilter,passwordStrength,generatePassword,defaultClassify,warehouseReadmeText};"
)();
const { fmtSize, pathBase, parentOf, crumbsOf, fuzzyScore, mdToHtml, parseHotkey, hotkeyMatches, classifyEntry, destForCategory, isCredentialLike, suggestName, learnKeyword, healthScore, ttlStatus, ageBucket, duplicateCandidates, smartFilter, passwordStrength, generatePassword, joinPath } = pure;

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


// ---- v0.2 classification rules engine ----
const NOW = new Date("2026-12-13T10:00:00").getTime();
const CTX = {
  warehouseRoot: "D:\\FileStack倉庫",
  documents: "C:\\Users\\yuting\\Documents",
  docFolders: [
    { name: "專案A", path: "C:\\Users\\yuting\\Documents\\專案A" },
    { name: "圖片", path: "C:\\Users\\yuting\\Documents\\圖片" },
  ],
  rules: [],
  now: NOW,
};
const ent = (name, ext, extra) =>
  Object.assign({ name, path: "C:\\Users\\yuting\\Desktop\\" + name,
    isDir: false, size: 1024, mtime: NOW, ext }, extra || {});

// Meeting notes -> 02_會議記錄/YYYY/YYYY-MM, high confidence, naming assistant
let c = classifyEntry(ent("週會會議紀錄.md", "md"), CTX);
assert.equal(c.category, "meeting");
assert.equal(c.confidence, "高");
assert.equal(c.destDir, "D:\\FileStack倉庫\\02_會議記錄\\2026\\2026-12");
assert.equal(c.suggestedName, "2026-12-13_會議_週會.md");

// Credentials win over everything, incl. generic .txt
c = classifyEntry(ent("credentials.txt", "txt"), CTX);
assert.equal(c.category, "credential");
assert(isCredentialLike(ent("公司帳密.txt", "txt")));
assert(isCredentialLike(ent("api_token.json", "json")));
assert(!isCredentialLike(ent("monkey-notes.txt", "txt")), "key inside word must not match");
assert(!isCredentialLike(ent("會議紀錄.md", "md")));

// Logs / temp / installer / image / document / folder / unclassified
assert.equal(classifyEntry(ent("app.log", "log"), CTX).category, "logs");
assert.equal(classifyEntry(ent("error日誌.txt", "txt"), CTX).category, "logs");
assert.equal(classifyEntry(ent("暫存備份.zip", "zip"), CTX).category, "installer");
assert.equal(classifyEntry(ent("scratch.tmp", "tmp"), CTX).category, "temp");
assert.equal(classifyEntry(ent("截圖 2026.png", "png"), CTX).category, "image");
assert.equal(classifyEntry(ent("photo.jpg", "jpg"), CTX).destDir,
  "C:\\Users\\yuting\\Documents\\圖片", "existing Documents/圖片 wins");
assert.equal(classifyEntry(ent("專案A需求.docx", "docx"), CTX).destDir,
  "C:\\Users\\yuting\\Documents\\專案A", "Documents folder-name learning");
assert.equal(classifyEntry(ent("報告.pdf", "pdf"), CTX).destDir,
  "D:\\FileStack倉庫\\01_專案");
c = classifyEntry(ent("新專案資料", "", { isDir: true, size: -1 }), CTX);
assert.equal(c.category, "project");
assert.equal(c.destDir, "D:\\FileStack倉庫\\01_專案");
c = classifyEntry(ent("mystery.xyz", "xyz"), CTX);
assert.equal(c.category, "unclassified");
assert.equal(c.confidence, "低");

// Big file -> warehouse installer/large, old temp stays temp
c = classifyEntry(ent("backup.iso", "iso", { size: 500 * 1024 * 1024 }), CTX);
assert.equal(c.category, "installer");
assert(c.reasons.some((r) => r.includes("大檔")));

// User rules override built-ins; ext rules work
const CTX_RULES = Object.assign({}, CTX, { rules: [
  { pattern: "週報", type: "keyword", category: "meeting" },
  { pattern: "log", type: "ext", category: "archive" },
]});
assert.equal(classifyEntry(ent("本週週報.docx", "docx"), CTX_RULES).category, "meeting");
assert.equal(classifyEntry(ent("app.log", "log"), CTX_RULES).category, "archive");

// Destination templating
assert.equal(destForCategory("logs", ent("a.log", "log"), CTX),
  "D:\\FileStack倉庫\\04_Logs\\2026-12");
assert.equal(destForCategory("temp", ent("a.tmp", "tmp"), CTX),
  "D:\\FileStack倉庫\\03_暫存區");
assert.equal(joinPath("D:\\倉庫\\", "\\01_專案\\"), "D:\\倉庫\\01_專案");

// Naming assistant + learn keyword
assert.equal(suggestName(ent("2026-12-13_會議_週會.md", "md"), "meeting"), null);
assert.equal(learnKeyword("專案A週會紀錄.md"), "專案");
assert.equal(learnKeyword("deploy-notes.txt"), "deploy");

// Health score: credentials hurt most
const clean = healthScore({ total: 10, credentialCount: 0, unclassified: 0, old30: 0, old90: 0, duplicates: 0, threshold: 25 });
assert.equal(clean.score, 100);
const messy = healthScore({ total: 60, credentialCount: 3, unclassified: 5, old30: 4, old90: 3, duplicates: 2, threshold: 25 });
assert(messy.score < 40, "messy desktop must score low: " + messy.score);
assert(healthScore({ total: 10, credentialCount: 1, threshold: 25 }).score <= 85);

// Age buckets + TTL
assert.equal(ageBucket(NOW, NOW), "today");
assert.equal(ageBucket(NOW - 40 * 86400000, NOW), "old30");
assert.equal(ageBucket(NOW - 100 * 86400000, NOW), "old90");
assert(ttlStatus({ expiresAt: NOW - 86400000 }, NOW).expired);
assert.equal(ttlStatus({ expiresAt: NOW + 5 * 86400000 }, NOW).daysLeft, 5);

// Duplicate candidates: same name+size only
const dups = duplicateCandidates(
  [ent("a.txt", "txt", { size: 10 }), ent("b.txt", "txt", { size: 20 })],
  [{ name: "a.txt", path: "D:\\x\\a.txt", isDir: false, size: 10 },
   { name: "b.txt", path: "D:\\x\\b.txt", isDir: false, size: 99 }]);
assert.equal(dups.length, 1);
assert.equal(dups[0].desktop.name, "a.txt");

// Smart collections
const items = [ent("會議.md", "md"), ent("app.log", "log"),
  ent("credentials.txt", "txt"),
  ent("big.iso", "iso", { size: 200 * 1024 * 1024 }),
  ent("old.tmp", "tmp", { mtime: NOW - 60 * 86400000 })];
assert.equal(smartFilter(items, "meeting", CTX).length, 1);
assert.equal(smartFilter(items, "credential", CTX).length, 1);
assert.equal(smartFilter(items, "large", CTX).length, 1);
assert.equal(smartFilter(items, "recent7", CTX).length, 4);
assert.equal(smartFilter(items, "expired",
  Object.assign({}, CTX, { expiredPaths: [items[4].path] })).length, 1);

// Vault helpers: strength + generator
assert(passwordStrength("abc").score <= 1);
assert(passwordStrength("Correct-Horse-Battery-9!").score >= 4);
const gen = generatePassword({ length: 24, symbols: true });
assert.equal(gen.length, 24);
assert(/^[A-Za-z0-9!@#$%^&*()\-_=+\[\]{}]+$/.test(gen));

console.log("js_logic.test.mjs: all assertions passed");
