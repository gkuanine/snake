# Changelog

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
