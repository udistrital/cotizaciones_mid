package main

import (
	"context"
	"os"
	"strings"

	_ "github.com/udistrital/cotizaciones_mid/routers"

	beego "github.com/beego/beego/v2/server/web"
	beecontext "github.com/beego/beego/v2/server/web/context"
	"github.com/beego/beego/v2/server/web/filter/cors"
)

func main() {
	configurarCORS()
	configurarPropagacionAuthorization()
	if beego.BConfig.RunMode == "dev" {
		beego.BConfig.WebConfig.DirectoryIndex = true
		beego.BConfig.WebConfig.StaticDir["/swagger"] = "swagger"
	}
	beego.Run()
}

func configurarPropagacionAuthorization() {
	beego.InsertFilter("*", beego.BeforeExec, func(ctx *beecontext.Context) {
		authorization := strings.TrimSpace(ctx.Request.Header.Get("Authorization"))
		if authorization == "" {
			return
		}
		requestContext := context.WithValue(ctx.Request.Context(), "Authorization", authorization)
		ctx.Request = ctx.Request.WithContext(requestContext)
	})
}

func configurarCORS() {
	origins := make([]string, 0)
	if configured := strings.TrimSpace(os.Getenv("CORS_ALLOWED_ORIGINS")); configured != "" {
		for _, origin := range strings.Split(configured, ",") {
			if origin = strings.TrimSpace(origin); origin != "" {
				origins = append(origins, origin)
			}
		}
	}
	if len(origins) == 0 {
		if beego.BConfig.RunMode == "dev" {
			origins = []string{
				"http://localhost:4200",
				"http://127.0.0.1:4200",
				"http://localhost:4204",
				"http://127.0.0.1:4204",
			}
		}
	}

	beego.InsertFilter("*", beego.BeforeRouter, cors.Allow(&cors.Options{
		AllowOrigins: origins,
		AllowMethods: []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders: []string{
			"Origin", "Accept", "Content-Type", "Authorization",
			"User-Agent", "X-Requested-With", "X-CSRFToken", "X-XSRF-TOKEN",
		},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
	}))
}
