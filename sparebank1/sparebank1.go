package sparebank1

import "net/http"

type Opt func(*http.Request)

func WithAccessToken(token string) Opt {
	return func(r *http.Request) {
		r.Header.Set("Authorization", "Bearer "+token)
	}
}

func DoReq(req *http.Request, opts ...Opt) (*http.Response, error) {
	for _, opt := range opts {
		opt(req)
	}

	return http.DefaultClient.Do(req)
}
