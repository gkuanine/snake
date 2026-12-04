package snake

import (
	"database/sql/driver"
	"fmt"
	"reflect"
	"sort"
	"strings"
)

// RawSQL 表示调用方明确选择直接嵌入 SQL 的表达式。
// 默认应将值作为绑定参数；仅当需要数据库表达式或调用方承担 SQL 注入风险时使用 UnsafeSQL。
type RawSQL string

// UnsafeSQL 显式标记一段不做参数绑定的 SQL 表达式。
// 表达式会原样拼入 SQL，严禁包含来自请求、设备上报或其他不可信来源的内容。
func UnsafeSQL(expression string) RawSQL {
	return RawSQL(expression)
}

// BuildAndOrWhere 根据条件 map 构造 SQL 表达式和绑定参数。andOr 只能是 "and" 或
// "or"；map 的 key 是列名，可选地附带受支持的操作符，普通 value 会作为参数绑定。
// 只有显式使用 UnsafeSQL(value) 时，value 才会作为原始 SQL 表达式嵌入。
// 不要把不可信输入用作 key；调用期间也不要并发修改该 map。
func BuildAndOrWhere(where map[string]interface{}, andOr string) (whereSQL string, vals []interface{}, err error) {
	joiner := strings.ToLower(strings.TrimSpace(andOr))
	if joiner != "and" && joiner != "or" {
		return "", nil, fmt.Errorf("unsupported where linker %q", andOr)
	}
	if len(where) == 0 {
		return "", nil, fmt.Errorf("where conditions cannot be empty")
	}

	keys := make([]string, 0, len(where))
	for key := range where {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	conditions := make([]string, 0, len(keys))
	for _, rawKey := range keys {
		parts := strings.Fields(rawKey)
		if len(parts) == 0 || len(parts) > 2 {
			return "", nil, fmt.Errorf("invalid query condition %q", rawKey)
		}

		column := parts[0]
		value := where[rawKey]
		if len(parts) == 1 {
			if nullValue, ok := value.(NullType); ok {
				switch nullValue {
				case IsNull:
					conditions = append(conditions, column+" IS NULL")
				case IsNotNull:
					conditions = append(conditions, column+" IS NOT NULL")
				default:
					return "", nil, fmt.Errorf("invalid null condition for %q", column)
				}
				continue
			}
			parts = append(parts, "=")
		}

		operator := strings.ToLower(parts[1])
		if _, ok := value.(NullType); ok {
			return "", nil, fmt.Errorf("use a column-only condition for NULL checks: %q", rawKey)
		}

		switch operator {
		case "=", "!=", "<>", ">", ">=", "<", "<=", "like":
			if raw, ok := value.(RawSQL); ok {
				expression := strings.TrimSpace(string(raw))
				if expression == "" {
					return "", nil, fmt.Errorf("raw SQL expression for %q cannot be empty", rawKey)
				}
				conditions = append(conditions, column+" "+operator+" "+expression)
				continue
			}
			converted, convertErr := convertSQLValue(value)
			if convertErr != nil {
				return "", nil, fmt.Errorf("invalid value for %q: %w", rawKey, convertErr)
			}
			conditions = append(conditions, column+" "+operator+" ?")
			vals = append(vals, converted)
		case "in":
			condition, args, inErr := buildInCondition(column, value)
			if inErr != nil {
				return "", nil, fmt.Errorf("invalid IN condition for %q: %w", rawKey, inErr)
			}
			conditions = append(conditions, condition)
			vals = append(vals, args...)
		default:
			return "", nil, fmt.Errorf("unsupported operator %q in condition %q", parts[1], rawKey)
		}
	}

	return "(" + strings.Join(conditions, " "+joiner+" ") + ")", vals, nil
}

// buildInCondition 构造带参数的 IN 表达式。切片和数组会展开为多个占位符；空切片
// 会生成 IN (NULL)。
func buildInCondition(column string, value interface{}) (string, []interface{}, error) {
	if value == nil {
		return "", nil, fmt.Errorf("value cannot be nil")
	}
	if raw, ok := value.(RawSQL); ok {
		expression := strings.TrimSpace(string(raw))
		if expression == "" {
			return "", nil, fmt.Errorf("raw SQL expression cannot be empty")
		}
		return column + " IN " + expression, nil, nil
	}

	reflected := reflect.ValueOf(value)
	if reflected.Kind() != reflect.Array && reflected.Kind() != reflect.Slice {
		converted, err := convertSQLValue(value)
		if err != nil {
			return "", nil, err
		}
		return column + " IN (?)", []interface{}{converted}, nil
	}
	if bytes, ok := value.([]byte); ok {
		converted, err := convertSQLValue(bytes)
		if err != nil {
			return "", nil, err
		}
		return column + " IN (?)", []interface{}{converted}, nil
	}
	if reflected.Len() == 0 {
		return column + " IN (NULL)", nil, nil
	}

	placeholders := make([]string, 0, reflected.Len())
	values := make([]interface{}, 0, reflected.Len())
	for i := 0; i < reflected.Len(); i++ {
		converted, err := convertSQLValue(reflected.Index(i).Interface())
		if err != nil {
			return "", nil, err
		}
		placeholders = append(placeholders, "?")
		values = append(values, converted)
	}

	return column + " IN (" + strings.Join(placeholders, ", ") + ")", values, nil
}

// convertSQLValue 使用 database/sql 的默认参数转换规则转换 value，供查询绑定参数使用。
func convertSQLValue(value interface{}) (interface{}, error) {
	converted, err := driver.DefaultParameterConverter.ConvertValue(value)
	if err != nil {
		return nil, err
	}
	return copySQLParam(converted), nil
}

// copySQLParam 复制可变的字节参数，避免构造器与调用方共享底层数组。
func copySQLParam(value interface{}) interface{} {
	bytes, ok := value.([]byte)
	if !ok || bytes == nil {
		return value
	}
	copied := make([]byte, len(bytes))
	copy(copied, bytes)
	return copied
}

// copySQLParams 复制参数切片及其中的字节切片值。
func copySQLParams(params []interface{}) []interface{} {
	if params == nil {
		return nil
	}
	copied := make([]interface{}, len(params))
	for i, value := range params {
		copied[i] = copySQLParam(value)
	}
	return copied
}

// BuildUpdateField 根据 field 构造 UPDATE 的 SET 子句和绑定参数。字段名会直接作为
// SQL 片段插入，不要使用不可信输入；IsNull 会被生成为 SQL NULL；普通字段值会绑定参数。
// 只有显式使用 UnsafeSQL(value) 时，字段值才会作为原始 SQL 表达式嵌入。
func BuildUpdateField(field map[string]interface{}) (fieldSQL string, vals []interface{}, err error) {
	if len(field) == 0 {
		return "", nil, fmt.Errorf("update fields cannot be empty")
	}

	keys := make([]string, 0, len(field))
	for key := range field {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	assignments := make([]string, 0, len(keys))
	for _, key := range keys {
		if strings.TrimSpace(key) == "" {
			return "", nil, fmt.Errorf("update field name cannot be empty")
		}
		value := field[key]
		if nullValue, ok := value.(NullType); ok {
			if nullValue != IsNull {
				return "", nil, fmt.Errorf("unsupported NULL update value for %q", key)
			}
			assignments = append(assignments, key+" = NULL")
			continue
		}
		if raw, ok := value.(RawSQL); ok {
			expression := strings.TrimSpace(string(raw))
			if expression == "" {
				return "", nil, fmt.Errorf("raw SQL expression for update field %q cannot be empty", key)
			}
			assignments = append(assignments, key+" = "+expression)
			continue
		}

		converted, convertErr := convertSQLValue(value)
		if convertErr != nil {
			return "", nil, fmt.Errorf("invalid update value for %q: %w", key, convertErr)
		}
		assignments = append(assignments, key+" = ?")
		vals = append(vals, converted)
	}

	return strings.Join(assignments, ", "), vals, nil
}
