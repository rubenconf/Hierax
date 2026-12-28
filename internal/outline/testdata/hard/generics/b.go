package main

type Pair[K comparable, V any] struct{ key K }

func (p *Pair[K, V]) Show(c *gin.Context) { first[K, V](p) }

func first[K comparable, V any](p *Pair[K, V]) {}

func start(r *gin.Engine) {
	p := &Pair[string, int]{}
	r.GET("/b", p.Show)
}
