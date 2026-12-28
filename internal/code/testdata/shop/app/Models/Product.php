<?php
namespace App\Models;
use Illuminate\Database\Eloquent\Model;
class Product extends Model {
    const PAGE = 20;
    public function category() { return $this->belongsTo(Category::class); }
}
