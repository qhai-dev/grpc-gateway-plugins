# 与 grpc-ecosystem/protoc-gen-grpc-gateway-ts 的对比

> 对比对象：[grpc-ecosystem/protoc-gen-grpc-gateway-ts](https://github.com/grpc-ecosystem/protoc-gen-grpc-gateway-ts)（Apache-2.0）。
> 对比方法：实际拉取并阅读了参考实现 `master` 分支的 `main.go`、`generator/`、`registry/`、`data/`、`options/` 与 `integration_tests/`，不只看 README。
> 时间点：参考实现最后一次提交为 2023-03-24，`go.mod` 为 Go 1.14。

---

## 0. 结论

参考实现是一个**已停更的、单文件、fetch 运行时的 gateway TypeScript 客户端生成器**。

本项目的优势不在于"功能更多"，而在于四个方面：

1. **protojson JSON 契约正确**：WKT、`bytes`、map key、自定义 `json_name` 都按 gateway 实际返回的 JSON 形态生成。
2. **gRPC-Gateway 路由/查询语义保真**：路径编码、多段路径、`URLSearchParams`、map query、嵌套 body、`response_body`、`additional_bindings`。
3. **生成物工程严格**：没有 `@ts-nocheck`，strict 编译，输出确定性/密封（不依赖 cwd 或文件系统）。
4. **可组合架构**：类型、axios 客户端、React Query hooks 分成三个插件，HTTP 层可注入。

参考实现唯一明显领先的能力是 **server-side streaming**（本项目 v1 显式不支持），另外在"单文件、零运行时依赖、上手简单"上更轻。

---

## 1. 参考实现速览

| 项 | 值 |
|---|---|
| 输出 | 每个 proto 一个 `<name>.pb.ts`，类型 + service class + fetch 调用都在一起；另有共享 `fetch.pb.ts` |
| HTTP 层 | 内置原生 `fetch`，不可替换 |
| 状态层 | 无 |
| server streaming | 支持（NDJSON + `TextDecoderStream`） |
| client streaming | 静默跳过 |
| 类型检查 | 生成文件默认带 `// @ts-nocheck` |
| 依赖 | `github.com/golang/protobuf v1.4.3`（已废弃）、grpc-gateway v1.15.2、Go 1.14 |
| 参数 | `ts_import_roots`、`ts_import_root_aliases`、`fetch_module_directory`、`fetch_module_filename`、`use_proto_names`、`logtostderr`、`loglevel`、`enable_styling_check` |
| 活跃度 | 2023-03 后无提交；164 stars |

---

## 2. 总览对照

| 维度 | grpc-gateway-ts（参考） | 本项目 |
|---|---|---|
| 输出粒度 | 单个 `.pb.ts`，类型+客户端混合，外加 `fetch.pb.ts` | `_type.ts` / `_api.ts` / `_react_query.ts`，按需引入 |
| HTTP 运行时 | 内置 fetch，不可替换 | 注入 `AxiosInstance`（拦截器/鉴权/baseURL 可复用） |
| React Query | ❌ | ✅ TanStack Query v5 hooks + key factory |
| server streaming | ✅ | ❌ v1 跳过 |
| WKT 的 JSON 形态 | ❌ 当普通 message 生成/导入 | ✅ 内联为 protojson 形态 |
| `bytes` | ❌ `Uint8Array`（响应实际是 base64 string） | ✅ `string` |
| map 的 TS 类型 | ⚠️ key 可能生成 `number` | ✅ 恒为 `Record<string, V>` |
| 自定义 `json_name` | ❌ 用 `strcase.ToLowerCamel` 重算 | ✅ 用 `Desc.JSONName()` |
| 路径参数编码 | ❌ 直接插值，无 `encodeURIComponent` | ✅ 单段编码、多段按段编码 |
| 多段路径 `{name=shippers/*}` | ❌ 正则把整个 `name=shippers/*` 当字段名 | ✅ 支持 |
| query 构建 | ⚠️ 扁平化 + 丢弃 `0`/`false`/`""` | ✅ 显式 `URLSearchParams`，只丢 null/undefined |
| map query | ❌ 用 `a.b` 点号 | ✅ `labels[key]` |
| 非 GET 的 query | ❌ 静默丢弃 | ✅ 支持 |
| 字段 body / 嵌套 body | ⚠️ `req["a.b"]` 对嵌套失效 | ✅ `request.a?.b` |
| `response_body` | ❌ 完全不处理 | ✅ 返回类型即字段类型 |
| `additional_bindings` | ❌ 完全忽略 | ✅ 可生成额外方法 |
| 未注解 method | ⚠️ 默认生成一个不存在的 POST 端点 | ✅ 跳过或 `strict_http` 报错 |
| 缺失路径参数 | ⚠️ 拼出 `undefined` | ✅ 运行时抛错 |
| import 解析 | ❌ `ts_import_roots` + `os.Stat` + cwd | ✅ 纯由 proto 路径推导相对路径 |
| 生成代码类型检查 | ❌ 默认 `@ts-nocheck` | ✅ strict + exactOptionalPropertyTypes |
| 错误处理 | ❌ `panic` | ⚠️ stderr + exit 1（仍可改进） |
| proto3 optional | ❌ 未声明 feature | ✅ 声明 `FEATURE_PROTO3_OPTIONAL` |
| Editions | ❌ | ❌（已列为待办） |
| 验证手段 | karma 集成测试 | golden、strict typecheck、gateway query conformance、buf/protoc 逐字节一致 |

---

## 3. 我们的优势（含源码依据）

### 3.1 JSON 契约正确：最大差异

参考实现的 `tsType`（`generator/template.go:538-561`）只做标量映射，所有 message（包括 WKT）都按"普通消息"生成并跨文件 import：

- **`bytes` → `Uint8Array`**（`generator/template.go:571`）。但 grpc-gateway 默认 protojson 返回的是 **base64 string**；它只在**发送**时用 `replacer` 把 `Uint8Array` 转 base64，**响应**仍是字符串，类型与运行时不一致。
- **WKT 没有特判**：`google.protobuf.Timestamp` / `Duration` / `Struct` / `Any` 会被当成 `{seconds, nanos}`、`{fields, ...}` 这类对象生成，而 gateway 实际返回 RFC3339 字符串 / 任意 JSON。
- **map 的 key 类型**用 `tsType(keyType)`（`generator/template.go:541-545`），`map<int32, T>` 会生成 `{[key: number]: T}`，而 JSON key 永远是字符串。
- **字段名忽略 `json_name`**：`fieldName` 用 `strcase.ToLowerCamel(f.GetName())`（`generator/template.go:457-465`），proto 里显式设置的 `json_name` 不会生效。

本项目的 `internal/typeref/typeref.go` 把 WKT 全部内联为 protojson 形态：

| Proto | 本项目 |
|---|---|
| `Timestamp` / `Duration` | `string` |
| `Struct` / `Value` / `ListValue` | `JsonValue` 系列 |
| `Empty` | `Record<string, never>` |
| `Any` | `{ "@type": string; [key: string]: unknown }` |
| `bytes` | `string`（base64） |
| `map<K,V>` | `Record<string, V>` |

字段名用 `pf.Desc.JSONName()`（`internal/ir/build.go:189`），与 protojson 完全一致。这张映射表在 `CONTRACT.md` 中被冻结为三个插件的共同契约。

### 3.2 gRPC-Gateway 语义保真

参考实现的 URL/查询生成在真实环境会踩坑：

- **路径参数不编码**：`${req["id"]}` 直接拼进 URL（`generator/template.go:479`）。含 `/`、空格、`?`、Unicode 的 id 会破坏路由。
- **多段路径失效**：`renderURL` 的正则 `{([^}]+)}`（`generator/template.go:471-482`）会把 `{name=shippers/*}` 整体捕获为字段名 `name=shippers/*`。
- **query 只对 GET 生成**（`generator/template.go:486`），POST/PUT/PATCH 的 query 字段被静默丢弃。
- **query 丢弃零值**：`isZeroValuePrimitive`（`generator/template.go:363-365`）把 `0`、`false`、`""` 当作没传。对普通 proto3 标量服务端结果相同，但对 `optional bool` / wrapper 这类有 presence 语义的字段，用户永远无法显式表达"设为 false/0"。
- **map query 用点号**：扁平化用 `a.b`（`generator/template.go:380-381`），gateway 解析 map 期望 `name[key]`。
- **嵌套 body 失效**：`req["a.b"]`（`generator/template.go:513`）取不到 `req.a.b`。
- **不处理 `response_body` 与 `additional_bindings`**：`registry/service.go:78-133` 只读 `rule.Pattern`，`data.Method` 中没有这两个字段。`response_body` 的返回类型是错的，额外 binding 直接消失。
- **无注解的 RPC 会生成一个不存在的 `POST /pkg.Service/Method`**（`registry/service.go:98-106`），而 grpc-gateway 只注册有注解的路由。

本项目的对应实现：

- `internal/httprule/` 解析模板、路径、query、body；
- `internal/contract/file.go` 与 `internal/ir/build.go` 统一生成 `URLSearchParams`、`labels[key]`、`filter.author` 这类形式；
- `example/src/gen/bookstore/v1/bookstore_api.ts` 可见 `encodeURIComponent`、`query.append("labels[${key}]", ...)`、`filter?.publishedAfter`、`response_body` 的返回类型；
- `protoc-gen-grpc-gateway-axios/conformance/` 把生成的 query 串喂给 grpc-gateway 自己的 `runtime.PopulateQueryParameters` 做断言——参考实现没有这类验证。

### 3.3 生成物工程严格

参考实现默认在每个生成文件顶部写：

```ts
/* eslint-disable */
// @ts-nocheck
```

（`generator/template.go:69-72`，只有内部集成测试传 `enable_styling_check=true` 才关闭。）这等于让生成代码不参与类型检查。

本项目相反，把 strict 编译当成验收标准：

- `make typecheck` 在 `strict`、`exactOptionalPropertyTypes`、`noUncheckedIndexedAccess`、`verbatimModuleSyntax`、`module: NodeNext` 下编译三个生成文件；
- `make buf-check` 要求 `buf generate` 与 `protoc` 输出逐字节一致；
- 输出确定性/密封：不依赖 cwd、不 `os.Stat` 文件系统。

参考实现的 import 解析依赖 `ts_import_roots` 与 `filepath.Abs`/`os.Stat`（`registry/registry.go:245-323`），换机器或换目录布局可能生成不同的 import；本项目由 proto 路径纯函数推导相对路径（`internal/contract/file.go:79-109`）。

### 3.4 可组合架构

参考实现把 enum、message、service class、运行时依赖全部塞进一个 `.pb.ts`；只想用类型也会拖入 fetch 运行时，想换 HTTP 客户端做不到。

本项目：

- **类型可单独消费**：`import type` 只引入 `_type.ts`，不引入运行时；
- **HTTP 层可注入**：`new BookstoreServiceClient(axios.create({...}))`，拦截器、鉴权、重试、mock 复用应用已有 axios 实例；
- **状态层可选**：`_react_query.ts` 生成 `useGetBook` 与 key factory，直接对接 TanStack Query v5；
- **三插件独立**：互不读取彼此输出，Buf/Bazel 可任意顺序或并行运行（见 `README.md` 的 "Why the three plugins do not depend on each other"）。

### 3.5 现代工具链与错误面

| 项 | 参考实现 | 本项目 |
|---|---|---|
| Go | 1.14 | 1.23 |
| protobuf | `github.com/golang/protobuf`（废弃） | `google.golang.org/protobuf` |
| Buf | 无 Buf v2 配置 | `buf.yaml` / `buf.gen.yaml` / `buf.lock` |
| 错误处理 | `panic`（`main.go:16-61`） | stderr + exit 1 |
| 参数校验 | 未知参数静默忽略（`main.go:86-99`） | 未知/重复参数报错 |
| proto3 optional | 未声明 | 已声明 |

---

## 4. 参考实现仍然占优的地方

1. **Server-side streaming**：参考实现支持（`fetchStreamingRequest` + NDJSON 解码，`generator/template.go:233-318`）。本项目 v1 直接跳过。这是它最实在的功能优势。
2. **零运行时依赖**：基于原生 `fetch`，不需要 axios；对纯浏览器/Edge/极简 bundle 场景更轻。本项目要求注入 axios（React Query 可选）。
3. **单文件上手成本低**：一个 `.pb.ts` + `fetch.pb.ts`，没有三方契约要同步；本项目三插件的导入/后缀必须一致，配置复杂度更高。
4. **官方生态与历史存量**：164 stars、grpc-ecosystem 组织下、已有用户。本项目需要靠可验证的正确性建立信任。

---

## 5. 本项目自身待修项（会影响上述优势的可信度）

这些问题已记录在 [`docs/buf-plugin-guide-review.md`](buf-plugin-guide-review.md)：

- `M<proto>=<module>` 被 protogen 吞掉，外部类型映射实际失效；
- `empty_files=skip` 未实现；
- Editions 未声明；
- IR 按 package 索引导致同 package 多文件串味。

其中第 1、4 条会直接影响本对比中"import 解析/契约"优势在复杂工程里的成立。

---

## 6. 定位建议

- **选参考实现**：只需要最小 fetch 客户端，且必须用 server-side streaming。
- **选本项目**：React/TS 前端，需要与 protojson 一致的强类型、可注入的 axios（拦截器/鉴权）、React Query 缓存，并希望生成代码通过 strict 编译、被 gateway 自己的 query 解析器验证。

若要把优势变成可对外讲的卖点，建议：

1. 把 `conformance/`（生成 query → `runtime.PopulateQueryParameters` 解码）与 `make typecheck` 作为 CI 门禁公开展示；
2. 修掉 §5 的四个缺陷后，做一份与参考实现的差分测试：同一份 proto 双生成，断言 URL、method、body、返回类型与 JSON 形态，用数据证明"语义更准"。

---

## 附：证据索引

| 结论 | 参考实现证据 | 本项目证据 |
|---|---|---|
| 默认 `@ts-nocheck` | `generator/template.go:69-72` | `Makefile` `typecheck`；生成文件无 `@ts-nocheck` |
| `bytes` → Uint8Array | `generator/template.go:563-577` | `internal/typeref/typeref.go:143-145` |
| 零值 query 被丢弃 | `generator/template.go:358-365` | `CONTRACT.md` "Presence" |
| map query 用点号 | `generator/template.go:375-404` | `example/.../bookstore_api.ts` 的 `labels[key]` |
| 路径不编码 | `generator/template.go:467-503` | `example/.../bookstore_api.ts` 的 `encodeURIComponent` |
| 字段 body 用 `req["a.b"]` | `generator/template.go:506-517` | IR 的 `Body` 路径渲染 |
| 不处理 `response_body` | `registry/service.go:109-124` | `internal/ir/build.go:319-327` |
| 不处理 `additional_bindings` | `registry/service.go:78-133` | `internal/ir/build.go:306-349` |
| 无注解默认 POST | `registry/service.go:98-106` | `internal/ir/build.go:296-304` |
| import 依赖 cwd/`os.Stat` | `registry/registry.go:245-323` | `internal/contract/file.go:79-109` |
| 错误 panic | `main.go:16-61` | `internal/plugin/run.go:28-55` |
| 旧依赖 | `go.mod` | `go.mod` |
| streaming 支持 | `generator/template.go:233-318` | v1 `SkipReason` |
| proto3 optional | 未设置 `SupportedFeatures` | `internal/plugin/run.go:38` |
