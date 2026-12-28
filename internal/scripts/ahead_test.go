package scripts

import "testing"

func TestAheadOfSome(t *testing.T) {
	same(t, told(t, map[string]string{
		"hono.ts":    "const app = new Hono();\napp.use('/admin/*', bearerAuth({ token }));\napp.get('/posts', (c) => c.text(''));\napp.delete('/admin/posts/:id', (c) => c.text(''));\napp.get('/administer', (c) => c.text(''));",
		"express.js": "const api = express();\napi.use(['/orders', '/bills'], requireAuth);\napi.use('/own', (req, res, next) => { if (!req.user) return res.sendStatus(401); next(); });\napi.get('/orders', list);\napi.get('/own/data', list);\napi.get('/open', list);",
	}), `
DELETE /admin/posts/:id [bearerAuth]
GET /administer []
GET /open []
GET /orders [requireAuth]
GET /own/data [answers 401 in the code]
GET /posts []`)
}

func TestServerFunctions(t *testing.T) {
	same(t, told(t, map[string]string{
		"schema.prisma": "model Post {\n}",
		"src/guard.ts":  "export const members = createMiddleware().server(async ({ next }) => { if (!(await getSession())) throw new Error('UNAUTHORIZED'); return next(); });",
		"src/routes/posts.tsx": "import { members } from '../guard';\nexport const deletePost = createServerFn({ method: 'POST' }).validator(z.string()).handler(async ({ data }) => { await prisma.post.delete({}); });\n" +
			"export const listPosts = createServerFn().middleware([members]).handler(async () => prisma.post.findMany());",
		"src/routes/api/posts.$id.ts": "export const Route = createFileRoute('/api/posts/$id')({ server: { handlers: { GET: async () => prisma.post.findMany() } } });",
	}), `
GET /api/posts/{id} [] > post.findMany(Post)
ACTION deletePost [] > post.delete(Post)
ACTION listPosts [middleware() of the function] > post.findMany(Post)`)
}

func TestGraphQL(t *testing.T) {
	same(t, told(t, map[string]string{
		"schema.prisma": "model Post {\n}",
		"server.js":     "const { ApolloServer } = require('apollo-server');",
		"types.ts":      "export type Resolvers = {\n  Query: { posts: (a) => Post },\n};",
		"rules.js":      "module.exports = shield({ Mutation: { hidePost: isSignedIn, sharePost: allow } });",
		"resolvers.js": "module.exports = { Query: { posts: () => prisma.post.findMany() }, Mutation: {\n  deletePost: (_, { id }) => prisma.post.delete({ id }),\n  async createPost(_, a, ctx) { if (!ctx.user) throw new ForbiddenError(''); return prisma.post.create({}); },\n" +
			"  editPost: combineResolvers(isAuthenticated, () => prisma.post.update({})),\n  hidePost: () => prisma.post.update({}),\n  sharePost: () => prisma.post.update({}),\n} };",
		"posts.resolver.ts": "@Resolver(() => Post)\nexport class PostsResolver {\n  @UseGuards(GqlAuthGuard)\n  @Mutation(() => Post)\n  async pin() { }\n  @Query(() => Post)\n  async pinned() { }\n}",
	}), `
MUTATION createPost [answers ForbiddenError in the code] > resolvers.createPost > post.create(Post)
MUTATION deletePost [] > post.delete(Post)
MUTATION editPost [isAuthenticated] > post.update(Post)
MUTATION hidePost [isSignedIn] > post.update(Post)
MUTATION pin [GqlAuthGuard] > PostsResolver.pin
QUERY pinned [] > PostsResolver.pinned
QUERY posts [] > post.findMany(Post)
MUTATION sharePost [] > post.update(Post)`)
}
