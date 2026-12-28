<?php
namespace App\Http\Controllers;
use App\Models\Product;
class HomeController {
    public function index() { return view('start', ['p' => Product::latest()->take(4)->get()]); }
    public function nothing() { return response('', 404); }
}
