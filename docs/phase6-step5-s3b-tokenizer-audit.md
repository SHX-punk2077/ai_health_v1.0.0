# 第六阶段 Step 5 S3-B2：输入 Token 计算可行性审查

- 审查日期：2026-11-22
- 审查对象：deepseek-flash（实际服务模型 DeepSeek-V4.1-Flash-1017）+ DeepSeek 官方离线 Tokenizer
- 任务边界：只读审查、官方资料核实、本地离线 Tokenizer 实验；**未修改任何生产代码**、未配置或读取 API Key、未调用真实 LLM、未访问数据库、未执行 Git 写操作
- 结论：**有条件通过**（Tokenizer 身份与字节上界已取证；Go 侧尚未集成精确计数，S3-B 现有「字符数估算」不构成严格 Token 上限）

## 0. 结论摘要

1. deepseek-flash 由 DeepSeek-V4.1-Flash-1017 提供服务；官方在 Token 用量页给出离线 Tokenizer 包
   https://cdn.deepseek.com/api-docs/deepseek_v4_tokenizer.zip（压缩包 1,911,504 B，SHA-256 E7310D1DAFE0A86D8A5629FE78A7C763760F651DB9B8682718A1781DCD6FE495）。
2. 该包内 tokenizer.json 是**字节级 BPE**（ByteLevel），base vocab 128,000 + added tokens 1,283 = 129,280，merges 127,741 条，version 字段 "1.0"；不是 SentencePiece。tokenizer.json 的 SHA-256 为 89085F12EF79460AC5F66D1119325DDFC694B4AB209D80BBD81D35F081DC9614。
3. 用 tokenizers 0.23.3 离线实测：探针三条 prompt 的正文 token 数为 6 / 26 / 22，按官方 chat template 近似渲染后的 token 数为 9 / 29 / 25，远低于 300。
4. **当前代码的「Unicode 字符数」估算不是严格 Token 上界**：实测 1 个字符最多可对应 3 个 token（U+081F，3 字节 3 token），字符数会低估。20,000 条随机样本中 tokens 从未超过 UTF-8 字节数（最大比值 1.0000）。
5. 因此严格、可证明、零依赖的方案是**字节域 fail-closed 上界**：把「消息正文 UTF-8 字节数 + 固定结构余量」作为 token 上界，超限即拒绝发送；精确 Tokenizer 计数需要引入/移植 BPE 实现（新依赖或大量代码），本轮不授权，列为后续项。
6. 未验证项：API 侧实际使用的 Tokenizer 是否与下载包完全一致（官方称以 usage 为准）；chat template 的精确渲染（tokenizers 0.23.3 不支持 apply_chat_template）；thinking 模式下的计费细节。详见第 10 节。

## 1. 审查范围与只读证据

已读代码（行号为当前工作区）：

| 文件 | 关注点 |
| --- | --- |
| backend/cmd/llmprobe/run.go:37-43 | 默认值：max_tokens 1200、temperature 0.3、input ceiling 300、价格 0.30/1.20 USD |
| backend/cmd/llmprobe/run.go:172-177 | 发送前输入闸门（逐条 prompt 检查估算值） |
| backend/cmd/llmprobe/run.go:206-214 | 本轮与累计最坏费用检查 |
| backend/cmd/llmprobe/run.go:223-243 | Reserve 成功后单次 Generate（thinking disabled） |
| backend/cmd/llmprobe/run.go:316-321 | estimateInputTokens = utf8.RuneCountInString(strings.TrimSpace(text)) |
| backend/cmd/llmprobe/run.go:323-325 | worstCaseCallCostUSD |
| backend/internal/ai/llm/llm.go:47-60 | Request 字段（含 Thinking） |
| backend/internal/ai/llm/openai.go:115-131 | 请求体构造与 thinking 序列化 |

外部资料（2026-11-22 抓取）：

- 模型与价格：https://api-docs.deepseek.com/quick_start/pricing.md（英文）、https://api-docs.deepseek.com/zh-cn/quick_start/pricing/（中文）
- Token 用量：https://api-docs.deepseek.com/quick_start/token_usage.md
- Thinking 模式：https://api-docs.deepseek.com/guides/thinking_mode.md
- Chat Completions 参数：https://api-docs.deepseek.com/api/create-chat-completion.md

## 2. 模型与 Tokenizer 身份

| 项 | 值 | 来源 |
| --- | --- | --- |
| 模型名 | deepseek-flash | 定价页 |
| 实际模型版本 | DeepSeek-V4.1-Flash-1017 | 定价页脚注 (1) |
| 旧名 | deepseek-v4-flash、deepseek-v4-flash-vision-exp（仍可调用，由 V4.1-Flash-1017 服务，按 Flash 计费） | 同上 |
| 上下文长度 | 1M | 定价页 |
| 最大输出 | 384K | 定价页 |
| Thinking | 支持非思考/思考，**默认开启** | 定价页、chat API |
| 离线 Tokenizer | deepseek_v4_tokenizer.zip | Token 用量页 |

压缩包内容（解压后）：

| 文件 | 字节 | SHA-256 |
| --- | --- | --- |
| deepseek_tokenizer.py | 277 | 4AB78A66B76BB70FB462C6B240C8721ABD4E02219A5FFFB2D746BF1D3568C24E |
| tokenizer_config.json | 3,128 | 841F8CF146E3F0AD1082594A31F68ECF7608C20467EF355081333D85BBAEB1CB |
| tokenizer.json | 6,367,096 | 89085F12EF79460AC5F66D1119325DDFC694B4AB209D80BBD81D35F081DC9614 |

说明与坑：

- deepseek_tokenizer.py 只有 8 行，依赖 transformers 的 AutoTokenizer.from_pretrained("./")；本机未安装 transformers，本次改用已安装的 tokenizers 0.23.3 直接加载 tokenizer.json，未新增依赖。
- tokenizer_config.json 的 tokenizer_class 写 LlamaTokenizerFast，但实际 tokenizer.json 的 model.type 是 BPE、decoder/post_processor 是 ByteLevel —— 与社区对 DeepSeek 系列「字节级 BPE、非 SentencePiece」的判断一致（transformers issue #45488）。
- tokenizer_config.json 的 model_max_length 是 16384，这是该配置文件的通用值，**不是** deepseek-flash 的服务上下文（1M）；不得拿它当限制依据。

## 3. Tokenizer 结构（来自 tokenizer.json 实测）

- version：1.0
- model.type：BPE
- model.vocab：128,000
- model.merges：127,741
- added_tokens：1,283（含 <｜begin▁of▁sentence｜>、<｜end▁of▁sentence｜>、<｜▁pad▁｜>、<｜place▁holder▁no▁N｜>、<｜User｜>、<｜Assistant｜> 等）
- 总词表：129,280
- normalizer：Sequence，空（不做 Unicode 归一化）
- pre_tokenizer：Sequence，包含
  - Split \p{N}{1,3}
  - Split [一-龥぀-ゟ゠-ヿ]+
  - Split 拉丁/标点/空白组合正则（含 \p{L}、\p{M}、\p{P}、\p{S}）
- post_processor：ByteLevel，add_prefix_space=true、use_regex=true
- decoder：ByteLevel，add_prefix_space=true、trim_offsets=true
- truncation / padding：null

结构含义：base 字母表是 256 个字节，merge 只合并相邻 token，因此**每个 token 至少覆盖 1 个字节**；added token 以字面量匹配，同样覆盖至少 1 字节。这是第 6 节字节上界的依据。

## 4. 离线实测（tokenizers 0.23.3，Python 3.12.10）

### 4.1 三条探针 prompt

| prompt | 字符数 | UTF-8 字节 | 正文 token | 渲染后字节 | 渲染后 token |
| --- | --- | --- | --- | --- | --- |
| p1_text「请只回复两个字：可用」 | 10 | 30 | 6 | 88 | 9 |
| p2_json（JSON 形态要求） | 58 | 100 | 26 | 158 | 29 |
| p3_health（高血压吃盐两句话） | 35 | 105 | 22 | 163 | 25 |

「渲染后」= 按官方 chat template 的结构近似拼接
<｜begin▁of▁sentence｜> + <｜User｜> + 正文 + <｜Assistant｜>，用 add_special_tokens=False 计数。tokenizers 0.23.3 没有 apply_chat_template，因此这是**近似值**；真实请求由 API 侧模板渲染，可能多几个结构 token。

### 4.2 边界样本

| 样本 | 字符 | 字节 | token |
| --- | --- | --- | --- |
| 空串 | 0 | 0 | 0 |
| a | 1 | 1 | 1 |
| 中 | 1 | 3 | 1 |
| 😀 | 1 | 4 | 2 |
| <｜end▁of▁sentence｜>（字面量） | 19 | 27 | 1 |
| 300 个 0 | 300 | 300 | 100 |
| 100 个 中 | 100 | 300 | 100 |
| 500 个 a | 500 | 500 | 63 |
| \n、空格、制表符 | 各 1 | 各 1 | 各 1 |

### 4.3 随机 fuzz：字节上界与字符数反例

- 样本：20,000 条，长度 1–40，混合拉丁/数字/标点、CJK 基本区与扩展 A、emoji、泰文、组合附加符、ZWJ/变体选择符/区域指示符、撒玛利亚字母。
- 结果：**tokens > bytes 出现 0 次**；最大 tokens/byte = 1.0000。
- 最大 tokens/字符 = **3.0000**，反例 U+081F（1 字符、3 字节、3 token）。
- 例如「a」1 token/1 字节，而 U+081F 3 token/1 字符 —— 说明按字符数计会低估，按字节计不会。

### 4.4 结构标记的字节与 token

| 标记 | 字节 | token |
| --- | --- | --- |
| <｜begin▁of▁sentence｜> | 29 | 1 |
| <｜User｜> | 12 | 1 |
| <｜Assistant｜> | 17 | 1 |
| <｜end▁of▁sentence｜> | 27 | 1 |

单条 user 消息的实际结构开销实测为 88−30 = 58 字节（BOS 29 + User 12 + Assistant 17），token 开销 9−6 = 3。

## 5. 现有实现的严格性问题

backend/cmd/llmprobe/run.go:316-321：

~~~go
// estimateInputTokens 是保守上界：按 Unicode 字符数计一个 token。
func estimateInputTokens(text string) int {
    return utf8.RuneCountInString(strings.TrimSpace(text))
}
~~~

问题有三：

1. **不是上界**：第 4.3 节实测 1 字符最多 3 token；emoji 1 字符 2 token。字符数会低估，emoji 或冷僻文字可绕过 300 的闸门。
2. **TrimSpace 会低估**：发送时正文并未 TrimSpace，首尾空白会被 API 计费；估算却先删掉。
3. **只算正文，不算 chat 结构**：BOS/角色标记/EOS 至少数个 token；单条消息实测多 3 token，多轮或 system 会更多。

因此当前代码只能称「字符数闸门」，不能称「300 token 硬上限」。这也意味着在未修改前，S3-B 不能宣称输入 Token 上限已实现。

## 6. 字节上界：可证明的 fail-closed 方案

### 6.1 命题

对 deepseek_v4_tokenizer 这套字节级 BPE：

> 任意 UTF-8 文本 T，tokenize(T) 的 token 数 ≤ len(T 的 UTF-8 字节数)。

理由：base 词表为 256 个单字节 token；BPE merge 只把相邻 token 合并成一个（覆盖的字节数相加，不会变成 0 字节）；added token 以字面量匹配，至少覆盖 1 字节；normalizer 为空，pre_tokenizer 只做切分，不注入内容。故每个 token 至少消费 1 字节。

实测支持：20,000 条随机样本 0 反例；上限样本（300 个 0 → 100 token，500 个 a → 63 token）均远低于字节数。

### 6.2 请求级上界

API 计费的是模板渲染后的 prompt，不是原始 content。对单条 user 消息：

~~~text
TokenUpperBound = 64 + Σ over messages ( len(UTF8(content)) + 32 )
~~~

- 每消息 32 字节：覆盖 <｜User｜>（12 B）、<｜Assistant｜>（17 B）、<｜end▁of▁sentence｜>（27 B）等角色/结束标记；实测单条 user 结构开销 58 B，其中 BOS 29 B 由全局 64 B 覆盖。
- 全局 64 字节：覆盖 BOS（29 B）+ 生成提示标记（17 B）+ 余量。
- 该式是对「渲染后字节数」的保守上界，再叠加第 6.1 节定理 → 是对 token 数的上界。

对三条探针：30+32+64=126、100+32+64=196、105+32+64=201，全部 ≤ 300。渲染后真实 token 为 9/29/25，上界留有大量余量。

### 6.3 使用规则（fail-closed）

1. 发送前对每条消息计算上界，任一条超 300 即拒绝，**不调用 Provider**。
2. 不做自动截断、不静默删内容、不重试。
3. 日志只记上界数值与消息数，不记正文。
4. 该上界是「token 数的上界」，不是精确 token 数；预算按其上限计算（第 7 节）。
5. 若未来 API 侧 tokenizer 变化导致上界失效，第一次真实调用的 usage.prompt_tokens 会暴露（见第 10 节）。

## 7. 请求内容覆盖范围

当前探针每次只发一条 user 消息（backend/cmd/llmprobe/run.go:234-244）：

| 内容 | 是否出现 | 说明 |
| --- | --- | --- |
| System Prompt | 否 | 探针不带 system |
| 用户问题 | 是 | 三条固定 prompt |
| RAG 知识片段 | 否 | 探针直连 LLM，不经 RAG |
| 引用/元数据 | 否 | 无 |
| 历史对话 | 否 | 单轮 |
| JSON 结构 | 仅 response_format | 不计入 prompt token；JSON 转义在解码后还原，不影响正文 |

因此本审查的「完整请求」= 单条 user content + chat 结构。生产 AIService（system + 多条知识片段 + 历史）不在 S3-B 范围；那一路需要精确计数或同样的字节上界扩展到多消息，需另行授权。

## 8. Go 集成方式对比

| 方案 | 做法 | 依赖/工作量 | 兼容性 | 本轮结论 |
| --- | --- | --- | --- | --- |
| A 自研 BPE | 读 tokenizer.json，实现 ByteLevel 映射、127,741 merges、1,283 added tokens、pre_tokenizer 正则、chat 模板 | 约 500–800 行 + 大量对照测试 | 需与 HF 行为逐条对齐，风险中 | 不采用（未授权新增代码） |
| B 第三方库 | 例如 sugarme/tokenizer 等 HF 兼容实现 | 新增 Go 依赖 | 对本 tokenizer.json 的正则/added token 支持未验证 | 不采用（未授权新依赖） |
| C 字节上界 | 第 6 节公式，零依赖 | 约 20 行 + 单测 | 对本次 tokenizer 可证明；对 API 侧差异留残余风险 | **S3-C 采用**（待授权改探针） |
| D 固定 prompt 预计算 | 对三条固定 prompt 离线数出 9/29/25 并写死 | 零依赖 | 只对固定文本成立，prompt 一改即失效 | 仅作校验，不作机制 |

选择 C 的理由：任务要求「请求发出前完成计算、超限拒绝、不静默截断」；在无法证明精确计数前，C 是唯一可证明且可测试的 fail-closed 方案；它偏保守（300 字节 ≈ 100 个汉字），对三条探针完全够用，且不引入新依赖、不影响生产 AIService。

## 9. 待授权的实现建议（不在本轮执行）

只改 backend/cmd/llmprobe/run.go 与其测试，不改生产：

1. 把 estimateInputTokens 替换为 inputTokenUpperBound(text string) = len([]byte(text)) + 32 + 64（保持不 TrimSpace）。
2. run.go:173 的比较改为上界 > InputCeiling 即拒绝，错误文案写明「上界（字节域），非精确 tokenizer」。
3. 新增测试：
   - 三条默认 prompt 的上界 126/196/201 均 ≤ 300；
   - 上界 > 300 时 Provider 请求次数为 0（复用 Fake Server 计数）；
   - U+081F 单字符：旧字符数算法计 1 字符，实际 3 token（新上界 3+96=99，覆盖）；300 个 U+081F 时旧算法恰好 300 会放行、实际约 900 token，新上界 300×3+96=996 > 300 必须拒绝；
   - 正文含 emoji、300 个 0、超长 a 串的边界。
4. 保留 300 作为「token 上界」而非「精确 token 数」；预算沿用该上界（见费用审查）。
5. 若未来要精确计数，需单独立项（方案 A/B），并先用真实 usage 对照。

## 10. 不确定性与残余风险

| 编号 | 风险 | 影响 | 处置 |
| --- | --- | --- | --- |
| T1 | API 侧 tokenizer 与下载包不完全一致 | 字节上界可能失效（若上游按字符或更细粒度计费） | 首次真实调用后核对 usage.prompt_tokens ≤ 我们的上界；不符立即停止 |
| T2 | chat template 精确渲染未复现 | 结构 token 估算偏差 | 用 32/64 字节余量覆盖；真实 usage 复核 |
| T3 | 多轮/ system / RAG 未覆盖 | 生产链路无严格闸门 | 本阶段只做探针；生产另立项 |
| T4 | thinking 模式计费口径 | 若误开 thinking，reasoning token 计入输出，可能挤占 1200 并产生空 content | 探针固定 disabled；usage.completion_tokens 复核 |
| T5 | 官方价格/模型变动 | 预算失效 | 见费用审查；运行前重查价格页 |
| T6 | Tokenizer 包无版本号（version 仅 "1.0"） | 升级后口径漂移 | 用 SHA-256 固定；变更即重审 |

## 11. 复现命令与产物

下载与哈希（PowerShell）：

~~~powershell
curl.exe -sS -L -o .tmp\ds_tokenizer\deepseek_v4_tokenizer.zip https://cdn.deepseek.com/api-docs/deepseek_v4_tokenizer.zip
Get-FileHash .tmp\ds_tokenizer\deepseek_v4_tokenizer.zip -Algorithm SHA256
Expand-Archive .tmp\ds_tokenizer\deepseek_v4_tokenizer.zip -DestinationPath .tmp\ds_tokenizer\x -Force
~~~

离线计数（rag/.venv，Python 3.12.10，tokenizers 0.23.3；不联网、不调用 API）：

~~~powershell
$env:PYTHONIOENCODING='utf-8'
& rag\.venv\Scripts\python.exe .tmp\ds_tokenizer\probe_tok.py
& rag\.venv\Scripts\python.exe .tmp\ds_tokenizer\probe_tok3.py
& rag\.venv\Scripts\python.exe .tmp\ds_tokenizer\probe_tok5.py
~~~

产物（均在 .tmp/ds_tokenizer/，已被 .gitignore 覆盖）：

- deepseek_v4_tokenizer.zip（1,911,504 B）
- x/deepseek_v4_tokenizer/{deepseek_tokenizer.py, tokenizer_config.json, tokenizer.json}
- probe_tok.py、probe_tok2.py、probe_tok3.py、probe_tok4.py、probe_tok5.py
- probe_out.txt、probe_out2.txt、probe_out3.txt、probe_out4.txt、probe_out5.txt

## 12. 结论

- **可行的部分是确定的**：deepseek-flash 的官方离线 Tokenizer 已定位并哈希固定；其字节级 BPE 结构支持「tokens ≤ UTF-8 字节」的上界；三条探针的真实 token 数远低于 300。
- **不可宣称的部分**：Go 侧没有精确 Tokenizer；当前字符数闸门不是严格上限，且会低估 emoji/冷僻字符。
- 审查结论：**有条件通过**。条件为：
  1. S3-C 前授权把探针输入闸门改为第 6 节的字节域上界（仅探针，不改生产）；
  2. 首次真实调用后用 usage.prompt_tokens 复核上界；
  3. 多轮/system/RAG 场景若要严格上限，需另立项做精确计数。
- 本报告不构成真实调用授权；API Key、真实请求、数据库、Git 写操作均未触碰。
