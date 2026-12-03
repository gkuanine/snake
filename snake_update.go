package snake

import (
	"fmt"
	"strings"
)

type UpdateSnake struct {
	table      string
	field      map[string]interface{}
	where      map[string]interface{}
	lastSql    string
	lastParams []interface{}
	isBuild    bool
}

func NewUpdateSnake() *UpdateSnake {
	return &UpdateSnake{}
}

func (p *UpdateSnake) Table(table string) *UpdateSnake {
	p.table = table
	return p
}

func (p *UpdateSnake) Update(field map[string]interface{}) *UpdateSnake {
	p.field = field
	return p
}

func (p *UpdateSnake) Where(where map[string]interface{}) *UpdateSnake {
	p.where = where
	return p
}

// BuildSql preserves the original fluent API. New code can use BuildSqlE to
// handle invalid builder state without a panic.
func (p *UpdateSnake) BuildSql() *UpdateSnake {
	update, err := p.BuildSqlE()
	if err != nil {
		panic(err)
	}
	return update
}

// BuildSqlE builds the UPDATE statement and returns validation errors.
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

func (p *UpdateSnake) GetSql() string {
	if !p.isBuild {
		panic("sql not build; call BuildSql or BuildSqlE first")
	}
	return p.lastSql
}

func (p *UpdateSnake) GetSqlParams() []interface{} {
	if !p.isBuild {
		panic("sql not build; call BuildSql or BuildSqlE first")
	}
	return append([]interface{}(nil), p.lastParams...)
}
