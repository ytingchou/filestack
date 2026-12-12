# 🗂️ 檔棧 FileStack

高效能、美觀、低記憶體的 Windows 11 檔案總管。單一免安裝 exe（約 3.5 MiB），
所有進階功能一開始就全部開放——沒有付費牆、沒有帳號、完全不連網。

設計目標是 Mac 商業檔案管理軟體（ForkLift / Path Finder 那一級）的順手與精緻，
加上 Chrome 式分頁群組、工作區（Workspace）、書籤、快速位置（Quick Location），
讓你用「切換工作脈絡」的方式管理檔案，而不是在一堆視窗裡翻找。

> 姊妹作：[回棧 ReturnStack](https://github.com/ytingchou/returnstack)（思緒切換程式），
> 兩者共用同一套 Go + WebView2 單檔架構與資料保存方式。

## 安裝（免安裝）

1. 取得 `FileStack.exe`（GitHub repo 的 release tag 內，或自行編譯，見下方）。
2. 放到任何你喜歡的位置（例如 `D:\Tools\FileStack\`），直接雙擊執行。
3. 第一次執行 Windows SmartScreen 可能跳出「Windows 已保護您的電腦」，
   按「其他資訊 → 仍要執行」即可（程式未購買數位簽章憑證，這是正常現象）。
4. 資料會存在 exe 旁邊的 `FileStackData\` 資料夾；整個資料夾搬走就是完整搬移。
   若 exe 所在位置不可寫，改存到 `%USERPROFILE%\Documents\FileStackData\`。

需求：Windows 11（內建 WebView2 runtime，Edge 的一部分，不需另外安裝）。

## 功能總覽

### 核心瀏覽
- 本機（所有磁碟，含可用空間）、資料夾／檔案清單與格狀檢視
- 麵包屑位址列（點段落跳轉、`Ctrl+L` 直接編輯路徑，支援 `~` 與 `%USERPROFILE%` 等環境變數）
- 每個分頁獨立的前進／後退歷史、上一層、重新整理
- 排序：名稱／大小／修改日期／類型（遞增遞減，資料夾永遠在前）
- 隱藏檔案開關、目前資料夾即時篩選（`Ctrl+F`）
- 多選（Ctrl／Shift 點擊、`Ctrl+A`）、方向鍵導航、狀態列顯示項目數與選取大小
- 深色護眼主題（預設，與 VSCode 一致）／淺色主題切換

### 檔案操作
- Enter 用預設程式開啟、在 Windows 檔案總管中顯示、重新命名（`F2`，含名稱驗證）
- 新增資料夾／檔案、建立副本、複製路徑到剪貼簿
- 複製／剪下／貼上（`Ctrl+C/X/V`），資料夾遞迴複製、跨磁碟移動
- 同名衝突時可選：略過／自動改名／覆寫
- 刪除一律移到**資源回收筒**（可還原），永遠不會永久刪除

### Chrome 式分頁群組（Tab Groups）
- 分頁：釘選、複製、關閉、關閉其他／右側、拖曳排序、中鍵關閉
- 群組：名稱＋顏色、收合／展開、改名換色、解散（保留分頁）、關閉整個群組
- 拖曳分頁進出群組、右鍵選單完整操作
- **匯出／匯入**群組 JSON（合併或取代）

### 工作區（Workspace）
- 多個命名工作區（名稱／顏色／圖示），各自保存分頁群組、分頁、
  選取狀態、捲動位置、雙窗格與版面
- `Alt+1`～`Alt+9` 瞬間切換，回到上次離開的 exact 狀態
- 新增／改名／複製／刪除／從目前分頁建立新工作區
- **匯出／匯入**單一或全部工作區 JSON
- **工作板**（`Ctrl+Shift+B`）：白板式卡片總覽所有工作區、群組、
  快速位置與書籤，點卡片直接跳轉

### 書籤
- 書籤群組（資料夾式分類）、`Ctrl+D` 加入目前資料夾
- 管理介面：改名、換群組、上下排序、刪除
- **匯出／匯入**書籤 JSON

### 快速位置（Quick Location）
- 自訂常用位置，每個可錄製專屬快捷鍵（預設：家目錄 `Ctrl+Shift+H`、
  文件 `Ctrl+Shift+O`、下載 `Ctrl+Shift+L`）
- `Ctrl+P` / `Ctrl+K` 命令面板式模糊搜尋：快速位置、書籤、最近位置、
  所有工作區的分頁、工作區、磁碟，輸入路徑可直接前往
- 最近位置自動記錄
- **匯出／匯入**快速位置 JSON

### 預覽窗格（預設開啟）
- **Markdown 自動渲染**：標題、粗斜體、程式碼區塊、清單（含勾選框）、
  表格、引言、連結、分隔線
- 文字／程式碼檔預覽、圖片預覽（上限 8 MB）、其他類型顯示檔案資訊
- 文字預覽上限 512 KB，超過會明確標示截斷

### 雙窗格
- `Ctrl+\` 開啟左右雙窗格，各自獨立導航
- 按鈕或 `Ctrl+Shift+C` / `Ctrl+Shift+M` 複製／移動到另一窗格
- `F6` 切換焦點

### 不怕關機的工作狀態回復
- 每次變更約 300ms 後自動保存（原子寫入＋fsync＋`.bak` 備份）
- Windows 自動更新強制重開、突然斷電，下次開啟都回復到
  上次的工作區／群組／分頁／選取／捲動／版面
- 完整備份匯出／匯入（全部設定一個 JSON）

### 系統整合
- 全域熱鍵 `Ctrl+Alt+E` 顯示／隱藏（程式執行中）
- 系統匣圖示與選單、單一執行個體（重複開啟會喚回既有視窗）
- 可選開機自動啟動並縮到系統匣（預設關閉）
- 關閉視窗預設結束程式（狀態已持續保存，不會遺失）；
  可在設定改為「關閉時縮到系統匣」以便熱鍵瞬間喚回

## 匯出／匯入說明

分頁群組、工作區、書籤、快速位置、完整備份都可匯出為 JSON，
檔案存在 `FileStackData\exports\`，同時可直接複製 JSON 文字。

匯入時三種方式任選：貼上 JSON、從 exports 資料夾挑檔案、輸入檔案完整路徑；
並可選**合併**（保留現有）或**取代**（清掉現有同類資料）。完整備份一律取代。

## 資料位置與隱私

- 狀態：`<exe 資料夾>\FileStackData\state.json`（＋ `state.json.bak`）
- 匯出檔：`<exe 資料夾>\FileStackData\exports\`
- WebView2 快取：`<exe 資料夾>\FileStackData\webview2\`
- **完全不連網、無遙測、無帳號**，所有資料只存在這台電腦。
- Markdown 預覽中的外部連結不會直接開啟（點擊會複製連結），相對圖片不載入。

## 全部快捷鍵

程式內按 `Ctrl+/` 或 `?` 可開啟可搜尋的快捷鍵說明頁。

| 快捷鍵 | 功能 |
|---|---|
| Ctrl+Alt+E | 全域熱鍵：顯示／隱藏檔棧（程式執行中） |
| Ctrl+P 或 Ctrl+K | 快速跳轉（書籤／快速位置／分頁／工作區／路徑） |
| Ctrl+Shift+B | 工作板（白板式總覽） |
| Ctrl+/ 或 ? | 全部快捷鍵說明 |
| Ctrl+B | 顯示／隱藏側邊欄 |
| Ctrl+Shift+P | 顯示／隱藏預覽窗格 |
| Ctrl+H | 顯示／隱藏隱藏檔案 |
| Esc | 關閉對話框／選單／工作板 |
| Alt+1 … Alt+9 | 切換到第 1–9 個工作區 |
| Ctrl+T | 新增分頁 |
| Ctrl+W | 關閉目前分頁 |
| Ctrl+Shift+T | 復原剛關閉的分頁 |
| Ctrl+Tab / Ctrl+Shift+Tab | 下一個／上一個分頁 |
| Ctrl+1 … Ctrl+9 | 切換到第 1–9 個分頁 |
| Alt+← / Alt+→ | 上一頁／下一頁 |
| Backspace 或 Alt+↑ | 上一層資料夾 |
| Ctrl+L | 編輯路徑（位址列） |
| F5 或 Ctrl+R | 重新整理 |
| Ctrl+F | 篩選目前資料夾 |
| Enter | 開啟選取的資料夾／檔案 |
| 方向鍵 | 移動選取（Shift+方向鍵延伸選取） |
| Home / End | 跳到第一個／最後一個項目 |
| Ctrl+A | 全選 |
| Ctrl+C / Ctrl+X / Ctrl+V | 複製／剪下／貼上檔案 |
| Ctrl+Shift+D | 建立副本 |
| F2 | 重新命名 |
| Delete | 移到資源回收筒（不是永久刪除） |
| Ctrl+Shift+N | 新增資料夾 |
| Ctrl+Shift+K | 複製選取項目路徑到剪貼簿 |
| Ctrl+\ | 開啟／關閉雙窗格 |
| F6 | 切換左右窗格焦點 |
| Ctrl+Shift+C | 複製選取項目到另一窗格 |
| Ctrl+Shift+M | 移動選取項目到另一窗格 |
| Ctrl+D | 把目前資料夾加入書籤 |
| 自訂（預設 Ctrl+Shift+H/O/L） | 快速位置專屬快捷鍵，可在快速位置管理中錄製 |

## 已知限制（誠實說明）

- **尚未在真實 Windows 11 實機驗證**：v0.1 在 Linux 上交叉編譯，
  邏輯層有自動化測試，但 WebView2 載入、系統匣、熱鍵、資源回收筒等
  Windows 行為需首次在實機開啟確認。
- 介面由 WebView2 渲染：exe 本體很小（約 3.5 MiB）、啟動快，
  但 WebView2 runtime 本身會占用一些記憶體（通常數十 MB 等級，
  與 Edge 分頁同級），這是此架構的取捨。
- 匯入檔案需用貼上 JSON／exports 資料夾／輸入路徑三種方式，
  尚無原生檔案選擇對話框。
- 檔案圖示使用 emoji 類型圖示，不是 Windows 系統圖示／縮圖；
  圖片預覽點選檔案後會在預覽窗格顯示。
- 複製／移動為同步操作，超大檔案複製時介面會短暫等待（無進度條）。
- 剪貼簿只支援檔棧內部的檔案複製／剪下與路徑文字複製，
  尚不與 Windows 檔案總管互通檔案剪貼簿（CF_HDROP）。

## 開發與編譯

架構：Go（`CGO_ENABLED=0`）＋ go-webview2，單一嵌入 HTML 介面，
無前端框架、無外部請求。Windows 整合（系統匣、熱鍵、資源回收筒、
ShellExecute、剪貼簿、磁碟列舉）以 Win32 syscall 直接呼叫。

```bash
# 交叉編譯（Linux/macOS -> Windows x86-64）
./build.sh

# 測試（純邏輯，Linux 可跑）
go test ./...
node tests/js_logic.test.mjs
```

圖示：`icon.png` / `icon.ico`，以 `rsrc -ico icon.ico -o rsrc_windows_amd64.syso`
產生資源檔後一併編入 exe。

### 發布流程（GitHub Actions）

`.github/workflows/build-release.yml`：在 Actions 手動 Run workflow 輸入版本號
（例如 `v0.1.0`），會在 Windows runner 編譯，並建立 orphan tag，
tag 內只有 `FileStack.exe`、`README.md`、`SHA256SUMS.txt`，
公司端 sync 該 tag 即可取得新版。之後發版重複此步驟換版本號即可。

## 授權

個人專案，自由使用。
