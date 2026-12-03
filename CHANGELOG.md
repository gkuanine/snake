# Changelog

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
