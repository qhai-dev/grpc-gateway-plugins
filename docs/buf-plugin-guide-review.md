# 对照 Buf 官方插件指南的设计评审：protoc-gen-grpc-gateway-typescript

> 评审对象：`protoc-gen-grpc-gateway-typescript`（以及它在 `internal/plugin`、`internal/request`、`internal/ir` 中的公共实现）。
> 对照基准：[The missing guide to Protobuf plugins](https://buf.build/blog/missing-guide-to-protobuf-plugins)（Buf Blog，2026-11-30，Kevin McDonald）。
> 目的：找出与官方插件协议/最佳实践不一致、或存在隐藏缺陷、需要改进的地方，并给出可执行的修复方向。

---

## 0. 结论

整体设计方向是对的：基于 descriptor/protoreflect（而非裸 `FileDescriptorProto`）、输出确定性、WKT 内联、`SkipProto`、strict TypeScript 验收，这些都和 Buf 的推荐一致。

但对照 blog 与源码后，有 **4 个高优先级问题**（其中 3 个会静默产生错误结果或静默忽略配置），以及若干中低优先级问题：

| # | 严重度 | 问题 | 位置 |
|---|---|---|---|
| 1 | 高 | IR 按 proto package 索引文件，同 package 多文件互相覆盖，类型指向错误的 proto | `internal/ir/build.go:57-81` |
| 2 | 高 | `M<proto>=<module>` 被 protogen 吞掉，文档承诺的外部类型映射实际失效 | `internal/params/params.go:37-42` |
| 3 | 高 | `empty_files=skip` 只解析/校验，从未实现 | `internal/contract/options.go:66,104`（无消费者） |
| 4 | 中 | Protobuf Editions 未声明，edition proto 直接生成失败 | `internal/plugin/run.go:38` |
| 5 | 中 | 用户/校验错误走 `exit 1`，不符合 blog 推荐的错误协议 | `internal/plugin/run.go:46-51` |
| 6 | 中 | 用 protogen 生成非 Go 代码，引入 3 套 workaround | `internal/request/prepare.go`、`cmd/.../main.go:54` |
| 7 | 中 | types 插件解析了全部 service/HTTP 注解，制造无关失败面 | `internal/ir/build.go:84-89` |
| 8 | 低 | 未知 enum 渲染成 `null` 而非 `unknown` | `internal/typeref/typeref.go:183-186` |
| 9 | 低 | 死代码、别名碰撞、测试盲区 | 见 §9 |

---

## 1. Blog 中与本项目直接相关的结论

1. **插件协议**：Buf 向 stdin 写 `CodeGeneratorRequest`，从 stdout 读 `CodeGeneratorResponse`，stderr 用于日志。stdout 上除二进制响应外的任何输出都会破坏插件运行。
2. **参数**：插件没有命令行 flag，选项通过 `CodeGeneratorRequest.parameter`（逗号连接）传入。
3. **错误语义**：请求本身无法解码 → stderr + `exit 1`；**用户输入/校验错误 → 把信息写入 `CodeGeneratorResponse.error` 并 `exit 0`**，Buf 才会按用户错误格式化展示，而不是当作插件崩溃。
4. **Editions**：必须声明 `SupportedFeatures` 含 `FEATURE_SUPPORTS_EDITIONS`，并设置 `MinimumEdition`/`MaximumEdition`；缺少声明时，遇到 edition 文件**逐文件失败**。而 `protoreflect` 已解析好 edition 的 feature，实现上几乎免费。
5. **库的选择**：非 Go 生成器应使用 `github.com/bufbuild/protoplugin`（不绑定 Go codegen 的 `go_package`）；只有生成 Go 时才用 `protogen`。`protogen` 要求请求中每个 proto 都有 Go import path。
6. **描述符**：优先用 `protodesc`/`protoreflect`，而不是自己遍历裸 `FileDescriptorProto`。
7. **map 的坑**：`field.Message()` 对 map 字段返回隐藏的 entry 消息，应先判断 `IsMap()`/`IsList()`。
8. **Buf 默认按目录调用本地插件**（`file_to_generate` 只含该目录文件）；需要跨文件合并输出的插件才设置 `strategy: all`。

---

## 2. 高优先级问题

### 2.1 IR 按 package 索引文件，同 package 多文件互相覆盖

```go
// internal/ir/build.go:57-65
files := make(map[protoreflect.FullName]*File, len(gen.Files))
for _, f := range gen.Files {
    file := &File{...}
    files[f.Desc.Package()] = file   // key 是 package，不是文件路径
    ...
}
for _, f := range gen.Files {
    file := files[f.Desc.Package()]  // 同 package 的所有文件拿到同一个 *File
    ...
    b.indexMessage(m, file, nil)
}
```

同一个 proto package 分布在多个文件里非常常见（`google.type` 的 `money.proto`/`date.proto`、`google.api`、业务侧把 `user.v1` 拆成多个文件）。此时后一个文件覆盖前一个，所有 `Message.File` / `Enum.File` 都指向同一个 `*File`，跨文件引用时 `TypesImportPath` 用的是错误的 `ProtoPath`：

- 生成指向错误文件（甚至自身）的 import → TypeScript 编译失败；
- 或者静默生成一个不导出该类型的 import。

现有 fixture 每个 package 只有一个文件，测试完全没覆盖到。

**修复**：`files` 以 `f.Desc.Path()`（proto 路径）为 key，pass 2 同样按路径取；同时删除只写不读的 `IR.Request`（`internal/ir/model.go:19`，在 `build.go:53` 赋值后无人使用）。补一个"同 package 两个文件互相引用"的 fixture。

### 2.2 `M<proto>=<module>` 被 protogen 吞掉

项目把它当作 protoc-gen-go 同款参数：

```go
// internal/params/params.go:37-42
if len(name) > 1 && name[0] == 'M' {
    _, err := p.contract.Set(name, value)   // 期望写入 contract.ModuleMap
    return err
}
```

但 `plugin.Run` 把它作为 `protogen.Options.ParamFunc` 传入，而 protogen 的解析循环在调用 ParamFunc **之前**就截获了所有 `M` 开头的参数：

```go
// google.golang.org/protobuf/compiler/protogen/protogen.go:229-239
default:
    if param[0] == 'M' {
        impPath, pkgName := splitImportPathAndPackageName(value)
        ...
        continue        // ParamFunc 永远看不到 M 参数
    }
    if opts.ParamFunc != nil { ... }
```

后果：真实 `buf generate` / `protoc` 下 `contract.ModuleMap` **永远为空**，`TypesImportPath` 中 `if module, mapped := o.ModuleMap[targetProto]; mapped` 永远不成立。`CONTRACT.md:57`、`docs/v1.md:1505` 承诺的 `M<proto>=<module>` 是失效功能，而且失败是静默的（会生成一个不存在的相对 import）。

`internal/contract/file_test.go:89` 的 `TestModuleMapBeatsRelativePath` 因为直接设置 `o.ModuleMap[...]` 而通过——典型的单元测试掩盖集成缺陷。

**修复**：在 `protogen.Options.New` 之前，从**原始** `req.GetParameter()` 中先把用户传入的 `M` 解析进 `contract.Options`，再交给 protogen。注意不要解析 `request.Prepare` 追加的合成 `M`（否则会把 `grpcgateway.typescript/xxx` 当成外部模块映射写进 `ModuleMap`）。根本解法是迁到 `protoplugin`（见 §3.2），它把 `request.Parameter()` 原样提供。

### 2.3 `empty_files=skip` 未实现

`empty_files` 在 `internal/contract/options.go:66` 被接受、`:104` 被校验，但全仓库没有生成路径读取它：

- `cmd/protoc-gen-grpc-gateway-typescript/main.go:36-45` 对每个 `model.Files` 无条件 `NewGeneratedFile`；
- `internal/gen/types.go:93` 对空文件也只写 header。

`CONTRACT.md:93` 与 `docs/v1.md:200` 都要求 `emit|skip`（Bazel 用 `emit`，Buf 用户可用 `skip`）。现在传 `skip` 等于没传，属于"接受但静默忽略"的参数——正是 `internal/params/params.go` 注释里说要避免的问题。

**修复**：生成前判断 `EmptyFiles == "skip"` 且该文件没有任何 message/enum 声明则跳过；补 golden 测试。

---

## 3. 中优先级问题

### 3.1 未声明 Protobuf Editions 支持

```go
// internal/plugin/run.go:38
gen.SupportedFeatures = uint64(pluginpb.CodeGeneratorResponse_FEATURE_PROTO3_OPTIONAL)
```

只声明了 proto3 optional，没有 `FEATURE_SUPPORTS_EDITIONS`，也没设置 `SupportedEditionsMinimum/Maximum`。blog 明确指出：缺少 editions 声明时，遇到 edition 文件会**逐文件报错失败**。`docs/v1.md:1807` 虽把 editions 列为 v1 非目标，但：

- `protogen`/`protoreflect` 已经解析好 edition 的 presence 等 feature，字段生成逻辑几乎不用改；
- 不声明意味着下游任何人把某个 proto 改成 `edition = "2023"` 就会同时打断三个插件；
- protogen v1.36.3 已提供 `SupportedEditionsMinimum/Maximum`（`protogen.go:113-114`）。

**建议**：

```go
gen.SupportedFeatures = uint64(
    pluginpb.CodeGeneratorResponse_FEATURE_PROTO3_OPTIONAL |
        pluginpb.CodeGeneratorResponse_FEATURE_SUPPORTS_EDITIONS)
gen.SupportedEditionsMinimum = descriptorpb.Edition_EDITION_PROTO2
gen.SupportedEditionsMaximum = descriptorpb.Edition_EDITION_2024
```

并补一个 `edition = "2023"` 的 fixture。若确实决定不支持，也应显式声明 min/max 并给出清晰错误，而不是让 Buf 抛出 "does not support feature supports editions"。

### 3.2 用 protogen 生成非 Go 代码，引入三套 workaround

blog 原话：`protoplugin` 与 `protogen` 的区别就是"不绑定 Go 代码生成，输入 proto 不需要 Go import path"。本项目为此付出：

1. `internal/request/prepare.go`：给每个没有 `go_package` 的 proto 合成假 import path；
2. `cmd/.../main.go:54` 的 `goImportPath()` 假路径；
3. `M` 参数与 protogen 的冲突（§2.2）。

这些在 `protoplugin` 下全部消失：`protoplugin.Main` + `HandlerFunc` + `ResponseWriter.AddFile/SetFeatureSupportsEditions`，参数用 `request.Parameter()` 原样解析，输出路径由库校验。三个插件目前各自复制了近似的 `plugin/run.go`，迁移后也可顺势收敛。

**建议**：评估迁移到 `github.com/bufbuild/protoplugin`。这是结构性改进；若短期不动，至少先按 §2.2 修复 `M` 参数。

### 3.3 types 插件解析了用不到的 service/HTTP 信息

`cmd/.../main.go:30` 用空 `ir.BuildOptions{}` 建 IR，但 `ir.Build` 对每个生成文件都会 `resolveServices`（`build.go:84-89`），进而对每个 method 调 `httprule.Rules` 解析 `google.api.http`。而 `internal/gen/types.go` 与 `internal/typeref` **完全不读** `Services`/`Bindings`/`QueryFields`。

问题在于：

- 纯类型生成会被无关的 HTTP 注解错误拖垮（例如某方法注解格式非法）；
- 白白解析一遍所有规则；
- types 插件没有 `strict_http`/`streaming` 参数，错误行为和 axios/react-query 不一致。

**修复**：给 `BuildOptions` 加 `SkipServices bool`（types 插件置 true），或把 IR 拆成 `TypesIR` 与 `HTTPIR`。

### 3.4 错误处理不符合推荐协议

```go
// internal/plugin/run.go:46-51
resp := gen.Response()
if resp.GetError() != "" {
    fail(fmt.Errorf("%s", resp.GetError()))   // exit 1
}
```

blog "Returning errors" 一节：`run()` 自身失败（stdin 读取/反序列化）才 `exit 1`；**用户参数错误、proto 缺少必需注解这类输入错误，应该把信息放进 `resp.Error` 并 `exit 0`**。现在的实现会把所有校验错误伪装成崩溃，Buf 显示 "plugin exited with status 1"，CI 日志更难定位。

**修复**：`fail()` 只用于 read/unmarshal/marshal/IO 失败；`contract.Validate()`、`pluginOpts.Validate()`、`generate()` 返回的错误一律写入 `resp.Error` 后正常写 stdout 并退出 0。

---

## 4. 低优先级问题

### 4.1 未知 enum 渲染成 `null`

```go
// internal/typeref/typeref.go:183-186
func (r *Renderer) enum(e *ir.Enum) string {
    if e == nil || ir.IsNullValue(e.FullName) {
        return "null"
    }
```

"查找失败（nil）"和"`google.protobuf.NullValue`"被合并为同一个 `null`。查找失败应渲染 `unknown`（或直接报错），否则会生成看似合法、但语义错误的类型。拆成两个判断即可。

### 4.2 死代码与别名碰撞

- `params.Apply`（`internal/params/params.go:68`）全仓库无调用；
- `ir.IR.Request`（`internal/ir/model.go:19`）只写不读；
- `ir.Type.MapKey` 在渲染时从未使用；
- `contract.ImportAlias` 把路径折叠成标识符，`a.b/c.proto` 与 `a/b.c.proto` 会得到同名 alias（概率低，建议加去重/断言）；
- `M` 映射假设外部模块导出的类型名与本地 `TSName` 一致，值得在 `CONTRACT.md` 写明。

### 4.3 测试盲区

fixture 全是 proto3、每个 package 单文件；`M` 只在单元层直接改 `ModuleMap` 测；`empty_files`、edition 完全没测。建议补：

1. 直接喂一个带 `parameter` 字符串的 `CodeGeneratorRequest`（覆盖 `M` 解析路径）；
2. 同 package 双文件互相引用；
3. 空 proto + `empty_files=skip`；
4. 一个 `edition = "2023"` 的 fixture。

---

## 5. 做得对、值得保留的部分

- 用 `protogen`/`protoreflect` 解析描述符，而非裸 `FileDescriptorProto`——符合 blog 的 protoreflect 一节。
- 先判 `IsMap()`/`IsList()` 再取 `Message()`，避开 map entry 的坑。
- WKT 内联 + `SkipProto`，`include_imports` 下不会产出 `timestamp_type.ts`。
- 输出确定性：固定 header、import 按 module 排序、无时间戳/绝对路径。
- `SupportedFeatures` 至少声明了 `FEATURE_PROTO3_OPTIONAL`。
- golden 测试、`buf generate` 与 `protoc` 逐字节一致、strict TypeScript 编译。

---

## 6. 建议的修复顺序

1. **§2.1 按路径索引** + **§2.2 M 参数解析** + **§2.3 empty_files**：都是"静默产生错误输出/静默忽略配置"，改动小、收益最大。
2. **§3.4 错误协议** + **§3.1 Editions**：协议正确性与前向兼容，改动也小。
3. **§3.3 解耦 service 解析**：减少无关失败面。
4. **§3.2 迁移 protoplugin**：一次性移除 `prepare.go`/`goImportPath`/`M` 冲突。
5. 补 §4.3 的集成测试，把上述行为锁住。

---

## 附：证据索引

| 结论 | 本地证据 |
|---|---|
| 只声明 proto3 optional | `internal/plugin/run.go:38` |
| 错误走 exit 1 | `internal/plugin/run.go:46-51` |
| 按 package 索引 | `internal/ir/build.go:57-65,73-81` |
| types 插件也解析 service | `internal/ir/build.go:84-89` |
| `M` 路由 | `internal/params/params.go:37-42` |
| `ModuleMap` 消费点 | `internal/contract/file.go:43-47` |
| `M` 单元测试直接赋值 | `internal/contract/file_test.go:89-92` |
| `empty_files` 无消费者 | `internal/contract/options.go:66-67,104-108` |
| protogen 吞 M | `protogen.go:229-239`（google.golang.org/protobuf v1.36.3） |
| Editions 字段存在 | `protogen.go:113-114` |
| 合成 go_package | `internal/request/prepare.go:22-53` |
| 未知 enum → null | `internal/typeref/typeref.go:183-186` |
| 无条件生成文件 | `cmd/protoc-gen-grpc-gateway-typescript/main.go:36-45` |
