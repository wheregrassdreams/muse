# 搜索后端：Tantivy 与纯 Go 回退

`native/search` 有两个可互换的后端，由构建标签选择。共享层（manifest、脏标记、目录锁、批量提交策略、overlay、字面量扫描、reconcile 差异计算、排序与片段）完全一致；后端只负责词项索引、schema 与查询。

| 后端 | 构建 | 索引目录 | 定位 |
| --- | --- | --- | --- |
| Tantivy | `-tags tantivy` | `tantivy/` | 优先实现，性能与排序基准以它为准 |
| bleve v2 | 默认（无标签） | `bleve-v1/` | 纯 Go 回退，保可移植性 |

## bleve 是回退，不是并行实现

bleve 后端的定位写在这里，避免以后误读：

- **不承诺优先维护。** 新查询语义、schema 字段和索引优化先落在 Tantivy 上；bleve 跟随契约，不跟随性能。
- **不承诺性能对等。** 没有基准数据，也不打算用 bleve 去追 `docs/tantivy-search.md` 里的数字；索引更大、常驻内存更高。
- **不承诺打分一致。** 字段权重沿用（标题 > 路径 > 元数据 > 正文），但排序曲线与 Tantivy 不同，同一查询的前几名顺序可能不一样。行为契约由 `native/search` 的测试保证，不是由分数保证。
- **目录名带 schema 版本**（`bleve-v1`）：改 mapping 就换目录，旧索引按既有 quarantine 策略重建，不会打开字段不匹配的旧索引。

## 什么时候用哪个

默认构建就是 bleve，因此 `CGO_ENABLED=0` 可以在任何机器上产出任意平台的二进制，不需要 C 工具链：

```sh
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -C native -o ../out/Muse.exe ./cmd/muse-native
```

这也是交叉编译（例如在 WSL/Linux 上产出 Windows 产物）唯一不依赖 mingw/CRT 对齐的路径。

需要 Tantivy 的召回质量或性能时，用标签构建并准备 CGO 环境（Linux 需要 `CC=musl-gcc`，见 `scripts/go.sh` 与 `docs/tantivy-search.md`）：

```sh
sh scripts/go.sh -C native build -tags tantivy -o ../out/Muse ./cmd/muse-native
go test -C native -tags tantivy ./search/...
```

两个后端共用一个 manifest。切换后端时索引目录不同，打开时会判定数据缺失并重建，笔记不会被改写。

## 已知差异

- 字面量搜索（`Literal`）不依赖词项索引，两个后端走同一套扫描实现，行为一致。
- bleve 的短语语义用「所有词项必须命中」近似 Tantivy 的 PhrasePrefix；前缀召回由 edge-ngram 字段承担。
- 中文单字/双字召回在两边都用 Han-only 文本的 1..2 元 ngram 实现。
- 索引体积与内存占用，bleve 明显更高；具体数字未测，也不作为验收条件。
