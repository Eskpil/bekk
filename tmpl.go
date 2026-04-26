package bekk

import (
	"encoding/json"
	"math"
	"text/template"
)

var funcMap = template.FuncMap{
	"round": func(val float64, precision int) float64 {
		ratio := math.Pow(10, float64(precision))
		return math.Round(val*ratio) / ratio
	},
	"sub": func(a, b float64) float64 {
		return a - b
	},
	"add": func(a, b float64) float64 {
		return a + b
	},
	"abs": math.Abs,
	"div": func(a, b float64) float64 {
		if b == 0 {
			return 0
		}
		return a / b
	},
	"mul": func(a, b float64) float64 {
		return a * b
	},
	"prettyjsonstring": func(v string) (string, error) {
		var obj any

		// Step 1: parse the JSON string
		if err := json.Unmarshal([]byte(v), &obj); err != nil {
			return "", err
		}

		// Step 2: pretty-print it like jq
		b, err := json.MarshalIndent(obj, "", "  ")
		if err != nil {
			return "", err
		}

		return string(b), nil
	},
}

var Templates = template.Must(template.New("").
	Funcs(funcMap).
	ParseFiles(
		"ui/dashboard.tmpl",
		"ui/accounts.tmpl",
		"ui/transactions.tmpl",
		"ui/recategorize.tmpl",
		"ui/create-budget.tmpl",
		"ui/budget.tmpl",
		"ui/add-post.tmpl",
		"ui/budget-post.tmpl",
		"ui/auth.tmpl",
		"ui/transactions-list.tmpl"))
