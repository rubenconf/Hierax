package main

func again(base *gin.Engine) {
	pen := base.Group("/pens")
	{
		pen.GET("", show)
		one := pen.Group("/:id")
		{
			pen := one.Group("")
			pen.GET("/ink", keep)
		}
		pen.POST("/last", drop)
	}
}
