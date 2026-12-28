<?php
namespace App\Http\Controllers;
use App\Models\Product;
class ProductController {
    public function index() { return Product::PAGE; }
    public function show(Product $product) { return $product->category; }
}
