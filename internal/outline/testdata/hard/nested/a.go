package main

func start(r *gin.Engine) {
	save := func(c *gin.Context) {
		inner := func() { keep() }
		inner()
	}
	r.POST("/a", save)
	r.GET("/b", func(c *gin.Context) {
		func() { list() }()
	})
}

func keep() {}
func list() {}
