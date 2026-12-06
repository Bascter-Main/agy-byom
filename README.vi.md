<p align="right">
  <a href="README.md">English</a> · <strong>Tiếng Việt</strong>
</p>

# agy-byom

[![CI](https://github.com/minhdevtry/agy-byom/actions/workflows/ci.yml/badge.svg)](https://github.com/minhdevtry/agy-byom/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/minhdevtry/agy-byom?sort=semver)](https://github.com/minhdevtry/agy-byom/releases/latest)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Stars](https://img.shields.io/github/stars/minhdevtry/agy-byom?style=social)](https://github.com/minhdevtry/agy-byom/stargazers)

Gateway cục bộ và sidecar plugin Antigravity của [minhdevtry](https://github.com/minhdevtry), cho phép bạn chạy API key riêng, LLM cục bộ (Ollama, LM Studio, vLLM, llama.cpp) và tài khoản ChatGPT Subscription (Free, Plus hoặc Pro) ngay trong Google Antigravity App 2.0, IDE và CLI chính thức.

Model tùy chỉnh của bạn xuất hiện ngay cạnh model Gemini và Claude gốc trong danh sách chọn model, trong cả cài đặt Orchestrator và Executor, và bên trong `/swarm`. Không có gì trong binary Antigravity bị patch, và mọi thứ vẫn nằm trên `127.0.0.1:24180`.

<p align="center">
  <img src="docs/images/byom-studio-usage.jpg" alt="Danh sách model Antigravity với các mức thinking của GPT-6-Luna ở bên trái; tab Usage của BYOM Studio hiển thị Minimax, Qwen và 2 tài khoản ChatGPT OAuth kèm thanh quota trực tiếp ở bên phải" width="840" />
  <br />
  <em>Danh sách model với các mức thinking của BYOM (trái) và tab Usage của BYOM Studio kèm quota trực tiếp từng tài khoản ChatGPT (phải).</em>
</p>

## An toàn tài khoản và Điều khoản Antigravity

Nhiều người hỏi về rủi ro tài khoản trước khi cài bất cứ thứ gì kết nối tới Antigravity, nên đây là vị trí của `agy-byom` so với Điều khoản bổ sung chính thức của Google Antigravity ([antigravity.google/terms](https://antigravity.google/terms/)).

Mục 6 trong điều khoản đó nói về Acceptable Use, Abuse và Third-Party Wrappers. Mục này cấm các công cụ bên ngoài trích xuất hoặc mượn OAuth token/quota Antigravity từ bên ngoài client chính thức. Google cũng nêu rõ rằng việc xử lý vi phạm theo điều khoản của Antigravity chỉ giới hạn ở quyền truy cập Antigravity / Gemini CLI / Code Assist, không đụng tới tài khoản Google rộng hơn của bạn (Gmail, Drive, Photos, v.v.).

`agy-byom` hoạt động theo chiều ngược lại:

- Bạn vẫn làm việc bên trong Google Antigravity App 2.0, IDE hoặc CLI chính thức. `Antigravity.app`, `app.asar` và `language_server` không bao giờ bị sửa, nên các bản cập nhật chính thức vẫn hoạt động bình thường.
- `agy-byom` không bao giờ đọc, lưu hay xuất OAuth token Google của bạn. Request Gemini và Claude gốc đi thẳng qua với phiên Antigravity thông thường của bạn.
- Thay vì lấy quota Google ra ngoài, `agy-byom` đưa model bên ngoài của chính bạn vào (API key riêng, GPU cục bộ, hoặc tài khoản ChatGPT của bạn), nên còn giảm tải cho quota Google của bạn.
- Toàn bộ lưu lượng giữa Antigravity và `agy-byom` đều nằm trên loopback (`127.0.0.1:24180`). Credential nằm trong file cục bộ quyền `0600`, nội dung prompt không bao giờ được ghi log ra đĩa, và `agy-byom uninstall` gỡ bỏ mọi thiết lập mà nó đã thêm (bản sao lưu `.agy-byom.bak` một lần được giữ lại cạnh mỗi file bị sửa).

## Tính năng được hỗ trợ

- Dịch định dạng dữ liệu Gemini của Antigravity sang Anthropic Messages (`/v1/messages` với các điểm ngắt prompt cache trượt và adaptive thinking), OpenAI Chat Completions (`/v1/chat/completions`) và OpenAI Responses API (`/v1/responses`).
- Quản lý pool nhiều tài khoản ChatGPT Subscription qua Codex OAuth (hoạt động với Free, Plus và Pro) hoặc nhập từ `~/.codex/auth.json`. Hỗ trợ xoay vòng Fill-First và Round-Robin với sticky window để giữ prompt cache nóng, tự động cooldown khi gặp HTTP 429, và thanh quota trực tiếp từng tài khoản kèm đếm ngược thời gian reset.
- Đưa model BYOM vào cả hai slot Orchestrator và Executor (pha trộn tự do với Gemini hoặc Claude gốc) và bên trong `/swarm`. Dữ liệu replay của provider nằm trong `ReplayCache` phía server có giới hạn thay vì trường `thoughtSignature` của Gemini, tránh lỗi HTTP 400 `INVALID_THOUGHT_SIGNATURE` khi đổi model.
- Có sẵn sidecar BYOM Studio gồm 5 tab (`Models`, `Usage`, `Connect`, `More`, `Advanced`), lấy style từ chính theme token của Antigravity (sáng và tối). Chuyển model trong `Models` lưu và áp dụng ngay lập tức, còn `Usage` hiển thị số request theo từng provider, tỉ lệ trúng cache, độ trễ, token và quota trực tiếp của các tài khoản ChatGPT.
- Tự phát hiện các server Ollama, LM Studio, vLLM và llama.cpp đang chạy cục bộ, kiểm tra khả năng gọi tool thật (`Test tools` hoặc `agy-byom test-tools --json`), và cung cấp MCP telemetry chỉ đọc (`byom_status`, `byom_stats`, `byom_routes`).
- Báo cho bạn khi có bản phát hành mới hơn — trong BYOM Studio, qua `byom_status`, và trên dòng lệnh — để bạn cập nhật trước khi săn lỗi đã được sửa ở phía upstream.

## Hình ảnh thực tế

### Usage theo provider và quota trực tiếp của từng tài khoản ChatGPT (tab `Usage`)

Bấm vào bất kỳ provider nào (Minimax, Qwen, ChatGPT Subscription) để xem số request, tỉ lệ trúng prompt cache, độ trễ, token và quota còn lại trực tiếp của từng tài khoản ChatGPT kèm đếm ngược thời gian reset.

<p align="center">
  <img src="docs/images/byom-studio-usage-gpt.png" alt="Tab Usage của BYOM Studio mở rộng mục ChatGPT Subscription hiển thị 2 tài khoản ChatGPT đã kết nối với thanh quota còn lại 100% và 42% cùng bộ đếm thời gian reset" width="560" />
</p>

### BYOM Studio (tab `Models`)

Theme gốc của Antigravity, công tắc bật/tắt tức thì, ô tìm kiếm, probe nhanh và gom nhóm theo provider mà không thêm nhiều thông tin trạng thái rườm rà.

<p align="center">
  <img src="docs/images/byom-studio-models.png" alt="Tab Models của BYOM Studio hiển thị các model Minimax, Qwen và ChatGPT Subscription kèm công tắc bật/tắt tức thì, nút Test và Configure" width="680" />
</p>

### Model tùy chỉnh trong cả cài đặt Orchestrator và Executor

Chọn bất kỳ model BYOM nào (kèm các mức thinking effort) cho slot Orchestrator hoặc Executor, ngay cạnh model Gemini và Claude gốc.

<p align="center">
  <img src="docs/images/orchestrator-executor.png" alt="Cài đặt Orchestrator của Antigravity chọn GPT-6-Luna High làm Orchestrator và Qwen 4 Max High làm Executor kèm các lựa chọn mức thinking effort" width="760" />
</p>

### Chạy model tùy chỉnh trong Antigravity Swarm

Dùng model BYOM như `byom/gpt-6-luna` bên trong `/swarm` song song với các worker Orchestrator gốc.

<p align="center">
  <img src="docs/images/swarm-byom.png" alt="Panel Swarm của Antigravity hiển thị coordinator byom/gpt-6-luna đang chạy cùng các worker gemini-pro-orchestrator-neon" width="720" />
</p>

## Cài đặt

**Linux / macOS:**

```bash
curl -fsSL https://raw.githubusercontent.com/minhdevtry/agy-byom/main/get.sh | bash
```

**Windows (PowerShell):**

```powershell
irm https://raw.githubusercontent.com/minhdevtry/agy-byom/main/get.ps1 | iex
```

Trình cài đặt tải [binary release mới nhất](https://github.com/minhdevtry/agy-byom/releases/latest), đối chiếu mã băm SHA-256 với `SHA256SUMS.txt` (dừng lại khi lệch trừ khi đặt `AGY_BYOM_SKIP_CHECKSUM=1`), đăng ký dịch vụ nền chạy thuộc user (`systemd --user` trên Linux, `LaunchAgent` trên macOS, Startup launcher trên Windows), cài plugin BYOM Studio và đồng bộ Antigravity App 2.0, IDE cùng CLI.

> **macOS:** `~/.local/bin` không nằm trong `PATH` mặc định. Thêm một lần bằng `echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.zshrc && source ~/.zshrc`. Nếu dịch vụ, shell hook hoặc TLS cục bộ bị lỗi, xem [docs/TROUBLESHOOTING_MACOS.md](docs/TROUBLESHOOTING_MACOS.md).

## Cập nhật & thông báo cập nhật

Chạy lại đúng câu lệnh một dòng ở trên để chuyển sang bản release mới nhất — nó thay binary, làm mới dịch vụ nền và đồng bộ lại Antigravity:

```bash
# macOS / Linux
curl -fsSL https://raw.githubusercontent.com/minhdevtry/agy-byom/main/get.sh | bash

# Windows (PowerShell)
irm https://raw.githubusercontent.com/minhdevtry/agy-byom/main/get.ps1 | iex
```

Để xem đã có bản release mới hơn hay chưa mà không cần cài đặt:

```bash
agy-byom check-update
```

Gateway cũng tự kiểm tra. Khi có bản release mới hơn, BYOM Studio hiển thị một banner có thể đóng ở đầu panel, và MCP tool chỉ đọc `byom_status` mang theo object `update` (`currentVersion`, `latestVersion`, `updateAvailable`, `releaseUrl`) để một agent có thể nhắc bạn. Kết quả kiểm tra được cache và không bao giờ chặn quá trình khởi động hay lưu lượng qua proxy.

| Lối thoát hiểm trừ | Tác dụng |
|---|---|
| `AGY_BYOM_NO_UPDATE_CHECK=1` | Tắt hoàn toàn việc kiểm tra cập nhật nền (đặt trong môi trường của dịch vụ) |
| `agy-byom check-update` | Ép kiểm tra theo yêu cầu và in ra kết quả |
| BYOM Studio → `Advanced` → **Check for updates** | Cùng phép kiểm tra đó, kích hoạt từ giao diện |

## Tự build từ mã nguồn

Cần Go 1.26+.

```bash
git clone https://github.com/minhdevtry/agy-byom.git && cd agy-byom

make sync-plugin        # mirror plugin/ into internal/plugin/dist/ (embedded in the binary)
make check              # gofmt, plugin diff, go vet, JS + shell syntax
make install-local      # build and install to ~/.local/bin/agy-byom
agy-byom install-plugin --source ./plugin   # install the BYOM Studio plugin for your local build
make cross              # cross-compile release binaries + SHA256SUMS.txt into dist/
```

`make install-local` và `make cross` tự chạy `make sync-plugin` giúp bạn. Sau khi nâng cấp binary, hãy chạy lại `agy-byom install` (hoặc `agy-byom sync-antigravity`) để shell hook Antigravity được sinh lại từ code mới.

## Kết nối provider

### Dùng BYOM Studio

1. Mở panel **BYOM Studio** bên trong Antigravity.
2. Vào **Connect** và chọn một trong các nguồn sau:
   - **Add API provider:** chọn preset có sẵn (OpenAI, OpenAI Responses, Anthropic, OpenRouter, DeepSeek, Groq, Together, Fireworks, Google AI Studio, Qwen, Z.ai/GLM, Kimi, Kiro, Ollama, LM Studio), nhập Base URL và API key, rồi bấm **Fetch models** và **Test** / **Test tools**.
   - **Kiro subscription:** chọn preset **Kiro**, rồi bấm **+ Sign in to Kiro** trong thẻ **Kiro Sign-in** (Google, GitHub, AWS Builder ID hoặc IAM Identity Center; trình duyệt quay lại máy này), hoặc dùng lại phiên đăng nhập mà `kiro-cli` (macOS `~/Library/Application Support/kiro-cli/data.sqlite3`, Linux `~/.local/share/kiro-cli/data.sqlite3`) hay Kiro IDE (`~/.aws/sso/cache/kiro-auth-token.json`) đang lưu, hoặc dán API key `ksk_…` vào ô **API key**. Sau đó bấm **Fetch models**. Khi đã đăng nhập, thẻ hiển thị email tài khoản, gói và mức dùng credit trực tiếp (`163.47 / 1,000 credits · 16.3% used`) cùng thời điểm reset tiếp theo và nút **Refresh credits**; quota này cũng hiện trong tab **Usage** dưới provider Kiro.
   - **Detect local:** quét localhost tìm các server Ollama, LM Studio, vLLM hoặc llama.cpp đang chạy.
   - **ChatGPT Sign-in:** bấm **+ Add account** (hoặc **Import `~/.codex`**) rồi bấm **Fetch & add models**. Có thể thêm nhiều tài khoản nếu muốn xoay vòng tự động.
3. Bấm **Save & Apply**. Chỉ khởi động lại Antigravity khi panel báo rằng thiết lập trên đĩa đã thay đổi.
4. Dùng **Models** để bật/tắt hằng ngày và **Usage** để xem số liệu theo provider cùng quota trực tiếp của các tài khoản ChatGPT.

Thích dùng tab trình duyệt? Cùng trang BYOM Studio được phục vụ tại `http://127.0.0.1:24180/studio` (chỉ loopback).

### Dùng CLI (hỗ trợ `--json`)

```bash
# Detect local Ollama / LM Studio / vLLM and sync to Antigravity
agy-byom detect-local --add --sync --json

# Add an API provider without putting secrets in shell history
agy-byom add-provider --preset openrouter --api-key-env OPENROUTER_API_KEY \
  --model anthropic/claude-sonnet-4.5 --sync --json

# Check tool-calling compatibility
agy-byom test-tools --provider openrouter --model anthropic/claude-sonnet-4.5 --json

# Sign in with a ChatGPT account (Codex OAuth)
agy-byom chatgpt login
agy-byom chatgpt models --add --sync

# Verify gateway health, sync status, and live provider probes
agy-byom doctor --json
```

Các giá trị `--preset` được hỗ trợ: `anthropic`, `openai`, `openai-responses`, `openrouter`, `deepseek`, `groq`, `together`, `fireworks`, `gemini`, `qwen`, `zai`, `kimi`, `kiro`, `ollama`, `lmstudio`, `chatgpt`.

## Các lệnh CLI

| Lệnh | Chức năng |
|---|---|
| `agy-byom serve` | Chạy gateway loopback cục bộ (`127.0.0.1:24180`) |
| `agy-byom add-provider [flags]` | Thêm hoặc cập nhật provider và model không cần tương tác |
| `agy-byom detect-local [--add] [--sync]` | Quét localhost tìm Ollama, LM Studio, vLLM và llama.cpp |
| `agy-byom test-tools --provider <id>` | Kiểm tra function calling theo đúng định dạng tool của Antigravity |
| `agy-byom chatgpt <login\|status\|models\|use\|logout>` | Quản lý tài khoản ChatGPT OAuth, xoay vòng pool và model |
| `agy-byom agy [--model ...]` | Chạy một phiên `agy` CLI tách biệt, định tuyến qua `agy-byom` |
| `agy-byom sync-antigravity [--remove] [--unlock-orchestrator]` | Áp dụng hoặc gỡ tích hợp trên App 2.0, IDE và CLI; tùy chọn mở khóa chế độ Orchestrator |
| `agy-byom status` / `doctor [--json]` | Xem trạng thái chạy, trạng thái đồng bộ và kết quả probe từ upstream |
| `agy-byom install` / `uninstall [--purge]` | Cài hoặc gỡ dịch vụ nền cùng các tích hợp |
| `agy-byom install-plugin` | Cài hoặc cập nhật plugin BYOM Studio cho Antigravity |
| `agy-byom check-update` | Kiểm tra GitHub Releases xem có phiên bản mới hơn không |
| `agy-byom mcp` | Chạy MCP server stdio chỉ đọc (`byom_status`, `byom_stats`, `byom_routes`) |

## Tùy chọn dùng BYOM làm Orchestrator

Một số tier tài khoản Antigravity không có entry model Orchestrator gốc. Tùy chọn này thêm một entry Orchestrator chạy bằng BYOM để các model BYOM đã cấu hình có thể dùng cho workflow Orchestrator và Swarm. **Mặc định tắt**; khi bật, các model BYOM đủ điều kiện được đưa lên đầu danh sách vai trò Orchestrator/Executor. Các model gốc vốn có sẵn trong tài khoản vẫn được chọn thủ công như trước.

Bật bằng một trong các cách:

- **BYOM Studio** → tab *Advanced* → bật **Unlock Orchestrator mode (free tiers)** → *Save & Apply*, rồi khởi động lại Antigravity.
- **CLI**: `agy-byom sync-antigravity --unlock-orchestrator` (dùng `--unlock-orchestrator=false` để tắt; cũng có trên `agy-byom install`).
- **Config**: đặt `antigravity.unlockOrchestrator: true` trong config vault — `~/.config/agy-byom/config.json` trên Linux, `~/Library/Application Support/agy-byom/config.json` trên macOS.

Khi bật:

- Một entry `gemini-pro-orchestrator` (enabled) trỏ tới model BYOM đầu tiên có vai trò orchestrator được thêm vào catalog, nên row **Orchestrator** xuất hiện trong model picker và *Orchestrator Settings* hiện ra.
- Model BYOM đứng đầu các danh sách `orchestrator-model-roles`, nên **Orchestrator Model** và **Executor Model** tự mặc định về model BYOM của bạn — không cần chỉnh tay. Bạn vẫn có thể pin model gốc hoặc model BYOM khác cho từng slot trong *Orchestrator Settings*.
- Request với tên placeholder được route tới model BYOM có vai trò orchestrator.

Khi chọn một model BYOM đủ điều kiện, inference được chuyển tới provider đã cấu hình cho model đó. `agy-byom` không đọc OAuth token Google, và inference BYOM không tiêu thụ quota model của Google.

## Kiến trúc

```mermaid
flowchart LR
    A["Antigravity App 2.0 / IDE / CLI"] -->|"Gemini wire"| B["agy-byom (127.0.0.1:24180)"]
    A -->|"CloudCode / AICode"| C["Catalog + Orchestrator & Executor Roles"]
    B --> D["Guardrails + Smart Router"]
    D --> E["Protocol Translator + ReplayCache\n(Anthropic / OpenAI Chat / Responses)"]
    E -->|"HTTPS + SSRF guard"| F["Your API Keys / Local LLMs / ChatGPT Pool"]
    C -.->|"Direct OAuth passthrough"| G["Native Google / Claude / GPT"]
    B --> H["BYOM Studio (Models · Usage · Connect · More · Advanced) + MCP"]
```

Chi tiết kỹ thuật, cơ chế bảo mật và các bất biến giao thức nằm trong [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) và [docs/CROSS_PLATFORM.md](docs/CROSS_PLATFORM.md).

## Báo lỗi & đóng góp

**Trước khi gửi issue:** hãy cập nhật trước. Bản release mới hơn thường đã sửa sẵn triệu chứng đó.

```bash
agy-byom --version
agy-byom doctor --json      # masks every API key and token
agy-byom check-update
```

Thu thập hệ điều hành và kiến trúc, kết quả `agy-byom --version`, bạn đang dùng Antigravity Desktop App hay IDE, nguồn cài đặt (`build.origin`: `release` hay `source`, từ `doctor --json`), kết quả `doctor --json`, lỗi chính xác (payload **Copy debug info** trong BYOM Studio là lựa chọn tốt nhất), và các bước tái hiện lỗi. Hãy loại bỏ API key, OAuth token, cookie, địa chỉ email cá nhân và hostname nội bộ trước khi chia sẻ.

Sau đó gửi issue:

- **Với `gh` CLI** — soạn tiêu đề và nội dung, xác nhận với người dùng trước, rồi chạy:
  ```bash
  gh issue create --repo minhdevtry/agy-byom --title "<title>" --body "<body>"
  ```
- **Không có `gh`** — dùng [mẫu báo lỗi](https://github.com/minhdevtry/agy-byom/issues/new?template=bug_report.md).
- **Không có GitHub / không có git (gửi qua email)** — gửi tới **`minhdevtry+bug@gmail.com`** với `agy-byom` trong tiêu đề (ví dụ `[agy-byom][bug] <tóm tắt> (v<phiên bản>, <os>/<arch>)`) và dòng `Repository: minhdevtry/agy-byom` ở đầu nội dung.

Không cần thiết lập môi trường lập trình: agent `agy-byom` của Antigravity có thể tự kiểm tra hệ điều hành, phiên bản và nguồn cài đặt (`release` hay `source`), hỏi thêm chi tiết cần thiết, loại bỏ thông tin bí mật, rồi soạn sẵn một `gh` issue hoặc email gửi tới `minhdevtry+bug@gmail.com` để bạn duyệt trước khi gửi.

**Pull request:**

1. Fork repo và tạo nhánh mới từ `main`.
2. Chạy `make sync-plugin && make check && go test -race -count=1 ./...` trước khi mở pull request. `make check` bao gồm `gofmt`, đối chiếu mirror `plugin/` ↔ `internal/plugin/dist/`, `go vet` và cú pháp JS/shell.
3. Giữ mỗi pull request gọn gàng và kèm test cho các thay đổi về giao thức, xác thực hoặc đồng bộ.

Chào đón mọi preset provider, sửa lỗi giao thức, công cụ chẩn đoán và cải thiện giao diện.

## Người đóng góp

Cảm ơn tất cả những người đã đóng góp code, chẩn đoán kỹ thuật và báo lỗi:

- [MinhBienK2](https://github.com/MinhBienK2) — hỗ trợ Orchestrator/Executor tùy chọn ([PR #1](https://github.com/minhdevtry/agy-byom/pull/1))
- [Talya1412](https://github.com/Talya1412) — tùy chọn cấu hình `antigravity.extraOrchestrators` ([PR #3](https://github.com/minhdevtry/agy-byom/pull/3))
- [monkira99](https://github.com/monkira99) — provider Kiro subscription, đăng nhập, credit và `/studio` trên trình duyệt ([PR #6](https://github.com/minhdevtry/agy-byom/pull/6))
- [HuyVibeCode](https://github.com/HuyVibeCode) — chẩn đoán lỗi kẹt catalog upstream trên CloudCode ([Issue #4](https://github.com/minhdevtry/agy-byom/issues/4))
- [DoNguyenHoangNhan](https://github.com/DoNguyenHoangNhan) — định tuyến model Gemini gốc, preset Google AI Studio và chẩn đoán model picker ([Issue #5](https://github.com/minhdevtry/agy-byom/issues/5))
- [Svarkovsky](https://github.com/Svarkovsky) — chẩn đoán TLS gRPC `voice-rap` và ma trận kiểm thử ([Issue #7](https://github.com/minhdevtry/agy-byom/issues/7))

## Phân phối, tác giả và giấy phép

- **Tác giả & duy trì:** [minhdevtry](https://github.com/minhdevtry) (`https://github.com/minhdevtry/agy-byom`)
- **Phân phối:** Binary build sẵn cho Linux, macOS và Windows được phát hành trên [GitHub Releases](https://github.com/minhdevtry/agy-byom/releases) kèm `SHA256SUMS.txt`. Bạn được tự do sử dụng, chỉnh sửa, đóng gói và phân phối lại `agy-byom` theo điều khoản của giấy phép MIT (vui lòng giữ lại thông báo bản quyền gốc và file giấy phép).
- **Giấy phép:** [MIT](LICENSE)
