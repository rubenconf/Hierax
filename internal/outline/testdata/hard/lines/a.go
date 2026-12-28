package main

func start(r *gin.Engine) {
	r.
		GET(
			"/a", // a note, with a comma
			signed(
				"x",
			),
			show,
		)
	r.Group("/g").
		POST("/b", keep)
}

func show(c *gin.Context) {
	keep(
		c,
	)
}
func keep(c *gin.Context) {}
func signed(a string) gin.HandlerFunc { return nil }
