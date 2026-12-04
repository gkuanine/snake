# Changelog

## v1.1.1

- 构建和读取参数时复制 `[]byte`，避免调用方与 builder 意外共享底层数组。
- 明确查询、更新、删除 builder 不支持跨 goroutine 共享，并补充并发读取、重复构建和循环 UNION 用例。
- 增加 SELECT 与 UNION ALL 的 `-benchmem` 基准。

## v1.1.0

- 新增 `Union` 和 `UnionAll`，支持合并 SELECT 分支并按分支顺序绑定参数。
- UNION 根查询的 `Order`、`Limit`、`Offset` 用于排序和分页合并后的结果。
- 增加 UNION 的使用示例、重复行语义和参数安全说明。

## v1.0.0

- 为公开构造器、方法和 SQL 辅助函数补充中文说明，并新增独立的 [SQL 安全使用说明](SQL_SECURITY.md)。
- `LeftJoin` 支持使用 `?` 和参数列表绑定 ON 条件中的值；普通的两个字符串调用保持不变。
- 移除 `LeftJoinOn`；原调用迁移为 `LeftJoin(table, condition, args...)`。
- 为 SELECT 构造器新增 `From()`；原 `Table()` 保留为兼容别名。
- `LeftJoin` 参数类型由 `...string` 调整为 `...interface{}`。`[]string...` 展开调用和依赖 `func(...string)` 的方法类型需要迁移，详见 SQL 安全使用说明中的迁移部分。

## v0.0.14

- Add `LeftJoinOnWhere` for parameterized filters inside a LEFT JOIN `ON` clause.
- Let `LeftJoinOn` bind arguments in its `ON` expression.
- Keep JOIN parameters ordered before outer WHERE parameters.

## v0.0.13

- Add `BuildSqlE` methods that return validation errors while preserving the existing `BuildSql` fluent methods.
- Keep direct `Limit` and `Offset` calls compatible with both `int` and `int64` values.
- Support the existing `LeftJoin(table, onCondition)` usage and add explicit `LeftJoinOn`.
- Sort map keys for stable SQL and parameter ordering, support `database/sql` parameter types, and expand slice values for `IN`.
- Generate valid comma-separated UPDATE assignments and reset SQL/argument state on every build.
- Reject empty UPDATE/DELETE conditions. Full-table deletes require explicit `AllowAllRows` and a positive `MaxRows` cap.
- Add a Go module file and replace stale README examples with GORM and go-zero `sqlx` usage.

`MaxRows` generates MySQL-style `DELETE ... LIMIT n`. It caps each statement; coordinating a global cap across concurrent statements remains the caller's responsibility.
