package outline

import (
	"strings"
	"testing"
)

func TestRoutesOfAnotherPlace(t *testing.T) {
	for name, c := range map[string]struct {
		files []File
		want  []string
	}{
		"a class gives its routes to the ones that extend it": {[]File{
			{"Base.java", "public abstract class Base<T> {\n  @GET\n  public T get() { return null; }\n  @Path(\"{id}\")\n  @DELETE\n  public void drop(@PathParam(\"id\") long id) { }\n}"},
			{"Notes.java", "@Path(\"notes\")\n@RolesAllowed(\"user\")\npublic class Notes extends Base<Note> { }"},
			{"Tags.java", "@Path(\"tags\")\npublic class Tags extends Base<Tag> {\n  @GET\n  public Tag get() { return null; }\n  @GET\n  @Path(\"{kind}\")\n  public Tag get(@PathParam(\"kind\") String kind) { return null; }\n}"},
		}, []string{"DELETE /notes/{id}", "DELETE /tags/{id}", "GET /notes", "GET /tags", "GET /tags/{kind}"}},
		"a group in Go counts whatever its name": {[]File{{"a.go", `package a
func Start(g *gin.Engine) {
	client := g.Group("/client")
	client.GET("", list)
	g.GET("own/version", version)
	g.Group("/user").Use(needsAdmin).POST("", create)
	g.Match([]string{"GET", http.MethodPost}, "/health", health)
	request.Get("other/path", nil)
}
func list() {}
func version() {}
func create() {}
func health() {}
`}}, []string{"GET /client", "GET /health", "GET /own/version", "POST /health", "POST /user"}},
	} {
		got := told(Read(c.files))
		for i, l := range got {
			got[i], _, _ = strings.Cut(l, " > ")
		}
		if strings.Join(got, " | ") != strings.Join(c.want, " | ") {
			t.Errorf("%s:\n%s", name, strings.Join(told(Read(c.files)), "\n"))
		}
	}
}
