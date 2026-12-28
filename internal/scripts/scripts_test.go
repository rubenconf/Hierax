package scripts

import (
	"fmt"
	"strings"
	"testing"

	"hierax/internal/calls"
)

func told(t *testing.T, files map[string]string) string {
	t.Helper()
	var list []File
	for _, n := range sorted(files) {
		list = append(list, File{n, files[n]})
	}
	r := Read(list)
	if r == nil {
		t.Fatal("no request was found")
	}
	var b strings.Builder
	for _, x := range r.Routes {
		var access []string
		for _, a := range x.Access {
			access = append(access, a.Text)
		}
		fmt.Fprintf(&b, "%s %s [%s]", x.Method, x.Path, strings.Join(access, ", "))
		seen := map[*calls.Function]bool{}
		var enter func(f *calls.Function)
		enter = func(f *calls.Function) {
			for _, c := range f.CallsTo {
				if seen[c.To] || c.Asks {
					continue
				}
				seen[c.To] = true
				mark := ""
				if c.Sometimes {
					mark = "?"
				}
				if c.Spawns {
					mark += "~"
				}
				fmt.Fprintf(&b, " > %s.%s%s", c.To.Owner, c.To.Name, mark)
				if c.To.Table != "" {
					fmt.Fprintf(&b, "(%s)", c.To.Table)
				}
				enter(c.To)
			}
		}
		enter(x.Fn)
		b.WriteString("\n")
	}
	for _, f := range r.Program.Functions {
		if f.Kind == "screen" {
			for _, c := range f.CallsTo {
				if c.Asks {
					fmt.Fprintf(&b, "screen %s asks for %s\n", f.Owner, c.To.Name)
				}
			}
		}
	}
	return b.String()
}

func same(t *testing.T, got, want string) {
	t.Helper()
	if got = strings.TrimSpace(got); got != strings.TrimSpace(want) {
		t.Errorf("got:\n%s\n\nwant:\n%s", got, strings.TrimSpace(want))
	}
}

func TestExpress(t *testing.T) {
	same(t, told(t, map[string]string{
		"prisma/schema.prisma": "model Song {\n id Int\n @@map(\"songs\")\n}\nmodel User {\n id Int\n}",
		"src/main.ts": `import express from 'express';
import routes from './routes';
const app = express();
app.use(express.json());
app.use(routes);
app.get('/up', (req, res) => res.send("it's up"));
app.listen(3000);`,
		"src/routes/index.ts": `import { Router } from 'express';
import songs from '../songs/songs.router';
export default Router().use('/api', Router().use('/songs', songs));`,
		"src/songs/songs.router.ts": "import { Router } from 'express';\nimport auth from '../auth';\nimport * as controller from './songs.controller';\nimport { rename } from './songs.service';\n" + `const router = Router();
router.get('/', auth.optional, controller.list);
router.post('/', auth.required, async (req, res, next) => {
  try { res.json(await controller.create(req.body)) } catch (e) { next(e) }
});
router.route('/:id').put(auth.required, wrap(rename));
export default router;`,
		"src/auth.ts": "const auth = { required: jwt({}), optional: jwt({ credentialsRequired: false }) };\nexport default auth;",
		"src/songs/songs.controller.ts": `import { SongsService } from './songs.service';
const service = new SongsService();
export const list = async (req, res) => { res.json(await service.all()); };
export async function create(body: Body): Promise<Song> {
  if (body.cover) {
    await fetch('https://images.example.org/check', { method: 'POST' });
  }
  return service.create(body);
}`,
		"src/songs/songs.service.ts": `import prisma from '../db';
export class SongsService {
  all() { return prisma.song.findMany({ where: { a: 1 } }) }
  async create(data: { name: string }) {
    const song = await prisma.song.create({ data });
    await this.count();
    return song;
  }
  private count() { return prisma.user.update({}) }
}
export const rename = (req, res) => prisma.song.update({ data: { name: /['"]/.test(req.body.name) } });`,
	}), `
GET /api/songs [] > songs.controller.list > SongsService.all > song.findMany(songs)
POST /api/songs [auth.required] > songs.controller.create > images.example.org.request? > SongsService.create > song.create(songs) > SongsService.count > user.update(User)
PUT /api/songs/:id [auth.required] > songs.service.rename > song.update(songs)
GET /up []`)
}

func TestNest(t *testing.T) {
	same(t, told(t, map[string]string{
		"src/main.ts": "async function bootstrap() { const app = await NestFactory.create(AppModule); app.setGlobalPrefix('api'); }",
		"src/orders/orders.controller.ts": `import { OrdersService } from './orders.service';
@Controller('orders')
export class OrdersController {
  constructor(private readonly orders: OrdersService) {}
  @Get()
  all() { return this.orders.all(); }
  @UseGuards(JwtAuthGuard)
  @Post(':id/pay')
  async pay(@Param('id') id: string) { return this.orders.pay(id); }
  @Delete(':id')
  remove(@Param('id') id: string) { return this.orders.remove(id); }
  @Put(':id')
  change() { return 1; }
}`,
		"src/orders/orders.service.ts": `import { Order } from './order.entity';
@Injectable()
export class OrdersService {
  constructor(@InjectRepository(Order) private readonly repository: Repository<Order>) {}
  all() { return this.repository.find(); }
  async pay(id: string) { const o = await this.repository.findOne(id); return this.repository.save(o); }
  remove(id: string) { return this.repository.delete(id); }
}`,
		"src/orders/order.entity.ts":  "@Entity('orders')\nexport class Order { @Column() id: number; }",
		"src/orders/orders.module.ts": "export class OrdersModule { configure(c) { c.apply(AuthMiddleware).forRoutes({ path: 'orders/:id', method: RequestMethod.DELETE }); } }",
	}), `
GET /api/orders [] > OrdersController.all > OrdersService.all > Order.find(orders)
PUT /api/orders/:id [] > OrdersController.change
DELETE /api/orders/:id [AuthMiddleware] > OrdersController.remove > OrdersService.remove > Order.delete(orders)
POST /api/orders/:id/pay [JwtAuthGuard] > OrdersController.pay > OrdersService.pay > Order.findOne(orders) > Order.save(orders)`)
}

func TestNext(t *testing.T) {
	same(t, told(t, map[string]string{
		"middleware.ts":                      "export default withAuth({});\nexport const config = { matcher: ['/admin/:path*'] };",
		"db/schema.ts":                       "export const notes = pgTable('notes', { id: serial('id') });",
		"app/(site)/page.tsx":                "import { notes } from '@/db/schema';\nexport default async function Home() { const n = await db.select().from(notes); return <p>Don't</p> }",
		"app/admin/notes/[id]/page.tsx":      "'use client';\nexport default function Edit() { const send = () => fetch(`/api/notes/${id}`, { method: 'DELETE' }); return <button onClick={send}>x</button> }",
		"app/api/notes/[id]/route.ts":        "import { notes } from '@/db/schema';\nexport async function GET() { return db.select().from(notes) }\nexport const DELETE = async (req: Request) => { const s = await auth(); if (!s) return; await db.delete(notes).where(eq(1, 2)); };",
		"components/not-connected.tsx":       "export function Nothing() { return <i>/api/notes</i> }",
		"app/api/webhooks/[...all]/route.js": "export { POST } from '@/lib/hooks';",
		"lib/hooks.js":                       "export async function POST() { await pool.query('INSERT INTO events (a) VALUES (1)'); }",
	}), `
GET / [] > (site)/page.Home > notes.select(notes)
GET /admin/notes/{id} [middleware.ts (withAuth)] > [id]/page.Edit
GET /api/notes/{id} [] > [id]/route.GET > notes.select(notes)
DELETE /api/notes/{id} [auth() in the code] > [id]/route.DELETE > notes.delete(notes)
POST /api/webhooks/{all} [] > hooks.POST > events.insert(events)
screen [id]/page asks for DELETE /api/notes/{id}`)
}

func TestChecksInTheCode(t *testing.T) {
	route := func(more string) string {
		return "import { read } from '@/lib/request';\nexport async function POST(r: Request) { const { error } = await read(r" + more + "); if (error) return error(); await prisma.user.update({}); }"
	}
	same(t, told(t, map[string]string{
		"schema.prisma":                "model User {\n}",
		"src/lib/request.ts":           "import { denied } from './response';\nexport async function read(r, o?: { skipAuth?: boolean }) { let error; if (!o?.skipAuth) { error = () => denied(); } return { error }; }",
		"src/lib/response.ts":          "export const denied = () => Response.json({ a: 1 }, { status: 401 });",
		"src/app/api/reset/route.ts":   route(""),
		"src/app/api/collect/route.ts": route(", { skipAuth: true }"),
		"src/app/api/login/route.ts":   route(""),
		"src/app/api/paid/route.ts":    "export async function POST(r: Request) { const e = stripe.webhooks.constructEvent(await r.text(), r.headers.get('x'), key); }",
		"src/app/about/page.tsx":       "export default function About() { return <p>Hi</p> }",
	}), `
GET /about [] > about/page.About
POST /api/collect [] > collect/route.POST > request.read > response.denied? > user.update(User)
POST /api/login [] > login/route.POST > request.read > response.denied? > user.update(User)
POST /api/paid [constructEvent() in the code] > paid/route.POST
POST /api/reset [read() in the code] > reset/route.POST > request.read > response.denied? > user.update(User)`)
}

func TestMethodsInTheCode(t *testing.T) {
	same(t, told(t, map[string]string{
		"schema.prisma": "model Post {\n}\nmodel Tag {\n}",
		"pages/api/posts/[id].ts": "export default async function posts(req, res) {\n  if (req.method === 'GET') {\n    res.json(await prisma.post.findMany());\n  } else if (req.method === 'PUT' || req.method === 'PATCH') {\n" +
			"    const s = await getServerSession(req);\n    if (!s) return;\n    await prisma.post.update({});\n  }\n}",
		"pages/api/tags.ts": "export default async function tags(req, res) {\n  const { method } = req;\n  switch (method) {\n    case 'GET':\n    case 'HEAD':\n      return res.json(await prisma.tag.findMany());\n" +
			"    case 'DELETE': {\n      await prisma.tag.delete({});\n      break;\n    }\n    default:\n      res.status(405).end();\n  }\n}",
		"pages/api/send.ts": "export default async function send(req, res) {\n  if (req.method !== 'POST') return res.status(405).end();\n  await prisma.tag.create({});\n}",
		"pages/api/all.ts":  "export default async function all(req, res) { res.json(await prisma.tag.findMany()); }",
	}), `
ANY /api/all [] > all.all > tag.findMany(Tag)
GET /api/posts/{id} [] > [id].posts > post.findMany?(Post)
PUT /api/posts/{id} [getServerSession() in the code] > [id].posts > post.update?(Post)
PATCH /api/posts/{id} [getServerSession() in the code] > [id].posts > post.update?(Post)
POST /api/send [] > send.send > tag.create(Tag)
GET /api/tags [] > tags.tags > tag.findMany?(Tag)
DELETE /api/tags [] > tags.tags > tag.delete?(Tag)`)
}

func TestFastAPI(t *testing.T) {
	same(t, told(t, map[string]string{
		"app/main.py":          "from fastapi import FastAPI\nfrom app.routes import items, login\nfrom app.config import settings\napp = FastAPI()\napp.include_router(items.router, prefix=settings.API)\napp.include_router(login.router)\n",
		"app/config.py":        "class Settings(BaseSettings):\n    API: str = \"/v1\"\nsettings = Settings()\n",
		"app/routes/login.py":  "from fastapi import APIRouter\nrouter = APIRouter()\n@router.post('/login')\nasync def login(): return {'a': f\"{1}\"}\n",
		"app/models.py":        "class Item(SQLModel, table=True):\n    id: int\nclass Tag(Base):\n    __tablename__ = 'labels'\n",
		"app/deps.py":          "oauth2 = OAuth2PasswordBearer(tokenUrl='x')\ndef get_db():\n    yield Session()\ndef me(token: Annotated[str, Depends(oauth2)]):\n    return 1\nDb = Annotated[Session, Depends(get_db)]\nMe = Annotated[User, Depends(me)]\n",
		"app/tasks.py":         "@celery.task\ndef index(id):\n    httpx.post('https://search.example.org/x', json={})\n",
		"app/crud.py":          "from .models import Item\n\ndef save(\n    db: Session,\n    item: Item,\n) -> Item:\n    db.add(item)\n    return item\n",
		"app/routes/items.py":  "from fastapi import APIRouter\nfrom app import crud\nfrom app.deps import Db, Me\nfrom app.models import Item, Tag\nfrom app.tasks import index\nrouter = APIRouter(prefix='/items')\n\n@router.get('/')\ndef read(db: Db):\n    return db.exec(select(Item)).all()\n\n@router.post('/')\ndef create(\n    *,\n    db: Db,\n    me: Me,\n):\n    \"\"\"Doesn't matter.\"\"\"\n    item = Item(id=1)\n    crud.save(db, item)\n    index.delay(item.id)\n    return item\n\n@router.delete('/{id}')\ndef remove(db: Db, me: Me, id: int):\n    item = db.get(Item, id)\n    if item:\n        db.delete(item)\n    db.execute(text('DELETE FROM labels WHERE id = 1'))\n",
		"web/src/api/items.ts": "export const items = { remove: (id: string) => client.delete(`/v1/items/${id}`) };",
		"web/src/Items.tsx":    "import { items } from '@/api/items';\nexport const Items = () => { const go = () => items.remove(1); return <b/> };",
	}), `
POST /login [] > login.login
POST /v1/items/ [me (oauth2)] > routes/items.py.create > deps.get_db > deps.me > crud.save > Item.add(item) > tasks.index~ > search.example.org.post
GET /v1/items/ [] > routes/items.py.read > deps.get_db > Item.select(item)
DELETE /v1/items/{id} [me (oauth2)] > routes/items.py.remove > deps.get_db > deps.me > Item.get(item) > Item.delete?(item) > labels.delete(labels)
screen Items asks for DELETE /v1/items/{id}`)
}

func TestFastAPIByClasses(t *testing.T) {
	same(t, told(t, map[string]string{
		"app/base/__init__.py":    "from .controllers import *\nfrom .mixins import *\n",
		"app/base/controllers.py": "from fastapi import Depends\nfrom app.deps import get_current_user\nclass UserController:\n    user: User = Depends(get_current_user)\nclass CrudController(UserController):\n    pass\n",
		"app/base/mixins.py":      "class Mixin:\n    pass\n",
		"app/deps.py":             "def get_current_user(token: str = Depends(oauth2)):\n    return 1\n",
		"app/tags.py":             "from fastapi import APIRouter\nfrom app.base import CrudController, controller\nrouter = APIRouter(prefix='/tags')\n@controller(router)\nclass Tags(CrudController):\n    @router.delete('/{id}')\n    def remove(self, id: int):\n        return 1\n",
		"app/main.py":             "from fastapi import FastAPI\nfrom app import tags\napp = FastAPI()\napp.include_router(tags.router)\n",
	}), `
DELETE /tags/{id} [get_current_user] > Tags.remove`)
}

func TestFlask(t *testing.T) {
	same(t, told(t, map[string]string{
		"app.py":              "from flask import Flask\nfrom shop import bp\ndef create_app():\n    app = Flask(__name__)\n    app.register_blueprint(bp, url_prefix='/shop')\n    return app\n",
		"shop.py":             "bp = Blueprint('shop', __name__)\n@bp.route('/cart', methods=['GET', 'POST'])\n@login_required\ndef cart():\n    return render_template('cart.html')\n@bp.route('/')\ndef home():\n    return 'x'\n",
		"templates/cart.html": `<form action="/shop/cart" method="post">`,
	}), `
GET /shop/ [] > shop.home
GET|POST /shop/cart [login_required] > shop.cart > cart.show
screen cart asks for GET|POST /shop/cart`)
}

func TestDjango(t *testing.T) {
	same(t, told(t, map[string]string{
		"site/urls.py":        "from django.urls import path, include\nurlpatterns = [\n    path('shop/', include('shop.urls')),\n]\n",
		"shop/urls.py":        "from . import views\nrouter = DefaultRouter()\nrouter.register(r'orders', views.Orders)\nurlpatterns = [\n    path('', include(router.urls)),\n    path('pay/<int:pk>/', views.pay),\n    path('me/', views.Me.as_view()),\n]\n",
		"shop/models.py":      "class Order(models.Model):\n    total = models.IntegerField()\nclass Payment(models.Model):\n    class Meta:\n        db_table = 'payments'\n",
		"shop/serializers.py": "from .models import Order\nclass OrderSerializer(serializers.ModelSerializer):\n    class Meta:\n        model = Order\n",
		"shop/views.py":       "from .models import Order, Payment\nfrom .serializers import OrderSerializer\nclass Orders(viewsets.ReadOnlyModelViewSet):\n    queryset = Order.objects.all()\n    permission_classes = [IsAuthenticatedOrReadOnly]\nclass Me(APIView):\n    permission_classes = (IsAuthenticated,)\n    def post(self, request):\n        s = OrderSerializer(data=1)\n        s.save()\n@login_required\ndef pay(request, pk):\n    order = Order.objects.get(pk=pk)\n    Payment.objects.create(order=order)\n    order.save()\n",
	}), `
POST /shop/me/ [IsAuthenticated] > Me.post > Order.save(shop_order)
GET /shop/orders/ [] > Order.all(shop_order)
GET /shop/orders/{pk}/ [] > Order.all(shop_order)
ANY /shop/pay/{pk}/ [login_required] > views.pay > Order.get(shop_order) > Payment.create(payments) > Order.save(shop_order)`)
}

func TestNothingToFollow(t *testing.T) {
	if r := Read([]File{{"a.ts", "axios.get('/x', { a: 1 }); const app = {}; app.get('/x', 1); `${"}, {"b.py", "def x(:\n  '''"}, {"c.ts", strings.Repeat("({[", 50)}}); r != nil {
		t.Errorf("there are no requests here: %+v", r.Routes)
	}
}

func TestNamesCheck(t *testing.T) {
	for name, want := range map[string]bool{
		"requireLogin": true, "auth.required": true, "requireRole(admin)": true, "auth.jwt": true, "app.authenticate": true, "get_admin": true, "isAdmin": true,
		"IsAuthenticated": true, "ensureSession": true, "verifyToken": true,
		"helpers.verify": false, "auth.changeEmail": false, "locals.viewTemplate(partials/admin)": false, "validators.login": false, "passport.initialize": false,
		"passport.session": false, "generate_session": false, "SessionMiddleware": false, "auth.apikey (optional)": false, "auth.jwt or auth.jwtLoose": false,
	} {
		if namesCheck(name) != want {
			t.Errorf("%s: expected %v", name, want)
		}
	}
}

func TestFirestore(t *testing.T) {
	got := told(t, map[string]string{"package.json": `{"dependencies":{"next":"14"}}`, "app/api/orders/route.ts": `
import { collection, doc, addDoc, getDocs, updateDoc } from "firebase/firestore";
export async function GET() { return getDocs(query(collection(db, "orders"))); }
export async function POST(req) { await addDoc(collection(db, "orders", id, "lines"), {}); }
export async function PUT(req) { const ref = doc(db, "orders", id); await updateDoc(ref, {}); }
export async function DELETE(req) { await db.collection("orders").doc(id).delete(); }`})
	want := `GET /api/orders [] > orders/route.GET > orders.select(orders)
POST /api/orders [] > orders/route.POST > orders/lines.add(orders/lines)
PUT /api/orders [] > orders/route.PUT > orders.update(orders)
DELETE /api/orders [] > orders/route.DELETE > orders.delete(orders)
`
	if got != want {
		t.Errorf("got:\n%s", got)
	}
}

func TestTurnsNobodyAway(t *testing.T) {
	for code, want := range map[string]string{
		"const s = await auth(); return Response.json(await list(s?.user?.id));":                     "",
		"const s = await auth(); if (!s) return new Response('', { status: 401 }); return list();":   "auth() in the code",
		"const s = await auth(); return list(s.user.id);":                                            "auth() in the code",
		"const { userId } = await auth(); if (!userId) redirect('/login'); return list();":           "auth() in the code",
		"const { userId } = await auth(); const o = { userId }; if (!o) return null; return list();": "auth() in the code",
		"await requireUser(); return list();":                                                        "requireUser() in the code",
		"if (!req.query.id) return res.status(401).end(); return list();":                            "",
		"const id = Number(req.query.id); if (!id) { return res.status(401).end(); } return list();": "",
		"const key = req.headers.key; if (key !== KEY) { return res.status(401).end(); } list();":    "answers 401 in the code",
		"if (!req.body.token) return res.status(401).end(); return list();":                          "answers 401 in the code",
	} {
		r := Read([]File{{"package.json", `{"dependencies":{"next":"14"}}`}, {"app/api/a/route.ts", "export async function GET(req) { " + code + " }"}})
		got := ""
		if len(r.Routes[0].Access) > 0 {
			got = r.Routes[0].Access[0].Text
		}
		if got != want {
			t.Errorf("%s\ngot %q, want %q", code, got, want)
		}
	}
}
