package scripts

import "testing"

func TestSvelteKit(t *testing.T) {
	same(t, told(t, map[string]string{
		"schema.prisma":       "model Post {\n}",
		"src/hooks.server.ts": "export const handle = async ({ event, resolve }) => { if (event.url.pathname.startsWith('/admin') && !(await getSession(event))) redirect(303, '/login'); return resolve(event); };",
		"src/routes/(shop)/posts/[id=integer]/+server.ts": "export async function DELETE({ params }) { await prisma.post.delete({}); }\nexport const GET = async ({ locals }) => { if (!locals.user) error(401); return json(await prisma.post.findMany()); };",
		"src/routes/admin/+page.server.ts":                "export const load = async () => { return { posts: await prisma.post.findMany() }; };",
		"src/routes/posts/+page.server.ts": "export const load = async ({ locals: { safeGetSession } }) => { const { session } = await safeGetSession(); if (!session) redirect(303, '/login'); };\n" +
			"export const actions = {\n  default: async () => { await prisma.post.create({}); },\n  remove: async ({ locals }) => { if (!locals.user) redirect(303, '/login'); await prisma.post.delete({}); },\n};",
	}), `
GET /admin [hooks.server.ts (getSession)] > admin/+page.server.ts.load > post.findMany(Post)
GET /posts [safeGetSession() in the code] > posts/+page.server.ts.load
POST /posts [] > posts/+page.server.ts.default export > post.create(Post)
GET /posts/{id} [answers 401 in the code] > +server.GET > post.findMany(Post)
DELETE /posts/{id} [] > +server.DELETE > post.delete(Post)
POST /posts?/remove [sends to sign in, in the code] > posts/+page.server.ts.remove > post.delete(Post)`)
}

func TestNuxt(t *testing.T) {
	same(t, told(t, map[string]string{
		"schema.prisma":                   "model Post {\n}",
		"server/api/posts/index.get.ts":   "export default defineEventHandler(async (event) => { return await prisma.post.findMany(); })",
		"server/api/posts/[id].delete.ts": "export default defineEventHandler(async (event) => { const { user } = await requireUserSession(event); await prisma.post.delete({}); })",
		"server/api/posts/[id].put.ts":    "export default defineEventHandler(async (event) => { const session = await getUserSession(event); await prisma.post.update({ by: session?.id }); })",
		"server/routes/feed.ts":           "export default eventHandler(() => 'x')",
		"server/api/helper.ts":            "export default function help() {}",
		"server/functions/posts.ts":       "export const dropPost = defineAction(z.object({ id: z.number() }), async ({ id }) => { await prisma.post.delete({}); });",
	}), `
GET /api/posts [] > index.get.default export > post.findMany(Post)
DELETE /api/posts/{id} [requireUserSession() in the code] > [id].delete.default export > post.delete(Post)
PUT /api/posts/{id} [] > [id].put.default export > post.update(Post)
ANY /feed [] > feed.default export
ACTION dropPost [] > posts.dropPost > post.delete(Post)`)
}

func TestRemix(t *testing.T) {
	same(t, told(t, map[string]string{
		"schema.prisma":                "model Note {\n}",
		"app/session.server.ts":        "import { redirect } from '@remix-run/node';\nexport async function whoever(request) { const userId = await idOf(request); if (!userId) { throw redirect(`/login?${x}`); } return userId; }",
		"app/routes/_index.tsx":        "export default function Home() { return <p/> }",
		"app/routes/notes.tsx":         "import { whoever } from '~/session.server';\nexport const loader = async ({ request }) => { await whoever(request); return json(await prisma.note.findMany()); };\nexport default function Notes() { return <p/> }",
		"app/routes/notes.$noteId.tsx": "export async function action() { await prisma.note.delete({}); }\nexport default function Note() { return <p/> }",
		"app/routes/_auth.logout.tsx":  "export const action = async ({ request }) => logout(request);",
		"app/routes/cache.tsx":         "export async function action({ request }) { const isAuthorized = same(request); if (!isAuthorized) { return redirect('https://example.com'); } await prisma.note.delete({}); }",
		"app/routes/sitemap[.]xml.ts":  "export async function loader() { return new Response('') }",
		"app/routes/notes.server.ts":   "export async function loader() {}",
		"app/routes.ts":                "export default [index('./cover.tsx'), ...prefix('team', [route(':id', 'team/one.tsx')])];",
		"app/team/one.tsx":             "export async function loader() { return prisma.note.findMany(); }\nexport default function One() { return <p/> }",
	}), `
GET / [] > _index.Home
POST /cache [looks at isAuthorized in the code] > cache.action > note.delete(Note)
POST /logout [] > _auth.logout.action
GET /notes [whoever() in the code] > notes.loader > session.server.whoever > note.findMany(Note)
POST /notes/{noteId} [] > notes.$noteId.action > note.delete(Note)
GET /notes/{noteId} [] > notes.$noteId.Note
GET /sitemap.xml [] > sitemap[.]xml.loader
GET /team/{id} [] > one.loader > note.findMany(Note)`)
}

func TestSentToSignInInPython(t *testing.T) {
	same(t, told(t, map[string]string{
		"app.py": "app = Flask(__name__)\n@app.route('/mine')\ndef mine():\n    if not session.get('user_id'):\n        return redirect(url_for('auth.login'))\n    return ''\n" +
			"@app.route('/out')\ndef out():\n    session.clear()\n    return redirect('/login')\n@app.route('/in')\ndef enter():\n    if current_user.is_authenticated:\n        return redirect('/login')\n    return ''\n",
	}), `
GET /in [] > app.enter
GET /mine [sends to sign in, in the code] > app.mine
GET /out [] > app.out`)
}

func TestCloudFunctions(t *testing.T) {
	same(t, told(t, map[string]string{
		"convex/posts.ts": "import { mutation, internalMutation, query } from './_generated/server';\nexport const remove = mutation({ args: { id: v.id('posts') }, handler: async (ctx, { id }) => { await ctx.db.delete(id); } });\n" +
			"export const add = mutation({ handler: async (ctx) => { const who = await ctx.auth.getUserIdentity(); if (!who) throw new Error('no'); } });\nexport const clean = internalMutation({ handler: async () => {} });\nexport const list = query(async (ctx) => []);",
		"functions/index.js": "const functions = require('firebase-functions');\nexports.pay = functions.https.onCall(async (data, context) => { if (!context.auth) throw new functions.https.HttpsError('unauthenticated', ''); });\n" +
			"exports.wipe = functions.region('europe-west1').https.onCall(async (data) => { });\nexports.hook = functions.https.onRequest((req, res) => { res.send(''); });",
	}), `
ANY /hook []
ACTION pay [answers unauthenticated in the code]
MUTATION posts.add [getUserIdentity() in the code]
QUERY posts.list []
MUTATION posts.remove []
ACTION wipe []`)
}
