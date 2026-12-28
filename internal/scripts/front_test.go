package scripts

import (
	"fmt"
	"strings"
	"testing"
)

func said(parts []Part, routes []Address) string {
	var b strings.Builder
	for _, p := range parts {
		fmt.Fprint(&b, p.File, " ", p.Fields)
		for _, a := range p.Asks {
			fmt.Fprint(&b, " -> ", routes[a.Route].Method, " ", routes[a.Route].Path, " ", a.Sends)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func check(t *testing.T, files []File, routes []Address, want string) {
	t.Helper()
	if got := strings.TrimSpace(said(Parts(files, routes), routes)); got != strings.TrimSpace(want) {
		t.Errorf("got:\n%s\nwanted:\n%s", got, want)
	}
}

func TestFormThatIsGivenWhatItSends(t *testing.T) {
	check(t, []File{
		{"src/actions.js", "const API = '/api'\nexport const login = (user, pass) => (dispatch) => {\n  const url = `${API}/login/`\n  return request.post(url).send({ user: user, pass: 'invented' }).end()\n}\nexport const remove = (id) => request.del(`${API}/users/${id}`)\nexport const list = () => fetch('/api/users?all=1')\n"},
		{"src/Page.js", "import { login, remove, list } from './actions'\nimport LoginForm from './LoginForm'\nclass Page extends Component {\n  handleLogin = values => {\n    const { login } = this.props\n    return login(values.user, values.pass)\n  }\n  componentDidMount() { list() }\n  render() { return <div><LoginForm onSubmit={this.handleLogin} /></div> }\n}\nexport default connect(null, { login, remove })(Page)\n"},
		{"src/LoginForm.js", "class LoginForm extends Component {\n  render() { return <form onSubmit={this.props.handleSubmit}><Field name=\"user\" component={Input} /><Field name=\"pass\" type=\"password\" /><input type=\"hidden\" name=\"token\" /></form> }\n}\nexport default reduxForm({ form: 'login' })(LoginForm)\n"},
	}, []Address{{"POST", "/api/login"}, {"DELETE", "/api/users/{id}"}, {"GET", "/api/users"}}, `
src/LoginForm.js [user pass] -> POST /api/login [user pass]
src/Page.js [] -> GET /api/users []`)
}

func TestHookSharedByManyPages(t *testing.T) {
	check(t, []File{
		{"src/useAuth.ts", "export const useAuth = () => {\n  const { data: user } = useQuery({ queryFn: () => api.get('/me') })\n  const signUp = useMutation({ mutationFn: (d) => api.post('/signup', d) })\n  const signIn = useMutation({ mutationFn: (d) => api.post('/login', d) })\n  return { user, signUp, signIn }\n}\n"},
		{"src/Login.tsx", "import { useAuth } from './useAuth'\nexport function Login() {\n  const { signIn } = useAuth()\n  return <form onSubmit={() => signIn.mutate(data)}><input {...register('email')} /></form>\n}\n"},
		{"src/Menu.tsx", "import { useAuth } from './useAuth'\nexport function Menu() {\n  const { user } = useAuth()\n  return <p>{user.name}</p>\n}\n"},
	}, []Address{{"GET", "/api/me"}, {"POST", "/api/login"}, {"POST", "/api/signup"}}, `
src/Login.tsx [email] -> GET /api/me [] -> POST /api/login []
src/Menu.tsx [] -> GET /api/me []`)
}

func TestPageOfVue(t *testing.T) {
	check(t, []File{
		{"js/services/albums.ts", "export const albums = {\n  async update(id: string, data: Data) {\n    return await http.put<Album>(`albums/${id}`, { name: data.name })\n  },\n}\n"},
		{"js/EditAlbum.vue", "<script lang=\"ts\" setup>\nimport { albums } from '@/services/albums'\nconst submit = async () => { await albums.update(props.id, form) }\n</script>\n<template>\n  <form @submit.prevent=\"submit\"><TextInput v-model=\"form.name\" /></form>\n</template>\n"},
	}, []Address{{"PUT|PATCH", "/api/albums/{album}"}}, `
js/EditAlbum.vue [name] -> PUT|PATCH /api/albums/{album} [name]`)
}

func TestPageThatAsksForNothingKnown(t *testing.T) {
	check(t, []File{{"src/Home.jsx", "export default function Home() { fetch('/other'); return <div /> }"}}, []Address{{"GET", "/api/users"}}, "")
}

func TestFunctionsThatCallTheNextOneTwice(t *testing.T) {
	var b strings.Builder
	for i := range 40 {
		fmt.Fprintf(&b, "function step%d() { step%d(); step%d(); missing%d(); }\n", i, i+1, i+1, i)
	}
	b.WriteString("function step40() { fetch('/api/last') }\nstep0()\n")
	check(t, []File{{"web/page.jsx", b.String() + "export const Page = () => <form></form>\n"}}, []Address{{"GET", "/api/last"}}, "web/page.jsx [] -> GET /api/last []")
}
