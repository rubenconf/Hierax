package scripts

import (
	"strings"
	"testing"
)

func TestActions(t *testing.T) {
	same(t, told(t, map[string]string{
		"schema.prisma": "model Post {\n}",
		"lib/guard.ts":  "export function withUser(schema, action) { return async (form) => { const user = await getUser(); if (!user) throw new Error('no'); return action(form, user); }; }\nexport function checked(schema, action) { return async (form) => action(schema.parse(form)); }",
		"app/actions.ts": "'use server';\nimport { withUser, checked } from '@/lib/guard';\nasync function inside() {}\nexport async function deletePost(id) { await prisma.post.delete({}); }\n" +
			"export const updatePost = withUser(schema, async (data) => { await prisma.post.update({}); });\nexport const createPost = checked(schema, async (data) => { await prisma.post.create({}); });",
		"app/inner.ts":      "'use server';\nexport async function stats() { await prisma.post.findMany(); }\nexport async function vote() { await prisma.post.update({}); }",
		"app/more/page.tsx": "import { stats, vote } from '../inner';\nexport default async function More() { const s = await stats(); return <form action={vote}>{s}</form> }",
		"app/account.ts":    "'use server';\nexport async function rename(name) { await supabase.auth.updateUser({ data: { name } }); }",
		"app/page.tsx":      "export default function Page() { async function like(form) { 'use server'; const s = await auth(); if (!s) return; await prisma.post.update({}); } return <form action={like} /> }",
	}), `
GET / [] > app/page.Page > post.update(Post)
GET /more [] > more/page.More > inner.stats > post.findMany(Post)
ACTION createPost [] > actions.createPost > guard.checked > post.create(Post)
ACTION deletePost [] > actions.deletePost > post.delete(Post)
ACTION like [auth() in the code] > app/page.like > post.update(Post)
ACTION rename [auth.updateUser() in the code] > account.rename
ACTION updatePost [withUser() in the code] > actions.updatePost > guard.withUser > post.update(Post)
ACTION vote [] > inner.vote > post.update(Post)`)
}

func TestTRPC(t *testing.T) {
	same(t, told(t, map[string]string{
		"schema.prisma": "model Post {\n}",
		"src/server/trpc.ts": "const t = initTRPC.create();\nexport const createTRPCRouter = t.router;\nconst timing = t.middleware(async ({ next }) => next());\nexport const publicProcedure = t.procedure.use(timing);\n" +
			"export const memberProcedure = t.procedure.use(timing).use(({ ctx, next }) => { if (!ctx.user) throw new TRPCError({ code: 'UNAUTHORIZED' }); return next(); });",
		"src/server/post.ts": "import { publicProcedure, memberProcedure, createTRPCRouter } from './trpc';\nexport const postRouter = createTRPCRouter({\n  all: publicProcedure.query(({ ctx }) => ctx.db.post.findMany()),\n" +
			"  remove: publicProcedure.input(z.string()).mutation(async ({ ctx }) => { await ctx.db.post.delete({}); }),\n  create: memberProcedure.mutation(({ ctx }) => ctx.db.post.create({})),\n" +
			"  mine: publicProcedure.query(({ ctx }) => { if (!ctx.user) throw new TRPCError({ code: 'FORBIDDEN' }); return 1; }),\n});",
		"src/server/root.ts":               "import { postRouter } from './post';\nimport { createTRPCRouter, publicProcedure } from './trpc';\nexport const appRouter = createTRPCRouter({ blog: postRouter, team: createTRPCRouter({ list: publicProcedure.query(() => 1) }), ping: publicProcedure.query(() => 1) });",
		"src/app/api/trpc/[trpc]/route.ts": "const handler = (req) => fetchRequestHandler({ req });\nexport { handler as GET, handler as POST };",
	}), `
GET /api/trpc/blog.all [] > post.findMany(Post)
POST /api/trpc/blog.create [memberProcedure] > post.create(Post)
GET /api/trpc/blog.mine [answers FORBIDDEN in the code]
POST /api/trpc/blog.remove [] > post.delete(Post)
GET /api/trpc/ping []
GET /api/trpc/team.list []`)
}

func TestMiddlewareLists(t *testing.T) {
	for code, want := range map[string]string{
		"const protectedRoutes = '/panel';\nexport function middleware(r) { const is = r.nextUrl.pathname.startsWith(protectedRoutes); if (is && !r.cookies.get('session')) return NextResponse.redirect('/sign-in'); verifyToken(); }":              "/panel",
		"const protectedRoutes = ['/panel', '/team'];\nexport function middleware(r) { if (protectedRoutes.some(p => path.startsWith(p)) && !hasSession(r)) return NextResponse.redirect('/login'); }":                                               "/panel /team",
		"const publicRoutes = ['/', '/login'];\nexport function middleware(r) { if (!publicRoutes.includes(path) && !hasSession(r)) return NextResponse.redirect('/login'); }":                                                                       "/panel /team /team/{id}",
		"import { clerkMiddleware, createRouteMatcher } from '@clerk/nextjs/server';\nconst isPublic = createRouteMatcher(['/', '/team(.*)']);\nexport default clerkMiddleware(async (auth, req) => { if (!isPublic(req)) await auth.protect(); });": "/panel",
		"import { clerkMiddleware } from '@clerk/nextjs/server';\nexport default clerkMiddleware();":                                                                                                                                                 "",
	} {
		files := []File{{"middleware.ts", code}}
		for _, p := range []string{"", "panel/", "team/", "team/[id]/"} {
			files = append(files, File{"app/" + p + "page.tsx", "export default function Page() { return <p/> }"})
		}
		var got []string
		for _, r := range Read(files).Routes {
			if len(r.Access) > 0 {
				got = append(got, r.Path)
			}
		}
		if s := strings.Join(got, " "); s != want && s != strings.Replace(want, "/team", "/team /team/{id}", 1) {
			t.Errorf("%s\ngot %q, want %q", code, s, want)
		}
	}
}
