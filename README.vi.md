<p align="right">
  <a href="README.md">English</a> · <strong>Tiếng Việt</strong>
</p>

# agy-byom — Mang Model, API Key, Local LLM & ChatGPT vào Google Antigravity

[![CI](https://github.com/minhdevtry/agy-byom/actions/workflows/ci.yml/badge.svg)](https://github.com/minhdevtry/agy-byom/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/minhdevtry/agy-byom?sort=semver)](https://github.com/minhdevtry/agy-byom/releases/latest)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Stars](https://img.shields.io/github/stars/minhdevtry/agy-byom?style=social)](https://github.com/minhdevtry/agy-byom/stargazers)

**Dùng chính API key của bạn, Local LLM (Ollama / LM Studio / vLLM), hoặc tài khoản ChatGPT (Free / Plus / Pro) ngay bên trong Google Antigravity chính chủ (App 2.0, IDE và CLI)** — chạy song song cùng Gemini, Claude và GPT gốc ở cả **Model Picker**, **Orchestrator (Điều phối)** và **Executor (Thực thi)**.

Không patch file binary. Không qua máy chủ trung gian. Mọi thứ chạy cục bộ tại `127.0.0.1` kèm giao diện **BYOM Studio** đồng bộ trực tiếp theo theme Antigravity.

<p align="center">
  <img src="docs/images/byom-studio.png" alt="BYOM Studio ngay bên trong Google Antigravity" width="720" />
</p>

> **Không Patch Binary** · **An Toàn & Minh Bạch** · **Anthropic + OpenAI + Responses API** · **Pool Nhiều Acc ChatGPT + Xem Quota Live** · **Linux / macOS / Windows**

---

## Dùng có an toàn không? (Điều khoản Antigravity — Mục 6)

> **Trả lời ngắn gọn: Rất an toàn.** `agy-byom` được thiết kế ngay từ đầu để đứng đúng phía an toàn theo **Điều khoản bổ sung chính thức của Google Antigravity** ([antigravity.google/terms](https://antigravity.google/terms/)).

**Mục 6 (Acceptable Use / Abuse & Third-Party Wrappers)** trong điều khoản chính thức quy định rõ ranh giới với các công cụ bên thứ ba lợi dụng hoặc trích xuất OAuth/quyền truy cập của Antigravity để dùng ở client ngoài. Đặc biệt, điều khoản cũng xác nhận rõ: nếu có vi phạm dịch vụ Antigravity thì chế tài **tách biệt riêng cho Antigravity / Gemini CLI / Code Assist và không ảnh hưởng tới tài khoản Google chung của bạn (Gmail, Drive, Photos, v.v.)**.

Quan trọng hơn, `agy-byom` đi theo **chiều hoàn toàn ngược lại** với các wrapper rủi ro:

| Wrapper bên thứ ba rủi ro làm gì | `agy-byom` làm gì |
|---|---|
| Trích xuất hoặc mượn token OAuth Google để gọi từ tool ngoài | **Không bao giờ đọc, lưu hay xuất OAuth Google.** Bạn luôn dùng 100% ngay trong Antigravity App 2.0 / IDE / CLI chính chủ |
| Khai thác/lạm dụng quota miễn phí của Google Antigravity | **Đưa tài nguyên *của chính bạn* vào trong Antigravity** (API key riêng, GPU local, hoặc acc ChatGPT riêng) — thực tế còn giúp giảm tải quota Google |
| Sửa/patch file `Antigravity.app`, `app.asar`, `language_server` | **0% patch binary.** Bản cài Antigravity chính chủ giữ nguyên vẹn, tự cập nhật bình thường không lo hỏng |
| Đẩy prompt qua server đám mây của bên thứ ba | **100% chạy nội bộ (`127.0.0.1:24180`).** Mã nguồn mở 1 file binary Go duy nhất, file key khóa quyền `0600`, không lưu nội dung prompt |
| Cài vào rồi khó gỡ sạch | **Gỡ sạch bằng 1 lệnh** (`agy-byom uninstall`) + tự tạo bản sao lưu `.agy-byom.bak` trước khi sửa settings |

---

## Những điểm đáng tiền nhất của agy-byom

- **Kết hợp Orchestrator + Executor cực mượt:** Để model gốc mạnh nhất làm **Orchestrator** (ví dụ **Gemini 4 Neon** lên kế hoạch & review), còn **Executor** giao cho model BYOM nhanh/unlimited của bạn (**GPT-6-Luna**, **Qwen 4 Max**, **MiniMax**, **DeepSeek**, **Ollama**...) — đã xử lý triệt để lỗi `INVALID_THOUGHT_SIGNATURE` khi chuyển qua lại giữa model gốc và BYOM nhờ `ReplayCache` phía server.
- **Pool Nhiều Tài Khoản ChatGPT + Xem Quota Trực Tiếp:** Đăng nhập 1 hoặc nhiều tài khoản ChatGPT (**Free, Plus, Pro** qua Codex OAuth, hoặc nhập sẵn từ `~/.codex/auth.json`). Hỗ trợ chia tải **Fill-First** hoặc **Round-Robin** (có sticky window để giữ prompt cache), tự động đổi acc khi gặp 429, và **hiển thị thanh % quota còn lại + thời gian reset của từng tài khoản** ngay trong BYOM Studio.
- **Tab Usage Riêng Theo Từng Provider & Từng Acc GPT:** Xem gọn từng provider (**MiniMax**, **Qwen**, **ChatGPT**, **OpenRouter**, **Ollama**...), bấm vào để mở rộng xem đầy đủ số request, tỉ lệ trúng prompt cache, latency/TTFT, lượng token theo từng model và quota live của từng tài khoản ChatGPT.
- **Giao Diện BYOM Studio Mượt Như Plugin Gốc Antigravity:** Chỉ 4 tab gọn gàng (**Models · Usage · Connect · More**), tự động ăn theo theme Sáng/Tối của Antigravity. Bật/tắt model ở tab **Models** là áp dụng ngay lập tức; thao tác cơ bản đặt ra ngoài cho người không chuyên, tùy chọn kỹ thuật giấu gọn trong mục mở rộng.
- **Hỗ Trợ Đủ Giao Thức & Quét Local LLM 1 Chạm:** Nói chuẩn **Anthropic Messages** (`/v1/messages` kèm prompt cache trượt & adaptive thinking), **OpenAI Chat Completions** (`/v1/chat/completions`), **OpenAI Responses API** (`/v1/responses` kèm replay reasoning mã hóa), cộng nút **Detect local** tự nhận **Ollama**, **LM Studio**, **vLLM**, **llama.cpp**.
- **Test Tool-Calling Tích Hợp & CLI Cho Agent:** Bấm **Test tools** (hoặc `agy-byom test-tools --json`) để kiểm tra model có gọi tool ổn định với Antigravity hay không trước khi dùng thật, kèm bộ MCP tool chỉ đọc (`byom_status`, `byom_stats`, `byom_routes`).

---

## Cài Đặt Nhanh (1 Dòng Lệnh)

**Linux / macOS:**

```bash
curl -fsSL https://raw.githubusercontent.com/minhdevtry/agy-byom/main/get.sh | bash
```

**Windows (PowerShell):**

```powershell
irm https://raw.githubusercontent.com/minhdevtry/agy-byom/main/get.ps1 | iex
```

Lệnh này sẽ tự động:
1. Tải bản [release mới nhất](https://github.com/minhdevtry/agy-byom/releases/latest) và kiểm tra mã băm **SHA-256** (tự dừng nếu sai/thiếu checksum; không cần cài Go).
2. Cài và khởi chạy dịch vụ nền cục bộ (`systemd --user` trên Linux, `LaunchAgent` trên macOS, Startup trên Windows).
3. Cài plugin **BYOM Studio** (Sidecar UI, MCP, Rules, Skill) và đồng bộ an toàn cho Antigravity App 2.0 / IDE / CLI.

<details>
<summary>Hoặc tự build từ mã nguồn (cần Go 1.26+)</summary>

**Linux / macOS:**

```bash
git clone https://github.com/minhdevtry/agy-byom.git && cd agy-byom
./install.sh              # hoặc: make setup
```

**Windows (PowerShell):**

```powershell
git clone https://github.com/minhdevtry/agy-byom.git; cd agy-byom
.\install.ps1
```

</details>

---

## Kết Nối Model Đầu Tiên Trong 30 Giây

### Cách 1: Dùng Giao Diện BYOM Studio (Khuyên dùng)
1. Mở panel **BYOM Studio** ngay trong Antigravity.
2. Sang tab **Connect** và chọn nguồn model:
   - **API Provider (URL & Key):** Chọn preset có sẵn (**OpenAI**, **OpenAI Responses**, **Anthropic**, **OpenRouter**, **DeepSeek**, **Groq**, **Together**, **Fireworks**, **Google AI Studio**, **Qwen**, **Z.ai/GLM**, **Kimi**, **Ollama**, **LM Studio**), dán API key, bấm **Fetch models** → **Test** / **Test tools**.
   - **Local LLM:** Bấm **Detect local** để tự nhận model từ Ollama / LM Studio / vLLM / llama.cpp đang chạy trên máy.
   - **Tài khoản ChatGPT:** Bấm **+ Add account** (hoặc **Import `~/.codex`**) → **Fetch & add models**. Có thể thêm nhiều acc để tự động xoay vòng khi chạm giới hạn.
3. Bấm **Save & Apply** (chỉ cần mở lại Antigravity khi thấy gợi ý cấu hình vừa thay đổi trên đĩa).
4. Hàng ngày chỉ cần dùng tab **Models** (gạt bật/tắt là áp dụng ngay) và tab **Usage** (xem thống kê từng provider & quota từng acc GPT).

### Cách 2: Dùng CLI / Tự Động Hóa (hỗ trợ `--json`)

```bash
# 1. Tự quét Ollama / LM Studio / vLLM trên máy và đồng bộ vào Antigravity
agy-byom detect-local --add --sync --json

# 2. Thêm nhanh provider bất kỳ (đọc key từ biến môi trường, không lộ key)
agy-byom add-provider --preset openrouter --api-key-env OPENROUTER_API_KEY \
  --model anthropic/claude-sonnet-4.5 --sync --json

# 3. Kiểm tra khả năng gọi tool chuẩn Antigravity
agy-byom test-tools --provider openrouter --model anthropic/claude-sonnet-4.5 --json

# 4. Đăng nhập tài khoản ChatGPT (Codex OAuth)
agy-byom chatgpt login
agy-byom chatgpt models --add --sync

# 5. Kiểm tra sức khỏe toàn hệ thống
agy-byom doctor --json
```

Các `--preset` hỗ trợ sẵn: `anthropic`, `openai`, `openai-responses`, `openrouter`, `deepseek`, `groq`, `together`, `fireworks`, `gemini`, `qwen`, `zai`, `kimi`, `ollama`, `lmstudio`, `chatgpt`.

---

## Hình Ảnh Thực Tế

### Model BYOM xuất hiện ngay cạnh model gốc — cả App 2.0 lẫn IDE

**Antigravity App 2.0:**

![Danh sách model trên Antigravity App 2.0 hiển thị model BYOM bên cạnh Gemini và Claude gốc](docs/images/model-picker.png)

**Antigravity IDE:**

![Danh sách model trên Antigravity IDE hiển thị model BYOM kèm các mức thinking bên cạnh model gốc](docs/images/ide-model-picker.png)

### Tùy chọn kết hợp trong Orchestrator Settings

![Orchestrator Settings trong Antigravity cho phép chọn model BYOM song song model gốc](docs/images/executor-model.png)

---

## Danh Sách Lệnh CLI Nhanh

| Lệnh | Công dụng |
|---|---|
| `agy-byom serve` | Chạy gateway cục bộ (`127.0.0.1:24180`) |
| `agy-byom add-provider [flags]` | Thêm/cập nhật provider & model không cần tương tác (`--preset`, `--api-key-env`, `--sync`, `--json`) |
| `agy-byom detect-local [--add] [--sync]` | Tự quét Ollama / LM Studio / vLLM / llama.cpp trên máy |
| `agy-byom test-tools --provider <id>` | Kiểm tra tương thích tool-calling theo đúng schema Antigravity |
| `agy-byom chatgpt <login\|status\|models\|use\|logout>` | Quản lý tài khoản ChatGPT OAuth, pool và danh sách model |
| `agy-byom agy [--model ...]` | Mở phiên `agy` CLI riêng đi qua `agy-byom` |
| `agy-byom sync-antigravity [--remove]` | Đồng bộ hoặc gỡ sạch tích hợp khỏi App 2.0 / IDE / CLI |
| `agy-byom status` / `doctor [--json]` | Xem trạng thái sống, đồng bộ và probe kiểm tra từng provider |
| `agy-byom install` / `uninstall [--purge]` | Cài đặt hoặc gỡ sạch dịch vụ nền và tích hợp |
| `agy-byom install-plugin` | Cài đặt/cập nhật plugin BYOM Studio cho Antigravity |
| `agy-byom mcp` | Chạy MCP server stdio (`byom_status`, `byom_stats`, `byom_routes`) |

---

## Kiến Trúc Hoạt Động

```mermaid
flowchart LR
    A["Antigravity App 2.0 / IDE / CLI"] -->|"Gemini wire"| B["agy-byom (127.0.0.1:24180)"]
    A -->|"CloudCode / AICode"| C["Catalog + Vai trò Orchestrator & Executor"]
    B --> D["Guardrails + Smart Router"]
    D --> E["Protocol Translator + ReplayCache\n(Anthropic / OpenAI Chat / Responses)"]
    E -->|"HTTPS + chống SSRF"| F["API Key riêng / Local LLM / Pool ChatGPT"]
    C -.->|"Đi thẳng OAuth gốc"| G["Model Google / Claude / GPT gốc"]
    B --> H["BYOM Studio (Models · Usage · Connect · More) + MCP"]
```

Mọi request tới model gốc của Google đi thẳng bằng phiên OAuth chính chủ của bạn, không qua bộ dịch BYOM. Xem chi tiết kỹ thuật sâu tại [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) và [docs/CROSS_PLATFORM.md](docs/CROSS_PLATFORM.md).

## Giấy Phép

[MIT](LICENSE)
