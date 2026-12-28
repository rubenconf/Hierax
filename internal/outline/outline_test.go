package outline

import (
	"slices"
	"strings"
	"testing"

	"hierax/internal/calls"
)

func told(r *Reading) (lines []string) {
	if r == nil {
		return nil
	}
	for _, x := range r.Routes {
		access, tables, seen := []string{}, []string{}, map[*calls.Function]bool{}
		for _, n := range x.Access {
			access = append(access, n.Text)
		}
		var enter func(f *calls.Function)
		enter = func(f *calls.Function) {
			if seen[f] {
				return
			}
			seen[f] = true
			if f.Table != "" {
				t := f.Table
				if f.Writes {
					t += "*"
				}
				tables = append(tables, t)
			}
			for _, c := range f.CallsTo {
				enter(c.To)
			}
		}
		enter(x.Fn)
		slices.Sort(tables)
		lines = append(lines, strings.TrimSpace(x.Fn.Name+" > "+x.Action+" ["+strings.Join(access, "; ")+"] "+strings.Join(tables, " ")))
	}
	slices.Sort(lines)
	return lines
}

func TestRead(t *testing.T) {
	for name, c := range map[string]struct {
		files []File
		want  string
	}{
		"Spring, with its rules and its SQL in another file": {[]File{
			{"api/NoteApi.java", `@RestController
@RequestMapping(path = "/notes/{id}")
public class NoteApi {
  private NoteService service; // not "@GetMapping"
  @GetMapping(produces = "application/json")
  public Note one(@PathVariable("id") String id) { return service.find(id); }
  @PreAuthorize("hasRole('ADMIN')")
  @DeleteMapping("/now")
  public void remove(@PathVariable String id) {
    if (!AccessService.canWriteNote(id)) { throw new Forbidden(); }
    service.remove(id);
  }
}`},
			{"core/NoteService.java", `public class NoteService {
  private final NoteStore store;
  Note find(String id) { return store.find(id); }
  void remove(String id) { store.remove(id); }
}`},
			{"core/AccessService.java", `class AccessService { static boolean canWriteNote(String id) { return true; } }`},
			{"core/NoteStore.java", `public interface NoteStore { Note find(String id); void remove(String id); }`},
			{"db/SqlNoteStore.java", `class SqlNoteStore implements NoteStore {
  private NoteMapper mapper;
  public Note find(String id) { return mapper.byId(id); }
  public void remove(String id) { mapper.drop(id); }
}`},
			{"db/NoteMapper.java", `interface NoteMapper { Note byId(@Param("id") String id); void drop(String id); }`},
			{"res/NoteMapper.xml", `<mapper namespace="x.db.NoteMapper"><sql id="all">select * from notes</sql>
<select id="byId"><include refid="all"/> where id = #{id}</select><delete id="drop">delete from notes where id = #{id}</delete></mapper>`},
			{"api/Security.java", `class Security { void configure(HttpSecurity http) {
  http.authorizeRequests().antMatchers(HttpMethod.GET, "/notes/**").permitAll().anyRequest().authenticated(); } }`},
		}, `DELETE /notes/{id}/now > NoteApi.remove [PreAuthorize("hasRole('ADMIN')"); permission: AccessService.canWriteNote; authenticated()] notes*|GET /notes/{id} > NoteApi.one [] notes`},
		"Spring, with ports, queries by their name, texts that are added and two functions with the same name": {[]File{
			{"A.java", `@RestController class A { private final Use use; @GetMapping("/a") Object a(String x) { return use.run(x, null); } @PostMapping("/b") void b() { use.other(); } }`},
			{"Use.java", `class Use { private final Port port; Object run(String x) { return run(x, null); } Object run(String x, String y) { return port.one(x); } void other() { port.two(); } }`},
			{"app/port/out/Port.java", `public interface Port { Object one(String x); void two(); }`},
			{"Adapter.java", `class Adapter implements Port { private final Repo repo; public Object one(String x) { return repo.findByEmail(x); } public void two() { repo.drop(); } }`},
			{"Repo.java", `interface Repo extends JpaRepository<User, Long> { Optional<User> findByEmail(String e);
  @Query(value = "DELETE " + // all of them
    "FROM olds " + "WHERE 1", nativeQuery = true) void drop(); }`},
			{"User.java", `@Entity @Table(name = "people") class User { }`},
		}, `GET /a > A.a [] people|POST /b > A.b [] olds*`},
		"Axum": {[]File{
			{"src/main.rs", `mod notes; fn main() { let app = Router::new().nest("/api", notes::router()); }`},
			{"src/notes.rs", `pub fn router<'a>() -> Router {
    Router::new().route("/notes", get(list).post(create)) // .route("/no", get(list))
}
async fn list(ctx: Ctx) -> Json { sqlx::query!(r#"select a from "note" -- from nowhere
"#) }
async fn create(user: AuthUser, ctx: Ctx) { save(ctx).await }
fn save(ctx: Ctx) { sqlx::query("insert into note values ($1)") }
#[cfg(test)]
mod tests { fn list() { query("select a from other"); } }`},
		}, `GET /api/notes > list [] note|POST /api/notes > create [AuthUser] note*`},
		"Actix": {[]File{
			{"src/main.rs", `fn main() { App::new().wrap(auth::Authentication).configure(routes::api) }`},
			{"src/routes.rs", `pub fn api(cfg: &mut Config) { cfg.service(web::scope("/api").route("", get().to(notes::handlers::index)).service(web::resource("/x").route(web::delete().to(notes::handlers::gone)))); }`},
			{"src/notes/handlers.rs", `fn index() { let t = notes::table.filter(1); } fn gone() { let t = notes::table.filter(1); diesel::delete(t).execute(c); }`},
			{"src/tags/handlers.rs", `fn index() { tags::table.load() }`},
		}, `DELETE /api/x > gone [auth::Authentication] notes notes*|GET /api > index [auth::Authentication] notes`},
		"Gin": {[]File{
			{"main.go", "package main\nimport \"x.org/app/notes\"\nfunc main() {\n\tr := gin.Default()\n\tv1 := r.Group(\"/api\")\n\tnotes.Open(v1.Group(\"/notes\"))\n\tv1.Use(auth.Required(true))\n\tnotes.Closed(v1.Group(\"/notes\"))\n\tr.GET(\"/ping\", func(c *gin.Context) { c.JSON(200, 1) })\n}"},
			{"notes/routes.go", "package notes\nfunc Open(r *gin.RouterGroup) { r.GET(\"/:id\", One) }\nfunc Closed(r *gin.RouterGroup) { r.DELETE(\"/:id\", RequireAdmin(), Remove) }\nfunc One(c *gin.Context) { find(1) }\nfunc Remove(c *gin.Context) { db.Exec(`DELETE FROM notes WHERE id = ?`) }"},
			{"notes/store.go", "package notes\ntype Note struct {\n\tgorm.Model\n}\nfunc find(id int) Note { var n Note\n\tdb.First(&n, id)\n\treturn n }"},
		}, `DELETE /api/notes/:id > Remove [auth.Required(true); RequireAdmin()] notes*|GET /api/notes/:id > One [] notes|GET /ping >  []`},
		"kept in a variable": {[]File{{"web.go", "package web\nfunc Routes(m *web.Router) {\n\tm.AfterRouting(authInternal)\n\tadd := func() {\n\t\tm.Post(\"/new\", Create)\n\t}\n\tm.Group(\"/hooks\", func() {\n\t\tadd()\n\t}, reqAdmin)\n}\nfunc Create() {}"}},
			`POST /hooks/new > Create [reqAdmin; authInternal]`},
		"net/http": {[]File{{"main.go", "package main\nfunc main() {\n\tmux.HandleFunc(\"POST /notes\", s.create)\n\tmux.HandleFunc(\"/old\", old)\n\tclient.Get(\"/other\", 1)\n}\nfunc old(w http.ResponseWriter, r *http.Request) {}"}},
			`ANY /old > old []|POST /notes >  []`},
		"Ktor": {[]File{{"Web.kt", `fun Routing.notes(notes: Notes) {
  route("notes") {
    get { notes.all(call) }
    authenticate("admin") { delete("{id}") { notes.drop(call) } }
  }
}
class Notes { fun all(c: Call) = Rows.selectAll()
  fun drop(c: Call) { Rows.deleteWhere { id eq 1 } } }
object Rows : Table("notes")`}}, `DELETE /notes/{id} > Notes.drop [authenticate("admin")] notes*|GET /notes > Notes.all [] notes`},
		"ASP.NET, with messages in between": {[]File{
			{"Notes/NotesController.cs", `[Route("api/[controller]")]
public class NotesController(IMediator mediator) : Controller {
  [HttpDelete("{id}")]
  [Authorize(Roles = "admin")]
  public Task Delete(int id) => mediator.Send(new Delete.Command(id));
}`},
			{"Notes/Delete.cs", `namespace A.Notes;
public class Delete { public record Command(int Id) : IRequest;
  public class Handler(Context db) : IRequestHandler<Command> { public async Task Handle(Command c) { db.Notes.Remove(c); } } }`},
			{"Tags/Delete.cs", `public class Delete { public record Command(int Id); public class Handler(Context db) : IRequestHandler<Command> { public async Task Handle(Command c) { db.Tags.Remove(c); } } }`},
			{"Context.cs", `public class Context { public DbSet<Note> Notes { get; set; } public DbSet<Tag> Tags { get; set; } }`},
			{"Program.cs", `var api = app.MapGroup("/v1"); api.MapGet("/ping", () => "pong").RequireAuthorization();`},
		}, `DELETE /api/Notes/{id} > NotesController.Delete [Authorize(Roles = "admin")] Notes*|GET /v1/ping >  [RequireAuthorization()]`},
		"Go, with another name for a folder, several methods and xorm": {[]File{
			{"main.go", "package main\nimport (\n\tapiv1 \"x.org/app/routers/api/v1\"\n)\nfunc main() { r.Mount(\"/api/v1\", apiv1.Routes()) }"},
			{"routers/api/v1/api.go", "package v1\nimport \"x.org/app/routers/api/v1/user\"\nfunc Routes() *Router {\n\tm := New()\n\tm.Group(\"/users\", func() {\n\t\tm.Combo(\"/{id}\", reqSignIn).Get(user.One).\n\t\t\tDelete(optSignIn, user.Drop)\n\t\tm.Methods(\"GET, POST\", \"/all\", bind(form.Token{}), need(Options{RequireOwner: true}), access(perm.Write), user.One)\n\t})\n\treturn m\n}"},
			{"routers/api/v1/user/user.go", "package user\nfunc One(c *C) {\n\tu := new(Person)\n\tdb.GetEngine(c).ID(1).Get(u)\n}\nfunc Drop(c *C) { db.DeleteByID[Person](c, 1) }"},
			{"routers/web/user/user.go", "package user\nfunc One(c *C) {}"},
			{"models/person.go", "package models\ntype Person struct {\n\tID int64 `xorm:\"pk\"`\n}"},
		}, `DELETE /api/v1/users/{id} > Drop [reqSignIn] person*|GET /api/v1/users/all > One [need(Options{RequireOwner: true}); access(perm.Write)] person|GET /api/v1/users/{id} > One [reqSignIn] person|POST /api/v1/users/all > One [need(Options{RequireOwner: true}); access(perm.Write)] person`},
		"ASP.NET, with the address in the class it extends and two requests in one function": {[]File{
			{"Base.cs", `[Route("[controller]")] [Authorize] public class BaseController : ControllerBase { }`},
			{"UserController.cs", `public class UserController : BaseController { [HttpGet("{id}")] [HttpHead("{id}")] public Task One(int id) { } }`},
		}, `GET /User/{id} > UserController.One [Authorize]|HEAD /User/{id} > UserController.One [Authorize]`},
		"Actix, each check in its own group and the person as something it receives": {[]File{
			{"main.rs", `fn main() { App::new().service(scope("/a").service(resource("/x").guard(guard::Post()).wrap(needs_login()).route(post().to(x))).route("/y", get().to(y)).wrap(rate_limit.verify())) }
fn x() { is_admin(1).ok(); } fn y(person: PersonView, other: Option<PersonView>) { is_admin(&person)?; }
impl FromRequest for PersonView { fn from_request(r: &R) { match r { Some(p) => Ok(p), None => Err(Kind::IncorrectLogin) } } }`},
		}, `GET /a/y > y [signed in: PersonView; permission: is_admin]|POST /a/x > x [needs_login()]`},
		"Rust, with what it brings from another package": {[]File{
			{"crates/web/src/lib.rs", "use shop_api_crud::{notes::{read::find, drop}, x};\nfn routes() { Router::new().route(\"/n\", get(show)) }\nfn show() { find() }"},
			{"crates/api_crud/src/notes/read.rs", `pub fn find() { q("select a from notes") }`},
			{"crates/other/src/notes.rs", `pub fn find() { q("select a from other") }`},
		}, `GET /n > show [] notes`},
		"Actix, a function that is only named beside a group of others": {[]File{
			{"main.rs", `fn main() { App::new().configure(info::config).service(scope("/map.xml").route("", get().to(x))) }
fn x() {}`},
			{"info.rs", `pub fn config(cfg: &mut C) { cfg.route("/info", get().to(y)); }
fn y() {}`},
		}, `GET /info > y []|GET /map.xml > x []`},
		"too many places to say one": {[]File{{"A.java", `class A { private I i; @GetMapping("/a") void a() { i.go(); } } interface I { void go(); }
class B implements I { void go() { q("delete from b where 1"); } } class C implements I { void go() { q("delete from c where 1"); } }
class D implements I { void go() { q("delete from d where 1"); } } class E implements I { void go() { q("delete from e where 1"); } }`}}, `GET /a > A.a []`},
		"it calls others, it does not answer": {[]File{{"Api.java", `@FeignClient("x") interface Api { @GetMapping("/x") String x(); }`}, {"Main.java", `class Main { public static void main(String[] a) { rest.get("/a", 1); } }`}}, ""},
	} {
		if got := strings.Join(told(Read(c.files)), "|"); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", name, got, c.want)
		}
	}
	if r := Read([]File{{"a.go", "package a\nfunc A() {}"}}); len(r.Program.Triggers) > 0 {
		t.Error("nothing starts it")
	}
}

func TestTokens(t *testing.T) {
	r := Read([]File{
		{"Api.java", `class Api { private Tokens tokens; @PostMapping("/login") String enter() { return tokens.give(); } @GetMapping("/x") void x() {} }`},
		{"Tokens.java", `class Tokens { String give() { return Jwts.builder().compact(); } String who(String t) { return Jwts.parserBuilder().build(); } }`},
		{"Filter.java", `class Filter extends OncePerRequestFilter { private Tokens tokens; void doFilterInternal(R r) { tokens.who("x"); } }`},
		{"Security.java", `class Security { void c(HttpSecurity h) { h.authorizeHttpRequests(a -> a.requestMatchers("/login").permitAll().requestMatchers("/actuator/**").permitAll().anyRequest().authenticated()); } }`},
	})
	var guards []string
	for _, x := range r.Program.Triggers {
		if x.Kind == "guard" {
			guards = append(guards, x.F.Title())
		}
	}
	if len(guards) != 1 || guards[0] != "Filter.doFilterInternal()" {
		t.Errorf("guards = %q", guards)
	}
	if len(r.Open) != 1 || r.Open[0].Text != "/actuator/**" {
		t.Errorf("open = %+v", r.Open)
	}
	for _, f := range r.Program.Functions {
		if want := map[string]string{"give": "gives", "who": "checks"}[f.Name]; f.Token != want {
			t.Errorf("%s: token = %q", f.Name, f.Token)
		}
	}
}

func TestAbout(t *testing.T) {
	r := Read([]File{{"a.go", "package a\nfunc main() {\n\topen(3000)\n}\nfunc open(p int) {\n\tlisten(p)\n}\nfunc alone() {\n}"}})
	for line, want := range map[int]string{3: "In a.go.main()", 6: "In a.go.open(), called by a.go.main()", 8: "In a.go.alone(), no call to it was found", 1: "", 99: ""} {
		if got := r.About("a.go", line); got != want {
			t.Errorf("%d: %q", line, got)
		}
	}
}

func TestRead_halfWritten(t *testing.T) {
	whole := `@RequestMapping("/a") class A(val b: B) : C<D>() { @GetMapping("/{x}") fun a(b: B) = b.run { x() }
fn x<'a>(y: &'a str) { r#"select a from b"#; app.route("/x", get(h).post(web::resource("/y"))); } r.Group("/x", func(r R) { r.GET("/y", a, b) }) mediator.Send(new A.B(c)); [Authorize(X = "y")]`
	for ext := range Languages {
		for i := range len(whole) {
			Read([]File{{"a" + ext, whole[:i]}, {"b" + ext, whole[i:]}, {"m" + ext, "fn main() {" + whole[i/2:i]}})
		}
	}
}
