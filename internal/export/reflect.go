package export

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"
)

var timeType = reflect.TypeOf(time.Time{})

func structCSVHeader(value any) []string {
	structType := reflect.Indirect(reflect.ValueOf(value)).Type()
	headers := make([]string, 0, structType.NumField())
	for i := 0; i < structType.NumField(); i++ {
		name := csvName(structType.Field(i))
		if name == "" {
			continue
		}
		headers = append(headers, name)
	}
	return headers
}

func structCSVRow(value any) []string {
	structValue := reflect.Indirect(reflect.ValueOf(value))
	structType := structValue.Type()
	row := make([]string, 0, structType.NumField())
	for i := 0; i < structType.NumField(); i++ {
		if csvName(structType.Field(i)) == "" {
			continue
		}
		row = append(row, fieldToString(structValue.Field(i)))
	}
	return row
}

// csvName is "" for a field without a csv tag or tagged "-", so the header and every row skip the same fields.
func csvName(field reflect.StructField) string {
	tag, ok := field.Tag.Lookup("csv")
	if !ok || tag == "-" {
		return ""
	}
	name, _, _ := strings.Cut(tag, ",")
	return name
}

func fieldToString(value reflect.Value) string {
	if value.Type() == timeType {
		timestamp, _ := value.Interface().(time.Time)
		return formatTime(timestamp)
	}
	switch value.Kind() {
	case reflect.String:
		return value.String()
	case reflect.Bool:
		return strconv.FormatBool(value.Bool())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(value.Int(), 10)
	default:
		return fmt.Sprintf("%v", value.Interface())
	}
}

func formatTime(timestamp time.Time) string {
	if timestamp.IsZero() {
		return ""
	}
	return timestamp.Format(time.RFC3339)
}
