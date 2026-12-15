package user

import (
	"net/http"

	"github.com/nekoimi/get-magnet/internal/pkg/request"
	"github.com/nekoimi/get-magnet/internal/pkg/respond"
)

// Me 获取当前登录用户信息
func Me(w http.ResponseWriter, r *http.Request) {
	u, ok := request.JwtUser(w, r)
	if !ok {
		return
	}

	respond.Ok(w, u)
}
