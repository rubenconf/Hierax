package code

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"
)

func TestPivotTables(t *testing.T) {
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte("<?php\n" + s)} }
	model := func(name, body string) *fstest.MapFile {
		return file("namespace App\\Models;\nclass " + name + " extends \\Illuminate\\Database\\Eloquent\\Model { " + body + " }")
	}
	root := fstest.MapFS{
		"composer.json": {Data: []byte(`{"require":{"laravel/framework":"^11.0"}}`)},
		"artisan":       file(""),
		"routes/web.php": file(`use App\Http\Controllers\SongController;
Route::post('/a/{song}', [SongController::class, 'lists']);
Route::post('/b/{song}', [SongController::class, 'hidden']);
Route::post('/c/{song}', [SongController::class, 'tags']);
Route::post('/d/{song}', [SongController::class, 'album']);`),
		"app/Http/Controllers/SongController.php": file(`namespace App\Http\Controllers;
use App\Models\Song;
class SongController {
    public function lists(Song $song) { $song->playlists()->withTimestamps()->attach([1]); }
    public function hidden(Song $song) { $song->hiddenBy()->detach(); }
    public function tags(Song $song) { $song->tags()->syncWithoutDetaching([1]); }
    public function album(Song $song) { $song->album()->associate(1); }
}`),
		"app/Models/Song.php": model("Song", `public function playlists() { return $this->belongsToMany(Playlist::class); }
    public function hiddenBy() { return $this->belongsToMany(User::class, 'hidden_songs'); }
    public function tags() { return $this->morphToMany(Tag::class, 'taggable'); }
    public function album() { return $this->belongsTo(Album::class); }`),
		"app/Models/Playlist.php": model("Playlist", ""), "app/Models/User.php": model("User", ""),
		"app/Models/Tag.php": model("Tag", ""), "app/Models/Album.php": model("Album", ""),
	}
	r, err := AnalyzeFS(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"/a/{song}": "playlist_song", "/b/{song}": "hidden_songs", "/c/{song}": "taggables", "/d/{song}": ""}
	for _, x := range r.Routes {
		var written []string
		for _, u := range x.Tables {
			if u.Writes {
				written = append(written, u.Table)
			}
		}
		if got := strings.Join(written, " "); got != want[x.Path] {
			t.Errorf("%s writes %q, and it should be %q", x.Path, got, want[x.Path])
		}
		delete(want, x.Path)
	}
	if len(want) > 0 {
		t.Errorf("requests not found: %v", want)
	}
}
