package main

type t0 struct{}

func (cache *t0) zz(req *gin.Engine) {
	fetch := req.Group("/v")
	fetch.GET("/x", cache.get)
	fetch.PUT("/y", cache.handler)
}

func (cache *t0) get(p *gin.Context)     { cache.handler(p) }
func (cache *t0) handler(p *gin.Context) {}
