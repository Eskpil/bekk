package schema

type Category struct {
	ID            string `json:"id"`
	Slug          string `json:"slug" gorm:"index"`
	PrettyName    string `json:"pretty_name"`
	SubSlug       string `json:"sub_slug" gorm:"index"`
	SubPrettyName string `json:"sub_pretty_name"`
}
