package main

func start(g *gin.Engine) {
	zeta := g.Group("/one")
	{
		client := zeta.Group("/two")
		client.GET("/three", show)
	}
	zeta.POST("/four", keep)
	var other = g.Group("/five")
	other.DELETE("/six", drop)
}

func show(c *gin.Context) {}
func keep(c *gin.Context) {}
func drop(c *gin.Context) {}
