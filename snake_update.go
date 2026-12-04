package snake

import (
	"fmt"
	"strings"
)

// UpdateSnake 通过链式 API 构造带参数的 UPDATE 语句。构造器有可变状态，不支持多个 goroutine 共享；每次更新应创建独立实例。
type UpdateSnake struct {
	table      string
	field      map[string]interface{}
	where      map[string]interface{}
	lastSql    string
	lastParams []interface{}
	isBuild    bool
}

// NewUpdateSnake 创建一个空的 UPDATE 语句构造器。
func NewUpdateSnake() *UpdateSnake {
	return &UpdateSnake{}
}

// Table 设置要更新的表。表表达式会直接拼入 SQL，不能传入不可信内容。
func (p *UpdateSnake) Table(table string) *UpdateSnake {
	p.table = table
	return p
}

// Update 设置 SET 子句中的字段和值。字段名会直接拼入 SQL，不能使用不可信输入；字段值会作为绑定参数。
func (p *UpdateSnake) Update(field map[string]interface{}) *UpdateSnake {
	p.field = field
	return p
}

// Where 设置 UPDATE 的 AND 条件。构建语句时至少需要一个条件，map key 遵循 BuildAndOrWhere 的格式。
func (p *UpdateSnake) Where(where map[string]interface{}) *UpdateSnake {
	p.where = where
	return p
}

// BuildSql 构建 UPDATE 语句并返回构造器，保留旧链式 API；语句无效时会 panic。需要处理构建错误时请使用 BuildSqlE。
func (p *UpdateSnake) BuildSql() *UpdateSnake {
	update, err := p.BuildSqlE()
	if err != nil {
		panic(err)
	}
	return update
}

// BuildSqlE 构建 UPDATE 语句；参数或条件无效时返回错误，不会 panic。
func (p *UpdateSnake) BuildSqlE() (*UpdateSnake, error) {
	p.isBuild = false
	p.lastSql = ""
	p.lastParams = nil
	if strings.TrimSpace(p.table) == "" {
		return nil, fmt.Errorf("update table cannot be empty")
	}

	fieldSQL, fieldParams, err := BuildUpdateField(p.field)
	if err != nil {
		return nil, err
	}
	if len(p.where) == 0 {
		return nil, fmt.Errorf("UPDATE requires at least one WHERE condition")
	}
	whereSQL, whereParams, err := BuildAndOrWhere(p.where, "and")
	if err != nil {
		return nil, err
	}

	p.lastSql = "update " + p.table + " set " + fieldSQL + " where " + whereSQL
	p.lastParams = append([]interface{}(nil), fieldParams...)
	p.lastParams = append(p.lastParams, whereParams...)
	p.isBuild = true
	return p, nil
}

// GetSql 返回最近一次成功构建的 SQL。BuildSql 或 BuildSqlE 尚未成功时会 panic。
func (p *UpdateSnake) GetSql() string {
	if !p.isBuild {
		panic("sql not build; call BuildSql or BuildSqlE first")
	}
	return p.lastSql
}

// GetSqlParams 返回最近一次成功构建的绑定参数副本，并复制其中的 []byte 值。BuildSql 或 BuildSqlE 尚未成功时会 panic。
func (p *UpdateSnake) GetSqlParams() []interface{} {
	if !p.isBuild {
		panic("sql not build; call BuildSql or BuildSqlE first")
	}
	return copySQLParams(p.lastParams)
}
