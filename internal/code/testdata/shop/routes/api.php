<?php
use App\Http\Controllers\StockController;
use Illuminate\Support\Facades\Route;
Route::get('stock', [StockController::class, 'index']);
Route::put('stock/{id}', [StockController::class, 'update']);
