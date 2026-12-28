<?php
namespace App\Jobs;
use App\Models\Category;
class CreateCategory {
    public static function from($r) { return new self; }
    public function handle() { $c = new Category(['name' => 'x']); $c->save(); }
}
