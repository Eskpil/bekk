package bekk

import (
	"fmt"
	"net/http"

	"bekk/config"
)

type AuthResponse struct {
	Clients []config.OauthConfig
}

func (b *Bekk) Auth(w http.ResponseWriter, r *http.Request) {
	err := Templates.ExecuteTemplate(w, "auth", AuthResponse{
		Clients: b.cfg.OauthClients,
	})
	if err != nil {
		fmt.Println(err)
		b.writeError(w, http.StatusInternalServerError, err)
		return
	}
}
