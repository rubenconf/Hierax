<?php
use Illuminate\Support\Facades\Route;
Route::get('export', function () { return DB::table('users')->get(); });
