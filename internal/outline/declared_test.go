package outline

import (
	"slices"
	"strings"
	"testing"

	"hierax/internal/calls"
)

func routesTold(r *Reading) string {
	lines := []string{}
	for _, x := range r.Routes {
		access, tables, seen := []string{}, []string{}, map[string]bool{}
		for _, n := range x.Access {
			access = append(access, n.Text)
		}
		for todo := calledFrom(x); len(todo) > 0; todo = todo[1:] {
			f := todo[0]
			if f.Table != "" && !seen[f.Table+f.Name] {
				seen[f.Table+f.Name] = true
				tables = append(tables, f.Name+" "+f.Table)
			}
		}
		slices.Sort(tables)
		lines = append(lines, x.Method+" "+x.Path+" = "+x.Action+" | "+strings.Join(access, ", ")+" | "+strings.Join(tables, ", "))
	}
	slices.Sort(lines)
	return strings.Join(lines, "\n")
}

func compare(t *testing.T, want string, files ...File) {
	t.Helper()
	got, all := strings.Split(routesTold(Read(files)), "\n"), strings.Split(strings.Trim(want, "\n"), "\n")
	for _, x := range all {
		if !slices.Contains(got, x) {
			t.Error("missing:", x)
		}
	}
	for _, x := range got {
		if !slices.Contains(all, x) {
			t.Error("false:  ", x)
		}
	}
}

const railsRoutes = `Rails.application.routes.draw do
  root "home#index"
  get "/about(/:page)" => "home#about"
  get "/old", to: redirect("/about")
  get "/older" => "home#redirect_all"
  match "/ping", to: "home#ping", via: [:get, :post]
  post "/login" => "home#login"
  resources :notes, except: [:new, :edit] do
    post "close"
    member { post :pin }
    member { get :edit_text }
    get :export, on: :collection
    resources :replies, only: :create
  end
  resource :profile, only: [:show, :update]
  namespace :admin do
    resources :people, only: %i[index destroy]
  end
  scope "/api",
    # an aside
    module: "api", defaults: {format: :json} do
    get "status", to: "status#show"
  end
  concern :likeable do
    post "like", on: :member
  end
  resources :photos, only: [], concerns: :likeable
  authenticate :user do
    mount Jobs::Web => "/jobs"
  end
end
`

const railsControllers = `class ApplicationController < ActionController::Base
  before_action :authenticate_user
  def authenticate_user
    @user = User.find_by(token: session[:u])
  end
  def require_user
    redirect_to "/login" unless @user
  end
  def require_admin
    return head(:forbidden) unless @user.admin?
  end
end
class HomeController < ApplicationController
  def index; end
  def about; end
  def redirect_all; end
  def ping; end
  def login
    user = User.where(name: params[:name]).first
    raise "who?" if !user
    user.update(seen: 1)
  end
end
class NotesController < ApplicationController
  before_action :require_user, except: [:index, :show, :edit_text]
  before_action :find_note, only: :show
  def index
    @notes = Note.recent
  end
  def show
    if !@note.seen_by?(@user)
      return render(:missing)
    end
  end
  def create
    note = Note.new(text: params[:text])
    note.save!
  end
  def destroy
    @note = Note.find(params[:id])
    @note.destroy
  end
  def close
    Note.find(params[:id]).archive
  end
  def pin
    @user.notes.create!(pinned: true)
  end
  def edit_text
    if !((@note = find_note) && @note.editable_by?(@user))
      return render(plain: "no")
    end
  end
  def export
    Note.connection.execute("select * from audits")
  end
  private
  def find_note
    @note = Note.find(params[:id]) or render(status: 404)
  end
end
class RepliesController < NotesController
  skip_before_action :require_user
  def create
    if !@user
      return redirect_to("/login")
    end
    Reply.create!(text: "x")
  end
end
class ProfilesController < ApplicationController
  before_action :authenticate_member!
  def show; end
  def update
    authorize @user
  end
end
module Admin
  class BaseController < ApplicationController
    before_action :require_admin
  end
  class PeopleController < BaseController
    def index; end
    def destroy
      Person.where(id: 1).delete_all
    end
  end
end
class API::StatusController < ApplicationController
  def show; end
end
class PhotosController < ApplicationController
  def like; end
end
`

const railsModels = `class ApplicationRecord < ActiveRecord::Base
  self.abstract_class = true
end
class User < ApplicationRecord
end
class Person < ApplicationRecord
end
class Note < ApplicationRecord
  scope :recent, -> { order(:id) }
  def archive
    update(closed: true)
  end
end
class Reply < ApplicationRecord
  self.table_name = "answers"
end
`

func TestRails(t *testing.T) {
	compare(t, `
GET / = HomeController.index |  | 
GET /about = HomeController.about |  | 
GET /old =  |  | 
GET /older = HomeController.redirect_all |  | 
GET /ping = HomeController.ping |  | 
POST /ping = HomeController.ping |  | 
POST /login = HomeController.login |  | read users, write users
GET /notes = NotesController.index |  | read notes
GET /notes/:id = NotesController.show |  | 
POST /notes = NotesController.create | signed in: require_user | write notes
DELETE /notes/:id = NotesController.destroy | signed in: require_user | read notes, write notes
POST /notes/:note_id/close = NotesController.close | signed in: require_user | read notes, write notes
POST /notes/:id/pin = NotesController.pin | signed in: require_user | write notes
GET /notes/:id/edit_text = NotesController.edit_text | permission: editable_by? | read notes
GET /notes/export = NotesController.export | signed in: require_user | read audits
POST /notes/:note_id/replies = RepliesController.create | signed in: checked inside | write answers
GET /profile = ProfilesController.show | signed in: authenticate_member! | 
PATCH /profile = ProfilesController.update | signed in: authenticate_member!, permission: authorize | 
GET /admin/people = Admin.PeopleController.index | signed in: require_admin | 
DELETE /admin/people/:id = Admin.PeopleController.destroy | signed in: require_admin | read people, write people
GET /api/status = API.StatusController.show |  | 
POST /photos/:id/like = PhotosController.like |  | 
ANY /jobs =  | signed in: user | `,
		File{"config/routes.rb", railsRoutes}, File{"app/controllers/all.rb", railsControllers}, File{"app/models/all.rb", railsModels})
}

func TestFilterThatOnlyLoadsTheUser(t *testing.T) {
	r := Read([]File{{"config/routes.rb", railsRoutes}, {"app/controllers/all.rb", railsControllers}})
	for _, x := range r.Routes {
		if x.Action == "HomeController.index" && (len(x.Access) > 0 || len(x.Others) != 1 || x.Others[0].Text != "authenticate_user, without stopping anyone") {
			t.Errorf("%+v", x)
		}
	}
}

const phoenixRouter = `defmodule ShopWeb.Router do
  use ShopWeb, :router
  pipeline :browser do
    plug :fetch_session
    plug ShopWeb.LoadUser
    plug :protect_from_forgery
  end
  pipeline :admin do
    plug :require_admin
  end
  scope "/", ShopWeb do
    pipe_through :browser
    get "/", PageController, :home
    resources "/notes", NoteController, only: [:index, :create, :delete] do
      post "/close", NoteController, :close
    end
    live "/live/:id", NoteLive, :show
  end
  scope "/admin", ShopWeb.Admin, as: :admin do
    pipe_through [:browser, :admin]
    resources "/people", PersonController, except: [:new, :edit, :show, :create, :update]
  end
  scope "/api" do
    match :*, "/ping", ShopWeb.PageController, :ping
    forward "/jobs", Jobs.Web
  end
  defp require_admin(conn, _) do
    if conn.assigns.user.admin, do: conn, else: conn |> send_resp(403, "") |> halt()
  end
end
`

const phoenixWeb = `defmodule ShopWeb.LoadUser do
  def init(o), do: o
  def call(conn, _), do: assign(conn, :user, Shop.Repo.get(Shop.User, 1))
end
defmodule ShopWeb.RequireUser do
  def init(o), do: o
  def call(%{assigns: %{user: u}} = conn, _) when not is_nil(u), do: conn
  def call(conn, _), do: conn |> redirect(to: "/login") |> halt()
end
defmodule ShopWeb.PageController do
  use ShopWeb, :controller
  def home(conn, _), do: render(conn, :home)
  def ping(conn, _), do: text(conn, "ok")
end
defmodule ShopWeb.NoteController do
  use ShopWeb, :controller
  alias Shop.{Notes, Note, Repo}
  plug ShopWeb.RequireUser, "first" when action in [:create, :close]
  plug RequireGuest when action not in [:index]
  def index(conn, _), do: render(conn, :index, notes: Notes.list())
  def create(conn, p) do
    %Note{} |> Note.changeset(p) |> Repo.insert()
    json(conn, %{})
  end
  def delete(conn, %{"id" => id}) do
    note = Repo.get!(Note, id)
    Repo.delete!(note)
    json(conn, %{})
  end
  def close(conn, _) do
    Policies.get(1)
    true = Policies.Note.close(conn.assigns.user)
    json(conn, Notes.close_all())
  end
end
defmodule ShopWeb.NoteLive do
  use ShopWeb, :live_view
  def mount(_, _, socket), do: {:ok, assign(socket, :all, Shop.Notes.list())}
end
defmodule ShopWeb.Admin.PersonController do
  use ShopWeb, :controller
  def index(conn, _), do: json(conn, %{})
  def delete(conn, _), do: json(conn, %{})
end
`

const phoenixData = `defmodule Shop.User do
  use Ecto.Schema
  schema "users" do
    field :name, :string
  end
end
defmodule Shop.Note do
  use Ecto.Schema
  schema "notes" do
    field :text, :string
  end
  def changeset(note, p), do: cast(note, p, [:text])
end
defmodule Shop.Notes do
  import Ecto.Query
  alias Shop.{Note, Repo}
  def list, do: Repo.all(from n in Note, where: n.open)
  def close_all do
    Note |> where(open: true) |> Repo.update_all(set: [open: false])
  end
end
defmodule Shop.Outside do
  def send(text), do: post("/statuses", %{text: text})
end
`

func TestPhoenix(t *testing.T) {
	compare(t, `
GET / = ShopWeb.PageController.home |  | 
GET /notes = ShopWeb.NoteController.index |  | read notes
POST /notes = ShopWeb.NoteController.create | signed in: ShopWeb.RequireUser | write notes
DELETE /notes/:id = ShopWeb.NoteController.delete |  | read notes, write notes
POST /notes/:note_id/close = ShopWeb.NoteController.close | signed in: ShopWeb.RequireUser, permission: Policies.Note.close | write notes
GET /live/:id = ShopWeb.NoteLive.mount |  | read notes
GET /admin/people = ShopWeb.Admin.PersonController.index | signed in: require_admin | 
DELETE /admin/people/:id = ShopWeb.Admin.PersonController.delete | signed in: require_admin | 
ANY /api/ping = ShopWeb.PageController.ping |  | 
ANY /api/jobs =  |  | `,
		File{"lib/shop_web/router.ex", phoenixRouter}, File{"lib/shop_web/all.ex", phoenixWeb}, File{"lib/shop/all.ex", phoenixData})
}

func calledFrom(x Route) []*calls.Function {
	list, seen := []*calls.Function{x.Fn}, map[*calls.Function]bool{x.Fn: true}
	for i := 0; i < len(list); i++ {
		for _, c := range list[i].CallsTo {
			if !seen[c.To] {
				seen[c.To] = true
				list = append(list, c.To)
			}
		}
	}
	return list
}
