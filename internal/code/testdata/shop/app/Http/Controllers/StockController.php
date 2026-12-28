<?php
namespace App\Http\Controllers;
use App\Models\Product;
class StockController {
    public function __construct() { $this->middleware('auth:sanctum')->only('update'); }
    public function index() { return Product::all(); }
    public function update($id) { $p = Product::findOrFail($id); $p->stock = 1; $p->save(); }
}
