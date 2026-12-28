package code

import (
	"fmt"
	"strings"
	"testing"
	"testing/fstest"
)

var accessCases = []struct {
	name  string
	files map[string]string
	want  string
}{
	{"Express, the whole router", map[string]string{"app.js": `const express = require('express');
const app = express();
const admin = express.Router();
admin.use(requireLogin);
admin.delete('/users/:id', (req, res) => res.json({ ok: true }));
app.use('/admin', admin);
app.post('/open', (req, res) => res.json({ ok: true }));
function requireLogin(req, res, next) { if (!req.session.user) return res.status(401).end(); next(); }`},
		`DELETE /admin/users/:id [requireLogin]
POST /open []`},
	{"Fastify, with types", map[string]string{"server.ts": `import Fastify from 'fastify';
const app = Fastify();
app.get<{ Params: { id: string } }>('/users/:id', { preHandler: [app.authenticate] }, async (req) => ({ id: req.params.id }));
app.post<{ Body: { name: string } }>('/users', async (req) => ({ ok: true }));`},
		`POST /users []
GET /users/:id [app.authenticate]`},
	{"FastAPI, a router inside a protected one", map[string]string{"main.py": `from fastapi import FastAPI, APIRouter, Depends
def current_user(): ...
app = FastAPI()
parent = APIRouter(prefix="/api", dependencies=[Depends(current_user)])
child = APIRouter(prefix="/items")
@child.delete("/{id}")
def remove(id: int): return {"ok": True}
parent.include_router(child)
app.include_router(parent)
@app.get("/health")
def health(): return {"ok": True}`},
		`DELETE /api/items/{id} [current_user]
GET /health []`},
	{"FastAPI, an object that checks", map[string]string{"main.py": `from fastapi import FastAPI, Request
from security import auth, stock
app = FastAPI()
@app.get("/me")
def me(request: Request):
    return auth.authenticate(request)
@app.get("/open")
def open_(request: Request):
    return stock.take(request)`, "security.py": `from fastapi import HTTPException
class Auth:
    def authenticate(self, request):
        if not request.headers.get("Authorization"):
            raise HTTPException(status_code=401)
class Stock:
    def take(self, request):
        raise HTTPException(status_code=403)
auth = Auth()
stock = Stock()`},
		`GET /me [auth.authenticate() in the code]
GET /open []`},
	{"Spring, without a path", map[string]string{"src/main/java/a/Things.java": `package a;
@RestController
@RequestMapping("/things")
public class Things {
  @GetMapping
  public String all() { return ""; }
  @PostMapping
  @PreAuthorize("hasRole('ADMIN')")
  public String add() { return ""; }
}`},
		`GET /things []
POST /things [PreAuthorize("hasRole('ADMIN')")]`},
	{"ASP.NET, a filter for all", map[string]string{"Program.cs": `var builder = WebApplication.CreateBuilder(args);
builder.Services.AddControllers(o => { o.Filters.Add(new AuthorizeFilter()); o.Filters.Add<TimingFilter>(); });
var app = builder.Build();
app.MapControllers();
app.MapGet("/health", () => "ok");
app.Run();`, "ItemsController.cs": `[ApiController]
[Route("api/[controller]")]
public class ItemsController : ControllerBase {
  [HttpDelete("{id}")] public IActionResult Remove(int id) => Ok();
  [AllowAnonymous] [HttpGet("open")] public IActionResult Open() => Ok();
}`},
		`GET /api/Items/open []
DELETE /api/Items/{id} [AuthorizeFilter]
GET /health []`},
	{"ASP.NET, RequireAuthorization on the controllers", map[string]string{"Program.cs": `var app = builder.Build();
app.MapControllers().RequireAuthorization();`, "ItemsController.cs": `[Route("items")]
public class ItemsController : ControllerBase {
  [HttpGet] public IActionResult All() => Ok();
}`},
		`GET /items [RequireAuthorization]`},
	{"Laravel, a list of files in a group", map[string]string{"artisan": "", "composer.json": `{"require":{"laravel/framework":"^11.0"}}`, "routes/web.php": `<?php
use Illuminate\Support\Facades\Route;
Route::middleware('auth')->group([__DIR__.'/admin.php', base_path('routes/shop.php')]);
Route::get('/open', fn () => 'ok');`,
		"routes/admin.php": `<?php
use Illuminate\Support\Facades\Route;
Route::middleware('can:admin')->delete('/admin/{id}', fn () => 'ok');`,
		"routes/shop.php": `<?php
use Illuminate\Support\Facades\Route;
Route::post('/cart', fn () => 'ok');`},
		`DELETE /admin/{id} [auth, can:admin]
POST /cart [auth]
GET /open []`},
	{"Express, checks inside a wrapper", map[string]string{"app.js": `const express = require('express');
const auth = require('./auth');
const app = express();
app.get('/mine', asyncHandler(auth.jwt), asyncHandler(show));
app.get('/some', asyncHandler(auth.apikey), show);
app.get('/either', asyncHandler(env.STRICT ? auth.jwt : auth.jwtLoose), show);
function show(req, res) { res.json({}); }`, "auth.js": `const jwt = authenticate("jwt", true);
const jwtLoose = authenticate("jwt", false);
const apikey = authenticate("key", false);
module.exports = { jwt, jwtLoose, apikey };`},
		`GET /either []
GET /mine [auth.jwt]
GET /some []`},
	{"FastAPI, routers and controllers of the project", map[string]string{"main.py": `from fastapi import FastAPI, APIRouter, Depends
def get_admin(): ...
def get_user(): ...
def generate_session(): ...
class AdminRouter(APIRouter):
    def __init__(self, prefix=""):
        super().__init__(prefix=prefix, dependencies=[Depends(get_admin)])
class Base:
    session = Depends(generate_session)
class UserController(Base):
    user = Depends(get_current_user)
app = FastAPI()
app.add_middleware(SessionMiddleware)
admin = AdminRouter(prefix="/admin")
notes = APIRouter(prefix="/notes")
@admin.get("/about")
def about(): return {}
@controller(notes)
class Notes(UserController):
    @notes.get("/mine")
    def mine(self): return {}
@controller(notes)
class Shared(Base):
    @notes.get("/shared")
    def shared(self): return {}
app.include_router(admin)
app.include_router(notes)`},
		`GET /admin/about [get_admin]
GET /notes/mine [get_current_user]
GET /notes/shared []`},
	{"Next.js, a function that needs the user", map[string]string{"package.json": `{"dependencies":{"next":"14.0.0"}}`, "app/api/chat/route.ts": `import { getServerProfile } from "@/lib/helpers";
export async function POST(request) { const profile = await getServerProfile(); return Response.json({}); }`,
		"app/api/open/route.ts": `export async function GET() { return Response.json({}); }`,
		"lib/helpers.ts": `export async function getServerProfile() {
  const user = (await supabase.auth.getUser()).data.user;
  if (!user) { throw new Error("User not found"); }
  return user;
}`},
		`POST /api/chat [getServerProfile() in the code]
GET /api/open []`},
	{"Next.js, a middleware that only renews the session", map[string]string{"package.json": `{"dependencies":{"next":"14.0.0"}}`,
		"app/api/open/route.ts": `export async function GET() { return Response.json({}); }`,
		"middleware.ts":         `import { updateSession } from "@/lib/session"; export async function middleware(request) { return await updateSession(request); }`,
		"lib/session.ts":        `export async function updateSession(request) { await supabase.auth.getUser(); return NextResponse.next(); }`},
		`GET /api/open []`},
	{"Next.js, a middleware that protects a part", map[string]string{"package.json": `{"dependencies":{"next":"14.0.0"}}`,
		"app/api/open/route.ts": `export async function GET() { return Response.json({}); }`,
		"app/app/data/route.ts": `export async function GET() { return Response.json({}); }`,
		"middleware.ts":         `import { updateSession } from "@/lib/session"; export async function middleware(request) { return await updateSession(request); }`,
		"lib/session.ts": `export async function updateSession(request) {
  const { data } = await supabase.auth.getUser();
  if (!data.user && request.nextUrl.pathname.startsWith("/app")) return NextResponse.redirect("/auth/login");
  return NextResponse.next(); }`},
		`GET /api/open []
GET /app/data [middleware.ts (auth)]`},
	{"Laravel, AuthenticateSession lets anyone through", map[string]string{"artisan": "", "composer.json": `{"require":{"laravel/framework":"^11.0"}}`, "routes/web.php": `<?php
use Illuminate\Support\Facades\Route;
Route::middleware(\Illuminate\Session\Middleware\AuthenticateSession::class)->get('/open', fn () => 'ok');`},
		`GET /open []`},
	{"Symfony", map[string]string{"composer.json": `{"require":{"symfony/framework-bundle":"6.4.0"}}`, "config/packages/security.yaml": `security:
    access_control:
        # comments do not count
        - { path: ^/items/public, roles: PUBLIC_ACCESS }
        - { path: '^/items/sold', roles: [ROLE_SHOP], methods: [POST] }
when@test: {}`, "src/Controller/ItemController.php": `<?php
namespace App\Controller;
use Symfony\Component\Routing\Attribute\Route;
use Symfony\Component\Security\Http\Attribute\IsGranted;
#[Route('/items', name: 'items_')]
final class ItemController {
    #[Route('', name: 'all', methods: ['GET'])]
    public function index() { return $this->json([]); }
    #[Route('/{id}', methods: ['DELETE'])]
    #[IsGranted('ROLE_ADMIN')]
    public function remove(int $id) { return $this->json([]); }
    #[Route(path: '/sold', methods: ['POST'])]
    public function sold() { return $this->json([]); }
    #[Route('/public')]
    public function open() { return $this->json([]); }
    #[Route('/mine', methods: ['GET'])]
    public function mine() { $this->denyAccessUnlessGranted('ROLE_USER'); }
}`},
		`GET /items []
GET /items/mine [denyAccessUnlessGranted() in the code]
ANY /items/public []
POST /items/sold [ROLE_SHOP]
DELETE /items/{id} [IsGranted(ROLE_ADMIN)]`},
	{"Bun, routes in another file", map[string]string{"index.ts": `import { routes } from "./routes"; Bun.serve({ port: 3000, routes });`,
		"routes.ts": `import { requireUser } from "./user";
export const routes = {
  "/api/users": { GET: () => Response.json([]), POST: async (req) => { await requireUser(req); return Response.json({}); } },
  "/health": () => new Response("ok"),
};`, "user.ts": `export function requireUser(req) { if (!req.headers.get("x")) throw new Response("", { status: 401 }); }`},
		`GET /api/users []
POST /api/users [requireUser() in the code]
ANY /health []`},
	{"Vercel, a function in each file", map[string]string{"api/users/[id].ts": `import { requireUser } from "../_user";
export default async function handler(req, res) { requireUser(req); res.json([]); }`,
		"api/index.js": `export function POST(request) { return Response.json({}); }`,
		"api/_user.ts": `export function requireUser(req) { if (!req.headers.x) throw { status: 401 }; }
export default function (req) {}`,
		"api/math.ts": `export default function add(a, b) { return a + b; }`},
		`POST /api []
ANY /api/users/{id} [requireUser() in the code]`},
	{"Supabase, a function in each folder", map[string]string{"supabase/functions/pay/index.ts": `Deno.serve(async (req) => {
  const { data } = await client.auth.getUser(token);
  if (!data) return new Response("no", { status: 401 });
  return new Response("ok");
});`, "supabase/functions/open/index.ts": `import { serve } from "https://deno.land/std/http/server.ts";
serve((req) => new Response("ok"));`},
		`ANY /functions/v1/open []
ANY /functions/v1/pay [getUser() in the code]`},
}

func TestAccess(t *testing.T) {
	for _, c := range accessCases {
		t.Run(c.name, func(t *testing.T) {
			root := fstest.MapFS{}
			for n, text := range c.files {
				root[n] = &fstest.MapFile{Data: []byte(text)}
			}
			r, err := AnalyzeFS(t.Context(), root)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, x := range r.Routes {
				var asks []string
				for _, a := range x.Access {
					asks = append(asks, a.Text)
				}
				got = append(got, fmt.Sprintf("%s %s [%s]", x.Method, x.Path, strings.Join(asks, ", ")))
			}
			if s := strings.Join(got, "\n"); s != c.want {
				t.Errorf("got\n%s\nwant\n%s", s, c.want)
			}
		})
	}
}
