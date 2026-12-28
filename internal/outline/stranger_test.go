package outline

import "testing"

func TestWhoAFilterStops(t *testing.T) {
	for name, k := range map[string]struct{ body, want string }{
		"nobody signed in":     {"unless current_user\n redirect_to '/in'\n end", "signed in: check_user"},
		"after the condition":  {"redirect_to '/in' if current_user.nil?", "signed in: check_user"},
		"the other branch":     {"if current_user\n true\n else\n head 401\n end", "signed in: check_user"},
		"whoever is signed in": {"if current_user\n redirect_to '/home'\n end", "check_user, without stopping anyone"},
		"an old session":       {"if session[:user_id] && session_old?\n redirect_to '/in'\n end", "check_user, without stopping anyone"},
		"only by a setting":    {"redirect_to '/in' if Setting.closed? && current_user.nil?", "check_user, only under a condition"},
		"what is not there":    {"@user = User.find(params[:id])\n rescue NotFound\n head 404", "check_user, only under a condition"},
		"inside another":       {"stay_out unless current_user", "signed in: check_user"},
		"inside, by a setting": {"stay_out if Setting.closed?", "check_user, only under a condition"},
		"by who, further in":   {"refuse unless Note.first.open?\n end\n def refuse\n current_user ? head(403) : redirect_to('/in')", "signed in: check_user"},
	} {
		r := Read([]File{
			{"config/routes.rb", "Rails.application.routes.draw do\n get '/a', to: 'notes#a'\nend\n"},
			{"app/controllers/notes_controller.rb", "class NotesController < ApplicationController\n before_action :check_user\n def a\n end\n def check_user\n " + k.body + "\n end\n def stay_out\n head 401\n end\nend\n"},
		})
		if said := toldOf(r); said != k.want {
			t.Errorf("%s: %s", name, said)
		}
	}
}

func TestWhoAPlugStops(t *testing.T) {
	for name, k := range map[string]struct{ plug, body, want string }{
		"nobody signed in":      {"", "if conn.assigns.current_user do\n conn\n else\n halt(conn)\n end", "signed in: check_user"},
		"by its answer":         {"", "case conn.assigns.current_user do\n nil -> halt(conn)\n _user -> conn\n end", "signed in: check_user"},
		"only a wrong password": {"", "case authenticate(conn) do\n {:ok, user} -> assign(conn, :user, user)\n {:error, :missing} -> conn\n {:error, _} -> halt(conn)\n end", "check_user, only under a condition"},
		"another thing missing": {"", "case get_req_header(conn, \"user-agent\") do\n [] -> halt(conn)\n _ -> conn\n end", "check_user, only under a condition"},
		"asked for here":        {", who: :required", "cond do\n conn.assigns.user || opts[:who] != :required -> conn\n true -> halt(conn)\n end", "signed in: check_user"},
		"not asked for here":    {"", "cond do\n conn.assigns.user || opts[:who] != :required -> conn\n true -> halt(conn)\n end", "check_user, only under a condition"},
		"asked for, after more": {", who: :required", "cond do\n robot?(conn) -> halt(conn)\n conn.assigns.user || opts[:who] != :required -> conn\n true -> halt(conn)\n end", "signed in: check_user"},
		"asked for in a list":   {", [who: :required] when action in [:a]", "cond do\n conn.assigns.user || opts[:who] != :required -> conn\n true -> halt(conn)\n end", "signed in: check_user"},
		"further in, by all":    {"", "if conn.assigns.current_user, do: conn, else: refuse(conn, :missing)\n end\n def refuse(conn, why) do\n case why do\n :missing -> halt(conn)\n _ -> raise(why)\n end", "signed in: check_user"},
		"asked further in":      {"", "cond do\n conn.assigns.user || opts[:who] != :required -> refuse(conn, conn.assigns.user)\n true -> halt(conn)\n end\n end\n def refuse(conn, user) do\n if user, do: conn, else: halt(conn)", "check_user, only under a condition"},
	} {
		r := Read([]File{
			{"lib/web/router.ex", "defmodule Web.Router do\n use Phoenix.Router\n get \"/a\", Web.NoteController, :a\nend\n"},
			{"lib/web/note_controller.ex", "defmodule Web.NoteController do\n use Web, :controller\n plug :check_user" + k.plug + "\n def a(conn, _), do: json(conn, 1)\n def check_user(conn, opts) do\n " + k.body + "\n end\nend\n"},
		})
		if said := toldOf(r); said != k.want {
			t.Errorf("%s: %s", name, said)
		}
	}
}

func toldOf(r *Reading) string {
	for _, x := range r.Routes {
		for _, n := range append(x.Access, x.Others...) {
			return n.Text
		}
	}
	return ""
}

func TestFilterFromAnImport(t *testing.T) {
	r := Read([]File{
		{"lib/web.ex", "defmodule Web do\n def router do\n quote do\n import Web.{Extra, Plugs}\n end\n end\nend\n"},
		{"lib/plugs.ex", "defmodule Web.Plugs do\n def login(conn, _) do\n assign(conn, :user, 1)\n end\nend\n"},
		{"lib/router.ex", "defmodule Web.Router do\n use Web, :router\n use Phoenix.Router\n pipeline :all do\n plug :login\n end\n scope \"/\" do\n pipe_through :all\n get \"/a\", Web.NoteController, :a\n end\nend\n"},
		{"lib/note.ex", "defmodule Web.NoteController do\n def a(conn, _), do: json(conn, 1)\nend\n"},
	})
	if said := toldOf(r); said != "login, without stopping anyone" {
		t.Error(said)
	}
}

func TestShallow(t *testing.T) {
	const at = " = PagesController."
	compare(t, `
GET /books/:book_id/pages`+at+`index |  | 
DELETE /pages/:id`+at+`destroy |  | 
GET /pages/:id/print`+at+`print |  | `,
		File{"config/routes.rb", "Rails.application.routes.draw do\n resources :books, only: [] do\n shallow do\n resources :pages, only: [:index, :destroy] do\n member do\n get :print\n end\n end\n end\n end\nend\n"},
		File{"app/controllers/pages_controller.rb", "class PagesController < ApplicationController\n def index; end\n def destroy; end\n def print; end\nend\n"})
}

func TestRefusedInside(t *testing.T) {
	r := Read([]File{
		{"config/routes.rb", "Rails.application.routes.draw do\n delete '/a', to: 'notes#a'\nend\n"},
		{"app/controllers/notes_controller.rb", "class NotesController < ApplicationController\n def a\n unless @note.loose?\n refuse\n return\n end\n end\n def refuse\n current_user ? head(403) : redirect_to('/in')\n end\nend\n"},
	})
	if said := toldOf(r); said != "signed in: checked inside" {
		t.Error(said)
	}
}
