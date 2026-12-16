# gorules-demo

演示自定义文件数据源、CSV 解码器、规则函数、内存存储与文件 Output，无需 Kafka 或 Redis。需要 Go 1.26+。

```bash
go run .
```

浏览器打开 http://127.0.0.1:8080/ 上传 CSV 并查看命中结果；Prometheus 指标位于 `/metrics`。

```bash
curl -F 'file=@data.csv' http://127.0.0.1:8080/upload
# 返回任务 ID；定时查询提交状态与已写入文件的结果：
curl http://127.0.0.1:8080/jobs/<任务ID>
```

数据源逐行调用引擎 `ASyncCalculate`，规则命中后由注册的文件 Output 追加到 `results.jsonl`。页面按任务 ID 定时读取结果。`submitted` 仅表示全部数据已提交给引擎，**不代表处理完成**；无结果可能是尚未处理或没有命中。错误文件可能已有部分数据提交。任务状态存于内存，进程退出丢失，最多保留 100 个。

规则及输出字段在 `rules.toml` 中配置，页面支持编辑、检查和提交；提交后保存并重新加载规则。检查接口为 `POST /rules/validate`，提交接口为 `PUT /rules/source`，请求体为 TOML 文本。在途数据可能使用更新前或更新后的配置；每条规则的 `data` 必须包含 `_task_id`，以便页面关联结果。规则当前只能发送到 `file` 输出。

可在 TOML 中使用 `[[mappings]]` 配置输入字段映射，使用 `[[savers]]` 配置存储写入：参见 `examples/mapping-and-saver/`。配置了映射后，只保留列出的字段；未配置映射时保留全部字段。Saver 可通过 `res_data_key` 将执行结果交给后续规则。内存存储在规则更新时不会清空，重启服务后清空。

CSV 第一行是表头，默认规则读取 `user_id` 和 `risk_level`；单行上限 1 MiB，上传请求上限 8 MiB，不支持跨行字段。服务只监听本机，没有身份认证，仅用于演示。
