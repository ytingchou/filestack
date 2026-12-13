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
    ";return {esc,fmtSize,pathBase,parentOf,crumbsOf,fuzzyScore,mdToHtml,parseHotkey,hotkeyMatches,iconFor,CLASS_CATEGORIES,WAREHOUSE_FOLDERS,joinPath,destForCategory,classifyEntry,isCredentialLike,suggestName,learnKeyword,healthScore,ttlStatus,ageBucket,duplicateCandidates,smartFilter,passwordStrength,generatePassword,defaultClassify,warehouseReadmeText,defaultOnboarding,normalizeOnboarding,onboardingDecision,TOUR_STEPS,CHECKLIST_ITEMS,checklistStatus,defaultContextState,normalizeContextState,sanitizeFolderTitle,interruptFolderName,elapsedLabel,dateKey,shouldShowMorning,noteVisible,noteTriggerLabel,pruneOpenEvents,companionScores,logLevelOf,logTimestampOf,normalizeLogMessage,isLogLike,parseLogText,compareLogCategories,redactText,parseVersionName,formatDateToken,bumpVersionToken,weeklyRelayDate,nextVersionName,groupVersionChains,versionBadgeMap,learnVersionRule,TERMINAL_SHELLS,normalizeTerminalShell,terminalShellLabel,psCdCommand,evaporationInfo,evaporationForecast,vaultHealthAnalyze,DATA_SECTIONS,EXPORT_PROFILES,profileSections,buildSectionsFromState,sectionItemCount,buildUnifiedEnvelope,parseImportData,importConflicts,autoBackupDue,handoverMarkdown,FEATURE_CATALOG,TIP_CATALOG,featureById,tipById,defaultCoach,normalizeCoach,coachHashKey,coachMastered,coachMasteryLevel,tipTrigger,tipWhyText,tipShouldFire,coachPickTip,matchIntent,nextSuggestedFeature,errorHelpFor,SCREEN_GUIDES,pruneCoachStats};"
)();
const { fmtSize, pathBase, parentOf, crumbsOf, fuzzyScore, mdToHtml, parseHotkey, hotkeyMatches, classifyEntry, destForCategory, isCredentialLike, suggestName, learnKeyword, healthScore, ttlStatus, ageBucket, duplicateCandidates, smartFilter, passwordStrength, generatePassword, joinPath, defaultOnboarding, normalizeOnboarding, onboardingDecision, TOUR_STEPS, CHECKLIST_ITEMS, checklistStatus, defaultContextState, normalizeContextState, sanitizeFolderTitle, interruptFolderName, elapsedLabel, dateKey, shouldShowMorning, noteVisible, noteTriggerLabel, pruneOpenEvents, companionScores, logLevelOf, logTimestampOf, normalizeLogMessage, isLogLike, parseLogText, compareLogCategories, redactText, parseVersionName, formatDateToken, bumpVersionToken, weeklyRelayDate, nextVersionName, groupVersionChains, versionBadgeMap, learnVersionRule, TERMINAL_SHELLS, normalizeTerminalShell, terminalShellLabel, psCdCommand, evaporationInfo, evaporationForecast, vaultHealthAnalyze, DATA_SECTIONS, EXPORT_PROFILES, profileSections, buildSectionsFromState, sectionItemCount, buildUnifiedEnvelope, parseImportData, importConflicts, autoBackupDue, handoverMarkdown, FEATURE_CATALOG, TIP_CATALOG, featureById, tipById, defaultCoach, normalizeCoach, coachHashKey, coachMastered, coachMasteryLevel, tipTrigger, tipWhyText, tipShouldFire, coachPickTip, matchIntent, nextSuggestedFeature, errorHelpFor, SCREEN_GUIDES, pruneCoachStats } = pure;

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

// ---- v0.2.1 onboarding: defaults, decision, checklist, tour steps ----
const ob = defaultOnboarding();
assert.equal(ob.welcomeSeen, false);
assert.equal(ob.tourDone, false);
assert.equal(ob.checklistDismissed, false);
assert.deepEqual(ob.flags,
  { healthViewed: false, paletteUsed: false, credentialsImported: false });
// normalize fills missing fields, keeps set ones, never invents secrets
const ob2 = normalizeOnboarding({ welcomeSeen: true, flags: { paletteUsed: true } });
assert.equal(ob2.welcomeSeen, true);
assert.equal(ob2.flags.paletteUsed, true);
assert.equal(ob2.flags.healthViewed, false);
assert.equal(ob2.manual.credentialsImported, false);
assert.equal(normalizeOnboarding(null).tourStep, 0);
assert.equal(normalizeOnboarding({ tourStep: -3 }).tourStep, 0);

// Fresh install -> welcome; pre-v0.2.1 upgrade -> whatsnew (never forced
// tour); answered welcome / seen whatsnew -> none
assert.equal(onboardingDecision({}), "welcome");
assert.equal(onboardingDecision(
  { existingWithoutOnboarding: true, welcomeSeen: false }), "whatsnew");
assert.equal(onboardingDecision(
  { existingWithoutOnboarding: true, whatsNewSeen: true, welcomeSeen: true }),
  "none");
assert.equal(onboardingDecision({ welcomeSeen: true }), "none");

// Tour steps sanity: 8-11 steps, unique ids, non-empty targets/copy
assert(TOUR_STEPS.length >= 8 && TOUR_STEPS.length <= 12);
assert.equal(new Set(TOUR_STEPS.map((s) => s.id)).size, TOUR_STEPS.length);
for (const s of TOUR_STEPS) {
  assert(s.target && s.target.length > 1, "tour target: " + s.id);
  assert(s.title && s.body, "tour copy: " + s.id);
}
assert(TOUR_STEPS.some((s) => (s.title + s.body).includes("Ctrl+Shift+J")));
assert(TOUR_STEPS.some((s) => (s.title + s.body).includes("Ctrl+Shift+V")));
assert(TOUR_STEPS.some((s) => (s.title + s.body).includes("Ctrl+Shift+I")));
assert(TOUR_STEPS.some((s) => (s.title + s.body).includes("Ctrl+P")));

// Checklist: 6 items, progress + next + completion detection
assert.equal(CHECKLIST_ITEMS.length, 6);
assert.equal(new Set(CHECKLIST_ITEMS.map((i) => i.id)).size, 6);
let cs = checklistStatus({});
assert.equal(cs.doneCount, 0);
assert.equal(cs.percent, 0);
assert.equal(cs.complete, false);
assert.equal(cs.next.id, "warehouse");
cs = checklistStatus({ warehouseReady: true, warehouseExists: true,
  vaultExists: true, healthViewed: true });
assert.equal(cs.doneCount, 3);
assert.equal(cs.percent, 50);
assert.equal(cs.next.id, "credentials");
// warehouse configured but folder missing -> not done
assert.equal(checklistStatus(
  { warehouseReady: true, warehouseExists: false }).items[0].done, false);
// credentials via manual check counts; journal batch counts as triage done
cs = checklistStatus({ warehouseReady: true, warehouseExists: true,
  vaultExists: true, credentialsManual: true, healthViewed: true,
  journalBatches: 1, paletteUsed: true });
assert.equal(cs.doneCount, 6);
assert.equal(cs.complete, true);
assert.equal(cs.next, null);
assert.equal(checklistStatus({ journalBatches: 0 }).items
  .find((i) => i.id === "triage").done, false);

// ---- v0.3 工作脈絡版 pure logic ----
const dc = defaultContextState();
assert.deepEqual(dc.interruptStack, []);
assert.equal(dc.companionEnabled, true);
const nc = normalizeContextState({ notes: [{ id: "n1" }], interruptStack: "x" });
assert.equal(nc.notes.length, 1);
assert.deepEqual(nc.interruptStack, []);
assert.equal(normalizeContextState(null).morningEnabled, true);
assert.equal(sanitizeFolderTitle('客戶/A:急件?'), "客戶-A-急件-");
assert.equal(sanitizeFolderTitle("   "), "未命名插單");
const folder = interruptFolderName("老闆急件", new Date(2026, 11, 13, 14, 5).getTime());
assert.equal(folder, "插單_20261213-1405_老闆急件");
assert.equal(elapsedLabel(0, 30 * 60000), "已進行 30 分鐘");
assert.equal(elapsedLabel(0, 125 * 60000), "已進行 2 小時 5 分鐘");
assert.equal(dateKey(new Date(2026, 0, 2).getTime()), "2026-01-02");
assert.equal(shouldShowMorning({ shutdown: { date: "2026-12-12" },
  today: "2026-12-13", shownDate: "", enabled: true }), true);
assert.equal(shouldShowMorning({ shutdown: { date: "2026-12-13" },
  today: "2026-12-13", enabled: true }), false);
assert.equal(shouldShowMorning({ shutdown: { date: "2026-12-12" },
  today: "2026-12-13", shownDate: "2026-12-13", enabled: true }), false);
assert.equal(shouldShowMorning({ shutdown: { date: "2026-12-12" },
  today: "2026-12-13", enabled: false }), false);
assert.equal(shouldShowMorning({ today: "2026-12-13" }), false);

// notes triggers
const now0 = 1000000000000;
assert.equal(noteVisible({ trigger: "nextOpen", read: false }, { now: now0 }), true);
assert.equal(noteVisible({ trigger: "nextOpen", read: true }, { now: now0 }), false);
assert.equal(noteVisible({ trigger: "always", read: true }, { now: now0 }), true);
assert.equal(noteVisible({ trigger: "days", dueAt: now0 + 1000, read: false },
  { now: now0 }), false);
assert.equal(noteVisible({ trigger: "days", dueAt: now0 - 1000, read: false },
  { now: now0 }), true);
assert.equal(noteVisible({ trigger: "modified", baseMtime: 1000, read: false },
  { now: now0, mtime: 5000 }), true);
assert.equal(noteVisible({ trigger: "modified", baseMtime: 1000, read: false },
  { now: now0, mtime: 1500 }), false);
assert(noteTriggerLabel({ trigger: "days", days: 3 }).includes("3 天"));

// companion co-occurrence + pruning
const ev = [
  { path: "C:\\a.txt", name: "a.txt", ts: now0, workspaceId: "w1" },
  { path: "C:\\b.txt", name: "b.txt", ts: now0 + 10 * 60000, workspaceId: "w1" },
  { path: "C:\\c.txt", name: "c.txt", ts: now0 + 20 * 60000, workspaceId: "w2" },
  { path: "C:\\d.txt", name: "d.txt", ts: now0 + 90 * 60000, workspaceId: "w1" },
  { path: "C:\\a.txt", name: "a.txt", ts: now0 + 86400000, workspaceId: "w1" },
  { path: "C:\\b.txt", name: "b.txt", ts: now0 + 86400000 + 5 * 60000, workspaceId: "w1" },
];
const comp = companionScores(ev, "C:\\a.txt", now0 + 86400000);
assert.equal(comp.length, 1); // c is other workspace, d outside 30-min window
assert.equal(comp[0].name, "b.txt");
assert.equal(comp[0].count, 2);
assert(comp[0].score > 1 && comp[0].score <= 2);
assert.equal(pruneOpenEvents(
  [{ path: "x", ts: now0 - 91 * 86400000 }, { path: "y", ts: now0 }], now0).length, 1);
assert.equal(pruneOpenEvents(
  Array.from({ length: 3000 }, (_, i) => ({ path: "p" + i, ts: now0 })), now0).length, 2000);

// log lens parsing / categories / compare
const logA = [
  "2026-12-13 10:00:00 INFO server started on port 8080",
  "2026-12-13 10:01:00 ERROR connection to 10.0.0.5:5432 failed after 3000 ms",
  "2026-12-13 10:02:00 ERROR connection to 10.0.0.9:5432 failed after 5000 ms",
  "2026-12-13 10:03:00 WARN disk usage at 91 percent",
  "2026-12-13 10:04:00 FATAL out of memory",
  "plain line without level",
].join("\n");
const parsed = parseLogText(logA);
assert.equal(parsed.totalLines, 6);
assert.equal(parsed.stats.error, 2);
assert.equal(parsed.stats.warn, 1);
assert.equal(parsed.stats.fatal, 1);
assert.equal(parsed.categories[0].count, 2); // repeated errors grouped
assert(parsed.categories[0].message.includes("<IP>"));
assert.equal(parsed.errors[0].lineNo, 2);
assert(parsed.stats.timeStart < parsed.stats.timeEnd);
assert.equal(logLevelOf("something ERROR happened"), "ERROR");
assert.equal(logLevelOf("all good here"), "");
assert(logTimestampOf("2026-12-13 10:00:00 INFO x") != null);
assert(normalizeLogMessage(
  "2026-12-13 10:00:00 ERROR user 12345 failed").includes("<N>"));
assert.equal(isLogLike("app.log", ""), true);
assert.equal(isLogLike("notes.txt", "hello\nworld"), false);
assert.equal(isLogLike("trace.txt", logA), true);
const logB = [
  "2026-12-14 09:00:00 ERROR connection to 10.0.0.5:5432 failed after 1000 ms",
  "2026-12-14 09:01:00 ERROR new failure mode xyz",
].join("\n");
const diff = compareLogCategories(parsed.categories, parseLogText(logB).categories);
assert.equal(diff.added.length, 1);
assert(diff.gone.length >= 2); // WARN + FATAL gone
assert(diff.changed.some((c) => c.before === 2 && c.after === 1));

// redaction: fake secrets masked, normal text preserved
const dirty = [
  "2026-12-13 10:00:00 INFO login password=FakePass123 user=alice",
  "Authorization: Bearer abcdef1234567890XYZtoken",
  "connect postgres://dbuser:dbpass99@10.1.2.3:5432/app",
  "api_key: sk-live-1234567890abcdef",
  "contact alice@example.com from 192.168.1.50",
  "id A123456789 card 4111-1111-1111-1111",
  "hash deadbeefdeadbeefdeadbeefdeadbeefdeadbeef",
  "normal message about quarterly report version 3",
].join("\n");
const red = redactText(dirty);
for (const secret of ["FakePass123", "abcdef1234567890XYZtoken", "dbpass99",
  "sk-live-1234567890abcdef", "alice@example.com", "192.168.1.50",
  "A123456789", "4111-1111-1111-1111",
  "deadbeefdeadbeefdeadbeefdeadbeefdeadbeef"])
  assert(!red.text.includes(secret), "secret leaked: " + secret);
assert(red.text.includes("quarterly report version 3"));
assert(red.text.includes("login"));
assert(red.total >= 8);
assert(red.counts.password >= 2);
assert(red.counts.ip >= 1);
assert(red.counts.email === 1);
assert(red.counts.idCard === 1);
assert(red.counts.creditCard === 1);
assert(red.counts.urlCred === 1);
const cleanRed = redactText("2026-12-13 INFO all systems normal, 42 users online");
assert.equal(cleanRed.total, 0);
assert(cleanRed.text.includes("42 users"));

// ---- 版本接力 Version Relay ----
let pv = parseVersionName("老闆簡報_20261210_v2.pptx");
assert.equal(pv.date.y, 2026); assert.equal(pv.date.m, 12); assert.equal(pv.date.d, 10);
assert.equal(pv.date.format, "YYYYMMDD");
assert.equal(pv.version.num, 2); assert.equal(pv.topic, "老闆簡報");
assert.equal(pv.versionLabel, "v2");
pv = parseVersionName("Weekly會議-2026-12-07-V1.1.pptx");
assert.equal(pv.date.format, "YYYY-MM-DD");
assert.equal(pv.version.num, 1); assert.equal(pv.version.minor, 1);
assert.equal(pv.topic, "Weekly會議");
pv = parseVersionName("報告_2026_12_01_rev2.docx");
assert.equal(pv.date.format, "YYYY_MM_DD");
assert.equal(pv.version.kind, "rev"); assert.equal(pv.version.num, 2);
pv = parseVersionName("提案_1210_final.pptx");
assert.equal(pv.date.format, "MMDD"); assert.equal(pv.date.m, 12);
assert.equal(pv.version.kind, "final"); assert.equal(pv.versionLabel, "final");
pv = parseVersionName("提案_final2.pptx");
assert.equal(pv.version.num, 2);
pv = parseVersionName("計畫書_第3版_20261201.docx");
assert.equal(pv.version.kind, "zh"); assert.equal(pv.version.num, 3);
pv = parseVersionName("普通檔案.txt");
assert.equal(pv.date, null); assert.equal(pv.version, null);

const today = new Date(2026, 11, 13); // 2026-12-13 Sunday
assert.equal(nextVersionName("老闆簡報_20261210_v2.pptx", { today }),
  "老闆簡報_20261213_v3.pptx");
assert.equal(nextVersionName("Weekly會議-2026-12-07-V1.1.pptx", { today }),
  "Weekly會議-2026-12-13-V1.2.pptx");
assert.equal(nextVersionName("報告_2026_12_01_rev2.docx", { today }),
  "報告_2026_12_13_rev3.docx");
assert.equal(nextVersionName("提案_1210_final.pptx", { today }),
  "提案_1213_final2.pptx");
assert.equal(nextVersionName("簡報_20261210.pptx", { today }),
  "簡報_20261213_v2.pptx");
assert.equal(nextVersionName("簡報.pptx", { today }), "簡報_v2.pptx");
assert.equal(bumpVersionToken(parseVersionName("x_v9.pptx").version), "v10");

// weekly: 2026-12-07 Monday, today 2026-12-14 Monday -> +7 = 12-14
const monday = new Date(2026, 11, 14);
assert.equal(weeklyRelayDate(parseVersionName("Weekly_20261207.pptx"), monday)
  .getDate(), 14);
assert.equal(nextVersionName("Weekly會議_20261207_v2.pptx",
  { mode: "weekly", today: monday }), "Weekly會議_20261214_v3.pptx");
assert.equal(nextVersionName("Weekly會議_20261207_v2.pptx",
  { mode: "weekly", today: monday, resetVersion: true }),
  "Weekly會議_20261214.pptx");
// not same weekday -> today
assert.equal(nextVersionName("Weekly會議_20261207.pptx",
  { mode: "weekly", today }), "Weekly會議_20261213.pptx");

// chains + badges + latest
const chainEntries = [
  { name: "老闆簡報_20261201_v1.pptx", path: "D:\\a_v1", size: 100, mtime: 1 },
  { name: "老闆簡報_20261208_v2.pptx", path: "D:\\a_v2", size: 120, mtime: 2 },
  { name: "老闆簡報_20261213_v3.pptx", path: "D:\\a_v3", size: 130, mtime: 3 },
  { name: "其他_20261213_v1.pptx", path: "D:\\b_v1", size: 50, mtime: 3 },
  { name: "普通.txt", path: "D:\\c", size: 10, mtime: 3 },
];
const chains = groupVersionChains(chainEntries);
assert.equal(chains.length, 1);
assert.equal(chains[0].items.length, 3);
assert.equal(chains[0].latest.name, "老闆簡報_20261213_v3.pptx");
assert.equal(chains[0].extraCount, 2);
const badges = versionBadgeMap(chainEntries);
assert.equal(badges["D:\\a_v3"].label, "v3 · 共3版");
assert.equal(badges["D:\\a_v3"].isLatest, true);
assert.equal(badges["D:\\a_v1"].isLatest, false);
const rule = learnVersionRule("簡報_20261210_v2.pptx", "簡報-2026-12-13-v3.pptx");
assert.equal(rule.dateFormat, "YYYY-MM-DD");
assert.equal(rule.separator, "-");

// quick terminal (v0.3.1): shell preference + cd command escaping
assert.deepEqual(TERMINAL_SHELLS.map((x) => x[0]),
  ["auto", "pwsh", "powershell", "wt", "cmd"]);
assert.equal(normalizeTerminalShell("pwsh"), "pwsh");
assert.equal(normalizeTerminalShell("wt"), "wt");
assert.equal(normalizeTerminalShell(undefined), "auto");
assert.equal(normalizeTerminalShell("bash"), "auto");
assert(terminalShellLabel("auto").includes("PowerShell 7"));
assert.equal(psCdCommand("C:\\Users\\yuting"), "cd 'C:\\Users\\yuting'");
assert.equal(psCdCommand("D:\\My Documents\\專案 & 備份 [v2]"),
  "cd 'D:\\My Documents\\專案 & 備份 [v2]'");
assert.equal(psCdCommand("C:\\it's here"), "cd 'C:\\it''s here'");
assert.equal(psCdCommand("D:\\$money`tick;rm"), "cd 'D:\\$money`tick;rm'");


// ---- v0.4 desktop evaporation ----
const DAY = 86400000;
const evEntry = (days, extra) => Object.assign(
  { name: "f.txt", path: "C:\\Desktop\\f.txt", isDir: false,
    mtime: NOW - days * DAY }, extra || {});
const evCtx = { now: NOW, isDesktop: true, pinned: [], marked: [], ttl: [],
  tempDays: 14, desktopDays: 30 };
assert.equal(evaporationInfo(evEntry(1), evCtx).level, 0);
assert.equal(evaporationInfo(evEntry(10), evCtx).level, 1);
assert(evaporationInfo(evEntry(10), evCtx).chip.includes("10 天"));
const ev30 = evaporationInfo(evEntry(45), evCtx);
assert.equal(ev30.due, true); // past 30d grace
assert(ev30.opacity >= 0.5); // stays readable
const evPinned = evaporationInfo(evEntry(90),
  Object.assign({}, evCtx, { pinned: ["C:\\Desktop\\f.txt"] }));
assert.equal(evPinned.due, false);
assert.equal(evPinned.opacity, 1);
const evMarked = evaporationInfo(evEntry(1), Object.assign({}, evCtx,
  { marked: [{ path: "C:\\Desktop\\f.txt", evaporateAt: NOW - DAY }] }));
assert.equal(evMarked.due, true);
const evTtl = evaporationInfo(evEntry(1), Object.assign({}, evCtx,
  { ttl: [{ path: "C:\\Desktop\\f.txt", expiresAt: NOW + 3 * DAY }] }));
assert.equal(evTtl.due, false);
assert(evTtl.chip.includes("3 天後蒸發"));
const fc = evaporationForecast([
  evEntry(40, { path: "C:\\Desktop\\a", name: "a" }),
  evEntry(28, { path: "C:\\Desktop\\b", name: "b" }),
  evEntry(1, { path: "C:\\Desktop\\c", name: "c" }),
], evCtx);
assert.equal(fc.dueNow.length, 1);
assert.equal(fc.within7, 2); // due now + within 7 days
assert.equal(fc.projectedCount, 1);

// ---- v0.4 credential health ----
const strong = "Xq7!mZ2#pL9$vR4&";
const health = vaultHealthAnalyze([
  { id: "1", type: "login", title: "A", username: "u", password: "123456",
    url: "", notes: "", createdAt: NOW, updatedAt: NOW,
    passwordChangedAt: NOW },
  { id: "2", type: "login", title: "B", username: "u", password: strong,
    url: "https://b", notes: "n", createdAt: NOW - 400 * DAY,
    updatedAt: NOW - 400 * DAY, passwordChangedAt: NOW - 400 * DAY },
  { id: "3", type: "login", title: "C", username: "u", password: strong,
    url: "https://c", notes: "n", createdAt: NOW, updatedAt: NOW,
    passwordChangedAt: NOW },
  { id: "4", type: "login", title: "B", username: "u",
    password: "An0ther!Str0ng#99", url: "https://b2", notes: "n",
    createdAt: NOW, updatedAt: NOW, passwordChangedAt: NOW },
  { id: "5", type: "note", title: "dump", content: "密碼: hunter2\n帳號: x",
    createdAt: NOW, updatedAt: NOW },
  { id: "6", type: "login", title: "Snoozed", username: "u",
    password: "123456", url: "", notes: "", createdAt: NOW,
    updatedAt: NOW, passwordChangedAt: NOW,
    healthSnoozeUntil: NOW + 10 * DAY },
], NOW);
const kinds = health.issues.map((i) => i.type);
assert(kinds.includes("weak"));
assert(kinds.includes("common"));
assert(kinds.includes("reused"));
assert(kinds.includes("old"));
assert(kinds.includes("missing"));
assert(kinds.includes("duplicate"));
assert(kinds.includes("unstructured-note"));
assert(!health.issues.some((i) => i.entryId === "6")); // snoozed
assert(health.rotationDue >= 3);
assert(health.score < 100);
const healthJson = JSON.stringify(health);
assert(!healthJson.includes(strong)); // no password in report
assert(!healthJson.includes("hunter2"));

// ---- v0.4 data center pure logic ----
assert(profileSections("share").includes("bookmarks"));
assert(!profileSections("share").includes("futureNotes"));
assert(!profileSections("share").includes("vaultEncrypted"));
assert(profileSections("move").includes("vaultEncrypted"));
assert.deepEqual(profileSections("custom", ["bookmarks"]), ["bookmarks"]);
const fakeState = {
  workspaces: [{ id: "w1", name: "專案", tabs: [], groups: [] }],
  activeWorkspaceId: "w1",
  bookmarks: [{ id: "b1", name: "文件", path: "C:\\Docs" }],
  quickLocations: [{ id: "q1", name: "桌面", path: "C:\\Desktop" }],
  settings: { theme: "dark" }, onboarding: { welcomeSeen: true },
  classify: { rules: [{ id: "r1", pattern: "x", category: "temp" }],
    settings: {}, ttl: [{ path: "C:\\t", expiresAt: 1 }],
    warehouseRoot: "D:\\倉庫", warehouseReady: true },
  context: { notes: [{ id: "n1", path: "C:\\a", text: "hi" }],
    versionStatus: { "C:\\a": { reviewRound: 1 } }, versionRules: {},
    interruptStack: [{ title: "插單" }],
    openEvents: [{ path: "C:\\a", ts: 1 }], companionEnabled: true },
};
const shareSections = buildSectionsFromState(fakeState, { profile: "share" });
assert(!("futureNotes" in shareSections));
assert(!("interruptStack" in shareSections));
assert(!("companionHistory" in shareSections));
assert(!JSON.stringify(shareSections).includes("hi")); // scrubbed notes
const fullSections = buildSectionsFromState(fakeState,
  { profile: "full", vaultBlob: { base64: "QUJD", size: 3 } });
assert.equal(fullSections.vaultEncrypted.base64, "QUJD");
assert.equal(sectionItemCount("bookmarks", fullSections.bookmarks), 1);
assert.equal(sectionItemCount("workspaces", fullSections.workspaces), 1);
const envelope = buildUnifiedEnvelope(fullSections,
  { profile: "full", appVersion: "0.4.0" });
assert.equal(envelope.formatVersion, 2);
assert.equal(envelope.manifest.sections.length,
  Object.keys(fullSections).length);
const parsedV2 = parseImportData(envelope);
assert.equal(parsedV2.ok, true);
assert.equal(parsedV2.format, "v2");
const parsedLegacy = parseImportData({ app: "FileStack", kind: "bookmarks",
  version: 1, data: { bookmarks: [{ name: "x", path: "C:\\x" }] } });
assert.equal(parsedLegacy.ok, true);
assert.equal(parsedLegacy.format, "legacy");
assert.equal(parsedLegacy.sections.bookmarks.bookmarks.length, 1);
const parsedBackup = parseImportData({ app: "FileStack", kind: "backup",
  version: 1, data: { state: fakeState } });
assert.equal(parsedBackup.ok, true);
assert.equal(parsedBackup.format, "legacy-backup");
assert(parsedBackup.sections.workspaces);
assert.equal(parseImportData({ hello: 1 }).ok, false);
const conflicts = importConflicts(fakeState, fullSections);
assert(conflicts.some((c) => c.includes("專案")));
assert(conflicts.some((c) => c.includes("加密保險箱")));
assert.equal(autoBackupDue(0, NOW, true), true);
assert.equal(autoBackupDue(NOW - 1000, NOW, true), false);
assert.equal(autoBackupDue(0, NOW, false), false);

// ---- v0.4 handover markdown ----
const ho = handoverMarkdown({
  name: "專案X", generatedAt: "2026/12/14", sourceLabel: "工作區",
  keyFiles: [{ name: "簡報.pptx", path: "D:\\p\\簡報.pptx",
    sizeLabel: "1 MB", modifiedLabel: "2026-12-13" }],
  latestVersions: [{ topic: "簡報", name: "簡報_v3.pptx",
    path: "D:\\p\\簡報_v3.pptx", statusLabel: "review 第 2 輪" }],
  vaultServices: [{ title: "公司 VPN", username: "yuting" }],
  includeAccounts: false,
  logFiles: [{ name: "app.log", path: "D:\\p\\app.log" }],
});
assert(ho.includes("交接包"));
assert(ho.includes("簡報_v3.pptx"));
assert(ho.includes("待確認事項"));
assert(ho.includes("權限申請"));
assert(ho.includes("公司 VPN"));
assert(!ho.includes("yuting")); // account hidden by default
assert(ho.includes("app.log"));
const hoAcct = handoverMarkdown({ name: "P",
  vaultServices: [{ title: "VPN", username: "yuting" }],
  includeAccounts: true });
assert(hoAcct.includes("yuting"));


// ---- v0.5 情境教練 ----
assert(TIP_CATALOG.length >= 20, "at least 20 tips");
assert(FEATURE_CATALOG.length >= 20, "feature catalog");
const CNOW = Date.now();
const freshCoach = () => {
  const c = defaultCoach();
  c.firstUseAt = CNOW;
  return c;
};
// trigger: manual warehouse moves -> triage tip, with why text
{
  const c = freshCoach();
  c.events.manualWarehouse = [CNOW - 1000, CNOW - 2000, CNOW - 3000];
  const r = tipShouldFire("triageManual", c, { sessionTipsShown: 0 }, CNOW);
  assert.equal(r.fire, true);
  assert(r.why.includes("因為你"), "why explains trigger");
  assert(tipWhyText("triageManual", c, {}, CNOW).includes("手動搬"));
  // below threshold does not fire
  const c2 = freshCoach();
  c2.events.manualWarehouse = [CNOW - 1000];
  assert.equal(tipShouldFire("triageManual", c2, {}, CNOW).fire, false);
  // old events outside window do not fire
  const c3 = freshCoach();
  c3.events.manualWarehouse = [CNOW - 8 * 86400000, CNOW - 9 * 86400000,
    CNOW - 10 * 86400000];
  assert.equal(tipShouldFire("triageManual", c3, {}, CNOW).fire, false);
}
// mastery: feature used >=3 times suppresses its tip forever
{
  const c = freshCoach();
  c.events.manualWarehouse = [CNOW, CNOW, CNOW];
  c.featureUse.triage = 3;
  const r = tipShouldFire("triageManual", c, {}, CNOW);
  assert.equal(r.fire, false);
  assert.equal(r.reason, "mastered");
  assert.equal(coachMasteryLevel(c, "triage"), "mastered");
  c.featureUse.triage = 1;
  assert.equal(coachMasteryLevel(c, "triage"), "used");
  assert.equal(coachMasteryLevel(c, "vault"), "unused");
}
// session cap + intensity
{
  const c = freshCoach();
  c.events.copyPath = [CNOW, CNOW, CNOW];
  assert.equal(tipShouldFire("copyPathTerminal", c,
    { sessionTipsShown: 1 }, CNOW).reason, "session-cap");
  c.intensity = "coach";
  assert.equal(tipShouldFire("copyPathTerminal", c,
    { sessionTipsShown: 2 }, CNOW).fire, true);
  assert.equal(tipShouldFire("copyPathTerminal", c,
    { sessionTipsShown: 3 }, CNOW).fire, false);
  c.intensity = "quiet";
  assert.equal(tipShouldFire("copyPathTerminal", c,
    { sessionTipsShown: 0 }, CNOW).reason, "quiet");
  c.intensity = "off";
  assert.equal(tipShouldFire("copyPathTerminal", c,
    { sessionTipsShown: 0 }, CNOW).reason, "off");
}
// opt-out / snooze / dismiss cooldown (3 days)
{
  const c = freshCoach();
  c.events.copyPath = [CNOW, CNOW, CNOW];
  c.tipState.copyPathTerminal = { optOut: true };
  assert.equal(tipShouldFire("copyPathTerminal", c, {}, CNOW).reason,
    "opt-out");
  c.tipState.copyPathTerminal = { snoozeUntil: CNOW + 3600000 };
  assert.equal(tipShouldFire("copyPathTerminal", c, {}, CNOW).reason,
    "snoozed");
  c.tipState.copyPathTerminal = { dismissedAt: CNOW - 86400000 };
  assert.equal(tipShouldFire("copyPathTerminal", c, {}, CNOW).reason,
    "cooldown");
  c.tipState.copyPathTerminal = { dismissedAt: CNOW - 4 * 86400000 };
  assert.equal(tipShouldFire("copyPathTerminal", c, {}, CNOW).fire, true);
}
// context triggers
{
  const c = freshCoach();
  assert.equal(tipShouldFire("plaintextCredential", c,
    { plaintextCredential: 2 }, CNOW).fire, true);
  assert.equal(tipShouldFire("manyTabsNoGroups", c,
    { tabCount: 9, groupCount: 0 }, CNOW).fire, true);
  assert.equal(tipShouldFire("manyTabsNoGroups", c,
    { tabCount: 9, groupCount: 1 }, CNOW).fire, false);
  assert.equal(tipShouldFire("dualPaneSwitch", c,
    { tabSwitchPairs: 6, splitOn: false }, CNOW).fire, true);
  assert.equal(tipShouldFire("desktopHealth", c,
    { desktopCount: 30, desktopOldestDays: 5 }, CNOW).fire, true);
  c.flags.healthLastAt = CNOW - 86400000;
  assert.equal(tipShouldFire("desktopHealth", c,
    { desktopCount: 30 }, CNOW).fire, false);
  assert.equal(tipShouldFire("shutdownEvening", c,
    { hour: 19, sessionMs: 3 * 3600000 }, CNOW).fire, true);
  assert.equal(tipShouldFire("shutdownEvening", c,
    { hour: 10, sessionMs: 3 * 3600000 }, CNOW).fire, false);
  assert.equal(tipShouldFire("ctxAbandonHelp", c,
    { ctxAbandonSession: 3 }, CNOW).fire, true);
  assert.equal(tipShouldFire("interruptPattern", c,
    { workspaceSwitchesRecent: 3, newDesktopFolder: true }, CNOW).fire,
    true);
  assert.equal(tipShouldFire("logLens", c,
    { logPreviewCount: 1, logSize: 2 * 1048576 }, CNOW).fire, true);
}
// frequent folder / file days via hashed keys
{
  const c = freshCoach();
  const fk = coachHashKey("D:\\專案\\甲");
  assert(!fk.includes("專案"), "hash key hides path");
  c.folderVisits[fk] = { count: 5, lastAt: CNOW, type: "other" };
  assert.equal(tipShouldFire("frequentFolder", c,
    { folderKey: fk, folderName: "甲", hasBookmarkOrQuick: false },
    CNOW).fire, true);
  assert.equal(tipShouldFire("frequentFolder", c,
    { folderKey: fk, hasBookmarkOrQuick: true }, CNOW).fire, false);
  c.fileOpenDays[fk] = { days: ["1", "2", "3", "4", "5"], count: 9 };
  assert.equal(tipShouldFire("frequentFileNotes", c,
    { fileKey: fk }, CNOW).fire, true);
}
// backup / vault health time-based triggers
{
  const c = freshCoach();
  c.firstUseAt = CNOW - 15 * 86400000;
  assert.equal(tipShouldFire("backupNever", c, {}, CNOW).fire, true);
  c.flags.lastExportAt = CNOW - 86400000;
  assert.equal(tipShouldFire("backupNever", c, {}, CNOW).fire, false);
  c.flags.vaultSetupAt = CNOW - 31 * 86400000;
  assert.equal(tipShouldFire("vaultHealthCheck", c, {}, CNOW).fire, true);
  c.featureUse.vaultHealth = 1;
  assert.equal(tipShouldFire("vaultHealthCheck", c, {}, CNOW).fire, false);
}
// pick highest priority
{
  const c = freshCoach();
  c.events.copyPath = [CNOW, CNOW, CNOW];
  const pick = coachPickTip(c, { plaintextCredential: 1 }, CNOW);
  assert.equal(pick.tip.id, "plaintextCredential");
  assert(pick.why.includes("明文憑證"));
}
// intent matcher: Chinese intent phrases
{
  const top = (q) => matchIntent(q, 5).map((r) => r.feature.id);
  assert(top("把檔案搬到D槽").includes("triage") ||
    top("把檔案搬到D槽").includes("warehouse"));
  assert.equal(top("密碼放哪")[0], "vault");
  assert(top("簡報新版本").includes("versionRelay"));
  assert(top("老闆插單").includes("interrupt"));
  assert(top("備份換電腦").includes("datacenter"));
  assert(top("powershell").includes("terminal"));
  assert.deepEqual(matchIntent("", 5), []);
  assert.deepEqual(matchIntent("zzzzqqqq", 5), []);
}
// next suggested feature with reason
{
  const c = freshCoach();
  const n1 = nextSuggestedFeature(c, { plaintextCredential: 1 }, CNOW);
  assert.equal(n1.feature.id, "vault");
  assert(n1.reason.length > 0);
  c.events.manualWarehouse = [CNOW, CNOW];
  const n2 = nextSuggestedFeature(c, {}, CNOW);
  assert.equal(n2.feature.id, "triage");
}
// error help catalog
{
  for (const kind of ["pasteConflict", "importParse", "vaultLocked",
    "renameInvalid", "terminalMissing", "warehouseUnset"]) {
    const h = errorHelpFor(kind);
    assert(h.title && h.steps.length >= 2, kind);
  }
  assert.equal(errorHelpFor("vaultLocked").actionId, "vault");
  assert.equal(errorHelpFor("warehouseUnset").actionId, "warehouse");
}
// screen guides: 3 steps each
for (const s of ["triage", "vault", "datacenter", "interrupt"])
  assert.equal(SCREEN_GUIDES[s].steps.length, 3, s);
// normalize + prune caps
{
  const c = normalizeCoach({ intensity: "bogus", featureUse: [] });
  assert.equal(c.intensity, "normal");
  assert.deepEqual(c.featureUse, {});
  const big = freshCoach();
  for (let i = 0; i < 300; i++)
    big.folderVisits["h" + i] = { count: 1, lastAt: CNOW + i };
  big.events.copyPath = Array.from({ length: 200 }, () => CNOW);
  pruneCoachStats(big, CNOW);
  assert(Object.keys(big.folderVisits).length <= 200);
  assert(big.events.copyPath.length <= 100);
}
// coach stats export: in full, never in share
{
  const st = { coach: Object.assign(freshCoach(),
    { featureUse: { triage: 5 } }) };
  const full = buildSectionsFromState(st, { profile: "full" });
  assert(full.coachStats, "full backup includes coach stats");
  assert.equal(sectionItemCount("coachStats", full.coachStats), 1);
  const share = buildSectionsFromState(st, { profile: "share" });
  assert(!share.coachStats, "share export excludes coach stats");
  assert(profileSections("share").includes("coachStats") === false);
}

console.log("js_logic.test.mjs: all assertions passed");
