# gorules-demo

演示自定义文件数据源、解码器、规则函数和内存存储，无需 Kafka 或 Redis。

```text
main.go                   引擎初始化与同步计算
datasource/file.go        按行读取的文件数据源
decode/csv.go             自定义 CSV 解码器
db/memory.go              自定义内存存储（进程退出后数据丢失）
funcs/risk.go             自定义风控规则函数
data.csv                  示例数据，第一行是字段名
```

需要 Go 1.26 或更高版本：

```bash
go run .
```

文件采用 CSV 格式，第一行是表头，后续每行是一条数据。文件数据源读取原始行，CSV 解码器解析表头和数据行。每条记录必须占一行，暂不支持跨行字段；单行最大 1 MiB。

示例注册 `memory` 存储用于规则输出去重；数据仅保存在当前进程，过期数据在访问时清理。

当前引擎的 `StartSource` 只支持创建内置 Kafka 数据源，不能注入自定义实现。示例因此独立运行自定义数据源，再把解码结果传给 `SyncCalculate`；这不是直接向引擎注册数据源。
