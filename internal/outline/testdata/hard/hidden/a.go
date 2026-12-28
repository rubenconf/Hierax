package main

// r.GET("/no1", real)
/* r.GET("/no2", real) */
const help = `
	r.GET("/no3", real)
	func fake() { real() }
`

func start(r *gin.Engine) {
	print("r.GET(\"/no4\", real)")
	r.GET("/yes", real)
}

func real(c *gin.Context) {}
